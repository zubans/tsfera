package crm

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

type fakeAppealRepo struct {
	Repository
	nextID       int64
	appeals      map[int64]*Appeal
	events       []AppealEvent
	callLinks    map[int64]map[int64]bool
	validCerts   map[int64]int
	openApps     map[int64]int
	relinkedApps map[int64]int64
	triageCalls  map[int64]CallTriageInput
	failCallID   int64
}

func newFakeAppealRepo() *fakeAppealRepo {
	return &fakeAppealRepo{
		nextID:       1,
		appeals:      make(map[int64]*Appeal),
		callLinks:    make(map[int64]map[int64]bool),
		validCerts:   make(map[int64]int),
		openApps:     make(map[int64]int),
		relinkedApps: make(map[int64]int64),
		triageCalls:  make(map[int64]CallTriageInput),
	}
}

func (f *fakeAppealRepo) ListAppeals(ctx context.Context, flt AppealFilter) ([]Appeal, int, error) {
	out := make([]Appeal, 0, len(f.appeals))
	for _, a := range f.appeals {
		out = append(out, *a)
	}
	return out, len(out), nil
}

func (f *fakeAppealRepo) GetAppeal(ctx context.Context, id int64) (*Appeal, error) {
	a, ok := f.appeals[id]
	if !ok {
		return nil, platform.NewNotFound("Обращение не найдено")
	}
	cp := *a
	return &cp, nil
}

func (f *fakeAppealRepo) CreateAppeal(ctx context.Context, a *Appeal) error {
	a.ID = f.nextID
	f.nextID++
	a.Version = 1
	a.CreatedAt = time.Now()
	a.UpdatedAt = a.CreatedAt
	cp := *a
	f.appeals[a.ID] = &cp
	return nil
}

func (f *fakeAppealRepo) CreateAppealWithCalls(ctx context.Context, a *Appeal, callIDs []int64, createdBy int64) error {
	for _, cid := range callIDs {
		if f.failCallID > 0 && cid == f.failCallID {
			return platform.NewNotFound("Звонок не найден")
		}
	}
	if err := f.CreateAppeal(ctx, a); err != nil {
		return err
	}
	for _, cid := range callIDs {
		_ = f.LinkCallToAppeal(ctx, a.ID, cid, createdBy)
	}
	return nil
}

func (f *fakeAppealRepo) UpdateAppeal(ctx context.Context, a *Appeal, expectedVersion int) error {
	if expectedVersion <= 0 {
		return platform.NewValidation("Укажите актуальную версию карточки", nil)
	}
	cur, ok := f.appeals[a.ID]
	if !ok {
		return platform.NewNotFound("Обращение не найдено")
	}
	if expectedVersion > 0 && cur.Version != expectedVersion {
		return platform.NewConflict("Конфликт версий")
	}
	a.Version = cur.Version + 1
	a.UpdatedAt = time.Now()
	cp := *a
	f.appeals[a.ID] = &cp
	return nil
}

func (f *fakeAppealRepo) LinkCallToAppeal(ctx context.Context, appealID, callID, linkedBy int64) error {
	if f.callLinks[appealID] == nil {
		f.callLinks[appealID] = make(map[int64]bool)
	}
	f.callLinks[appealID][callID] = true
	return nil
}

func (f *fakeAppealRepo) UnlinkCallFromAppeal(ctx context.Context, appealID, callID int64) error {
	delete(f.callLinks[appealID], callID)
	return nil
}

func (f *fakeAppealRepo) ListAppealCalls(ctx context.Context, appealID int64) ([]CallRecord, error) {
	return []CallRecord{}, nil
}
func (f *fakeAppealRepo) ListAppealApplications(ctx context.Context, appealID int64) ([]Application, error) {
	return []Application{}, nil
}
func (f *fakeAppealRepo) ListAppealCertificates(ctx context.Context, appealID int64) ([]Certificate, error) {
	return []Certificate{}, nil
}
func (f *fakeAppealRepo) ListAppealTasks(ctx context.Context, appealID int64) ([]Task, error) {
	return []Task{}, nil
}
func (f *fakeAppealRepo) ListAppealContacts(ctx context.Context, appealID int64) ([]CRMContact, error) {
	return []CRMContact{}, nil
}
func (f *fakeAppealRepo) ListAppealEvents(ctx context.Context, appealID int64) ([]AppealEvent, error) {
	var out []AppealEvent
	for _, ev := range f.events {
		if ev.AppealID == appealID {
			out = append(out, ev)
		}
	}
	return out, nil
}
func (f *fakeAppealRepo) CreateAppealEvent(ctx context.Context, ev *AppealEvent) error {
	ev.ID = int64(len(f.events) + 1)
	ev.CreatedAt = time.Now()
	f.events = append(f.events, *ev)
	return nil
}
func (f *fakeAppealRepo) CreateContact(ctx context.Context, c *CRMContact) error {
	c.ID = 1
	return nil
}
func (f *fakeAppealRepo) LinkContactToAppeal(ctx context.Context, appealID, contactID, linkedBy int64) error {
	return nil
}
func (f *fakeAppealRepo) LinkTaskToAppeal(ctx context.Context, taskID int64, appealID *int64) error {
	return nil
}
func (f *fakeAppealRepo) RelinkApplicationAppeal(ctx context.Context, appID, fromAppealID, toAppealID int64) error {
	f.relinkedApps[appID] = toAppealID
	return nil
}
func (f *fakeAppealRepo) RelinkCallAppeal(ctx context.Context, callID, fromAppealID, toAppealID, actorID int64) error {
	delete(f.callLinks[fromAppealID], callID)
	return f.LinkCallToAppeal(ctx, toAppealID, callID, actorID)
}
func (f *fakeAppealRepo) CountAppealCompletionStats(ctx context.Context, appealID int64) (int, int, error) {
	return f.validCerts[appealID], f.openApps[appealID], nil
}
func (f *fakeAppealRepo) UpdateCallTriage(ctx context.Context, callID int64, status, reason string, callbackOf *int64) error {
	f.triageCalls[callID] = CallTriageInput{TriageStatus: status, TriageReason: reason, CallbackOfCallID: callbackOf}
	return nil
}
func (f *fakeAppealRepo) ListTriageCalls(ctx context.Context, limit, offset int, sub *int64) ([]CallRecord, int, error) {
	return []CallRecord{}, 0, nil
}
func (f *fakeAppealRepo) FindAppealsByPhone(ctx context.Context, phone string, includeClosed bool) ([]Appeal, error) {
	return []Appeal{}, nil
}
func (f *fakeAppealRepo) BuildAppealReport(ctx context.Context, flt AppealFilter) (*AppealReport, error) {
	return &AppealReport{ClosedWithoutAppByLoss: map[string]int{}}, nil
}

func TestAppealLifecycleAndRules(t *testing.T) {
	repo := newFakeAppealRepo()
	svc := NewService(repo, nil, nil, nil, Config{}, nil)
	ctx := context.Background()
	auth := &platform.AuthContext{
		UserID: 10, SubdivisionID: func() *int64 { v := int64(1); return &v }(),
		Permissions: map[string]bool{"crm.appeal.relink": true, "crm.call.view": true, "crm.application.view": true},
	}

	// 1. Создание и закрытие консультации без заявки и акта
	ap, err := svc.CreateAppeal(ctx, auth, AppealInput{
		Phone:          "+79991112233",
		Subject:        "Консультация по котлу",
		InitialChannel: AppealChannelSite,
		Initiative:     AppealInitiativeClient,
	})
	if err != nil {
		t.Fatalf("create appeal: %v", err)
	}
	if ap.Status != AppealStatusNew || ap.InitialChannel != AppealChannelSite {
		t.Fatalf("unexpected initial state: %+v", ap)
	}
	ap, err = svc.CloseAppeal(ctx, auth, ap.ID, AppealCloseInput{
		Outcome: AppealOutcomeConsultation,
		Version: ap.Version,
	})
	if err != nil {
		t.Fatalf("close consultation: %v", err)
	}
	if ap.Status != AppealStatusClosed || ap.Outcome != AppealOutcomeConsultation {
		t.Fatalf("expected closed consultation, got %+v", ap)
	}

	// 2. Попытка закрыть «Выполнено» без акта -> ошибка
	ap2, err := svc.CreateAppeal(ctx, auth, AppealInput{Phone: "+79990001122", Subject: "Ремонт котла"})
	if err != nil {
		t.Fatalf("create ap2: %v", err)
	}
	ap2, err = svc.TakeAppeal(ctx, auth, ap2.ID, nil, ap2.Version)
	if err != nil {
		t.Fatalf("take ap2: %v", err)
	}
	if _, err := svc.CloseAppeal(ctx, auth, ap2.ID, AppealCloseInput{Outcome: AppealOutcomeCompleted, Version: ap2.Version}); !errors.Is(err, platform.ErrRule) {
		t.Fatalf("expected ErrRule without certificate, got %v", err)
	}

	// 3. Добавляем проведённый акт и 1 открытую заявку -> всё ещё нельзя закрыть
	repo.validCerts[ap2.ID] = 1
	repo.openApps[ap2.ID] = 1
	if _, err := svc.CloseAppeal(ctx, auth, ap2.ID, AppealCloseInput{Outcome: AppealOutcomeCompleted, Version: ap2.Version}); !errors.Is(err, platform.ErrRule) {
		t.Fatalf("expected ErrRule with open application, got %v", err)
	}

	// 4. Завершаем заявки -> закрытие «Выполнено» проходит
	repo.openApps[ap2.ID] = 0
	ap2, err = svc.CloseAppeal(ctx, auth, ap2.ID, AppealCloseInput{Outcome: AppealOutcomeCompleted, Version: ap2.Version})
	if err != nil {
		t.Fatalf("close completed: %v", err)
	}

	// 5. Гарантийное переоткрытие требует причину и переводит обратно в in_progress
	if _, err := svc.ReopenAppeal(ctx, auth, ap2.ID, AppealReopenInput{Version: ap2.Version}); !errors.Is(err, platform.ErrValidation) {
		t.Fatalf("expected ErrValidation without reason, got %v", err)
	}
	ap2, err = svc.ReopenAppeal(ctx, auth, ap2.ID, AppealReopenInput{Reason: "Гарантия: повторная течь", Version: ap2.Version})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if ap2.Status != AppealStatusInProgress {
		t.Fatalf("expected in_progress after reopen, got %s", ap2.Status)
	}

	// 6. Конфликт версий -> 409 Conflict; нулевая версия -> 422 Validation
	staleSubj := "Устаревшая версия"
	if _, err := svc.UpdateAppeal(ctx, auth, ap2.ID, AppealUpdateInput{Subject: &staleSubj, Version: 1}); !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	if _, err := svc.UpdateAppeal(ctx, auth, ap2.ID, AppealUpdateInput{Subject: &staleSubj, Version: 0}); !errors.Is(err, platform.ErrValidation) {
		t.Fatalf("expected ErrValidation for version=0, got %v", err)
	}

	// 6b. Частичное редактирование не стирает description/next_action и запрещает менять initial_channel
	desc := "Важное описание"
	nextAct := "Перезвонить завтра"
	ap2, err = svc.UpdateAppeal(ctx, auth, ap2.ID, AppealUpdateInput{Description: &desc, NextAction: &nextAct, Version: ap2.Version})
	if err != nil {
		t.Fatalf("set description: %v", err)
	}
	newSubj := "Ремонт котла (уточнено)"
	ap2, err = svc.UpdateAppeal(ctx, auth, ap2.ID, AppealUpdateInput{Subject: &newSubj, Version: ap2.Version})
	if err != nil {
		t.Fatalf("partial update: %v", err)
	}
	if ap2.Description != desc || ap2.NextAction != nextAct {
		t.Fatalf("partial update wiped fields: desc=%q next=%q", ap2.Description, ap2.NextAction)
	}
	otherCh := AppealChannelAvito
	if _, err := svc.UpdateAppeal(ctx, auth, ap2.ID, AppealUpdateInput{InitialChannel: &otherCh, Version: ap2.Version}); !errors.Is(err, platform.ErrValidation) {
		t.Fatalf("expected ErrValidation on initial_channel change, got %v", err)
	}

	// 6c. Ошибка привязки звонка при создании откатывает создание обращения
	repo.failCallID = 999
	beforeCount := len(repo.appeals)
	if _, err := svc.CreateAppeal(ctx, auth, AppealInput{Phone: "+79990009988", Subject: "Со звонком", CallIDs: []int64{999}}); err == nil {
		t.Fatalf("expected error on failed call link")
	}
	if len(repo.appeals) != beforeCount {
		t.Fatalf("appeal was created despite call link error")
	}

	// 6d. При закрытии консультации переданный loss_reason очищается
	ap3, _ := svc.CreateAppeal(ctx, auth, AppealInput{Phone: "+79991234567", Subject: "Консультация 2"})
	ap3, err = svc.CloseAppeal(ctx, auth, ap3.ID, AppealCloseInput{Outcome: AppealOutcomeConsultation, LossReason: "price", Version: ap3.Version})
	if err != nil {
		t.Fatalf("close ap3: %v", err)
	}
	if ap3.LossReason != "" {
		t.Fatalf("expected empty loss_reason for consultation, got %q", ap3.LossReason)
	}

	// 7. Перенос заявки без права -> 403 Forbidden; с правом -> успех + аудит в обеих карточках
	noPermAuth := &platform.AuthContext{UserID: 11, Permissions: map[string]bool{}}
	if err := svc.RelinkAppealEntity(ctx, noPermAuth, AppealRelinkInput{
		EntityType: "application", EntityID: 55, FromAppealID: ap.ID, ToAppealID: ap2.ID, Reason: "Ошибка оператора",
	}); !errors.Is(err, platform.ErrForbidden) {
		t.Fatalf("expected ErrForbidden without crm.appeal.relink, got %v", err)
	}
	if err := svc.RelinkAppealEntity(ctx, auth, AppealRelinkInput{
		EntityType: "application", EntityID: 55, FromAppealID: ap.ID, ToAppealID: ap2.ID, Reason: "Ошибка оператора",
	}); err != nil {
		t.Fatalf("relink: %v", err)
	}
	if repo.relinkedApps[55] != ap2.ID {
		t.Fatalf("expected app 55 relinked to %d", ap2.ID)
	}

	// 8. Исключение спам-звонка без причины -> ошибка, с причиной -> успех
	if err := svc.UpdateCallTriage(ctx, auth, 77, CallTriageInput{TriageStatus: TriageStatusExcluded}); !errors.Is(err, platform.ErrValidation) {
		t.Fatalf("expected ErrValidation for spam without reason, got %v", err)
	}
	if err := svc.UpdateCallTriage(ctx, auth, 77, CallTriageInput{TriageStatus: TriageStatusExcluded, TriageReason: "Спам"}); err != nil {
		t.Fatalf("triage exclude: %v", err)
	}
}

func (f *fakeAppealRepo) GetApplication(ctx context.Context, id int64) (*Application, error) {
	if f.Repository != nil {
		return f.Repository.GetApplication(ctx, id)
	}
	sub := int64(1)
	return &Application{ID: id, EngineerID: 10, SubdivisionID: &sub}, nil
}

func TestAppealSharedCallAndSubdivision(t *testing.T) {
	ctx := context.Background()
	r := newFakeAppealRepo()
	svc := NewService(r, nil, nil, nil, Config{}, nil)
	sub := int64(7)
	auth := &platform.AuthContext{UserID: 10, SubdivisionID: &sub, Permissions: map[string]bool{"crm.call.view": true}}
	create := func(topic string, calls ...int64) *Appeal {
		a, err := svc.CreateAppeal(ctx, auth, AppealInput{Subject: topic, CallIDs: calls, InitialChannel: AppealChannelSite})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := create("Диагностика", 1, 2)
	b := create("ТО", 2)
	if len(r.callLinks[a.ID]) != 2 || len(r.callLinks[b.ID]) != 1 || !r.callLinks[b.ID][2] {
		t.Fatal("shared call lost")
	}
	if err := svc.LinkCallToAppeal(ctx, auth, a.ID, 3); err != nil {
		t.Fatal(err)
	}
	if r.appeals[a.ID].InitialChannel != AppealChannelSite {
		t.Fatal("callback replaced first channel")
	}
	other := int64(8)
	auth.SubdivisionID = &other
	if _, err := svc.GetAppealDetail(ctx, auth, a.ID); !errors.Is(err, platform.ErrForbidden) {
		t.Fatalf("cross subdivision read: %v", err)
	}
	if err := svc.LinkCallToAppeal(ctx, auth, b.ID, 4); !errors.Is(err, platform.ErrForbidden) {
		t.Fatalf("cross subdivision link: %v", err)
	}
}

func TestAppealFunnelFixture(t *testing.T) {
	rows := []AppealReportRow{
		{AppealID: 1, CallIDs: []int64{1, 2}, ApplicationIDs: []int64{10, 11}, CertificateIDs: []int64{20, 21}},
		{AppealID: 2, CallIDs: []int64{3}, ApplicationIDs: []int64{12}},
		{AppealID: 3, CallIDs: []int64{3}, Status: AppealStatusClosed, Outcome: AppealOutcomeConsultation},
	}
	rep := summarizeAppeals(rows, map[int64]float64{20: 100, 21: 0})
	if rep.TotalAppeals != 3 || rep.WithApplication != 2 || rep.WithCompletedCert != 1 || rep.UniqueCallsCount != 3 || rep.UniqueApplicationsCount != 3 || rep.UniqueCertificatesCount != 2 || rep.TotalAmount != 100 || rep.ConversionRate == nil || *rep.ConversionRate != 66.67 || rep.ClosedWithoutAppByLoss[AppealOutcomeConsultation] != 1 {
		t.Fatalf("report: %+v", rep)
	}
	if summarizeAppeals(nil, nil).ConversionRate != nil {
		t.Fatal("empty sample has a rate")
	}
	if summarizeAppeals(rows, map[int64]float64{20: 50, 21: 50}).TotalAmount != 100 {
		t.Fatal("equal amounts deduplicated")
	}
}

func TestAppealOfficeVisitAndMandatoryLink(t *testing.T) {
	ctx := context.Background()
	repo := newFakeAppealRepo()
	repo.Repository = newMemRepo()
	svc := NewService(repo, nil, nil, nil, Config{}, nil)
	admin := &platform.AuthContext{UserID: 1, IsSuperAdmin: true}
	start := time.Date(2027, 2, 3, 10, 0, 0, 0, time.UTC)
	in := Application{ContractorID: 3, AddressID: 5, EngineerID: 10, PlanDatetimeFrom: start, PlanDatetimeTo: start.Add(time.Hour)}
	if _, err := svc.CreateApplication(ctx, admin, in); !errors.Is(err, platform.ErrValidation) {
		t.Fatalf("missing appeal: %v", err)
	}
	in.NewAppeal = &AppealInput{InitialChannel: AppealChannelVisit, Subject: "ТО", StartedAt: &start}
	app, err := svc.CreateApplication(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if app.AppealID == nil {
		t.Fatal("missing association")
	}
	a := repo.appeals[*app.AppealID]
	if a.InitialChannel != AppealChannelVisit || a.ContractorID == nil || *a.ContractorID != in.ContractorID || len(repo.callLinks[a.ID]) != 0 {
		t.Fatalf("office visit: %+v", a)
	}
	if len(repo.events) != 2 || repo.events[1].Action != "application_linked" {
		t.Fatal("missing application audit")
	}
}

func TestAppealStartRequired(t *testing.T) {
	for _, channel := range []string{AppealChannelPhone, AppealChannelSite} {
		in := AppealInput{InitialChannel: channel, Initiative: "client", Phone: "123"}
		if !hasAppealStart(in) {
			t.Errorf("incoming %s request rejected", channel)
		}
		in.Phone = " "
		if hasAppealStart(in) {
			t.Errorf("missing contact accepted for %s", channel)
		}
	}
	if hasAppealStart(AppealInput{InitialChannel: AppealChannelVisit, Initiative: "client", Phone: "123"}) {
		t.Error("undated visit accepted")
	}
	if !hasAppealStart(AppealInput{CallIDs: []int64{1}}) {
		t.Error("linked call rejected")
	}
}
