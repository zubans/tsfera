package crm

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

func newAppealRuleError(msg string) error {
	return &platform.DomainError{Kind: platform.ErrRule, Message: msg}
}

func (s *Service) appealRepo() (AppealRepository, error) {
	r, ok := s.repo.(AppealRepository)
	if !ok {
		return nil, platform.NewNotConfigured("Хранилище обращений не настроено")
	}
	return r, nil
}

func (s *Service) recordAppealEvent(ctx context.Context, repo AppealRepository, auth *platform.AuthContext, appealID int64, action string, oldVal, newVal any, reason, opID string) error {
	var actorID *int64
	source := "system"
	if auth != nil {
		id := auth.UserID
		actorID = &id
		source = "user"
	}
	oldJSON, _ := json.Marshal(oldVal)
	newJSON, _ := json.Marshal(newVal)
	if oldVal == nil {
		oldJSON = json.RawMessage(`{}`)
	}
	if newVal == nil {
		newJSON = json.RawMessage(`{}`)
	}
	return repo.CreateAppealEvent(ctx, &AppealEvent{
		AppealID:    appealID,
		ActorUserID: actorID,
		ActorSource: source,
		Action:      action,
		OldValues:   oldJSON,
		NewValues:   newJSON,
		Reason:      strings.TrimSpace(reason),
		OperationID: opID,
	})
}

func (s *Service) ListAppeals(ctx context.Context, auth *platform.AuthContext, f AppealFilter) ([]Appeal, int, error) {
	repo, err := s.appealRepo()
	if err != nil {
		return nil, 0, err
	}
	if err := scopeAppeals(auth, &f.SubdivisionID); err != nil {
		return nil, 0, err
	}
	items, total, err := repo.ListAppeals(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	s.enrichAppealsUsers(ctx, items)
	return items, total, nil
}

func (s *Service) enrichAppealsUsers(ctx context.Context, items []Appeal) {
	if s.users == nil || len(items) == 0 {
		return
	}
	cache := make(map[int64]string)
	for i := range items {
		if items[i].ResponsibleUserID == nil {
			continue
		}
		uid := *items[i].ResponsibleUserID
		if name, ok := cache[uid]; ok {
			items[i].ResponsibleName = name
			continue
		}
		if u, err := s.users.GetUserBrief(ctx, uid); err == nil && u != nil {
			cache[uid] = u.FullName
			items[i].ResponsibleName = u.FullName
		}
	}
}

func (s *Service) GetAppealDetail(ctx context.Context, auth *platform.AuthContext, id int64) (*AppealDetail, error) {
	repo, err := s.appealRepo()
	if err != nil {
		return nil, err
	}
	ap, err := accessibleAppeal(ctx, repo, auth, id)
	if err != nil {
		return nil, err
	}
	if ap.ResponsibleUserID != nil && s.users != nil {
		if u, err := s.users.GetUserBrief(ctx, *ap.ResponsibleUserID); err == nil && u != nil {
			ap.ResponsibleName = u.FullName
		}
	}
	calls := []CallRecord{}
	if auth.HasPermission("crm.call.view") {
		calls, err = repo.ListAppealCalls(ctx, id)
		if err != nil {
			return nil, err
		}
	}
	contacts, err := repo.ListAppealContacts(ctx, id)
	if err != nil {
		return nil, err
	}
	apps := []Application{}
	if auth.HasPermission("crm.application.view") {
		apps, err = repo.ListAppealApplications(ctx, id)
		if err != nil {
			return nil, err
		}
	}
	certs := []Certificate{}
	if auth.HasPermission("crm.certificate.view") {
		certs, err = repo.ListAppealCertificates(ctx, id)
		if err != nil {
			return nil, err
		}
	}
	tasks := []Task{}
	if auth.HasPermission("crm.task.view") {
		tasks, err = repo.ListAppealTasks(ctx, id)
		if err != nil {
			return nil, err
		}
	}
	if !hasFullContractorAccess(auth) {
		apps = slices.DeleteFunc(apps, func(a Application) bool { return a.EngineerID != auth.UserID })
		certs = slices.DeleteFunc(certs, func(c Certificate) bool { return c.EngineerID != auth.UserID })
	}
	tasks = slices.DeleteFunc(tasks, func(t Task) bool { return !canLinkTask(auth, &t) })
	ap.TasksCount = len(tasks)
	ap.CallsCount = len(calls)
	ap.ApplicationsCount = len(apps)
	ap.CertificatesCount = len(certs)
	events, err := repo.ListAppealEvents(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.users != nil {
		for i := range events {
			if events[i].ActorUserID != nil {
				if u, err := s.users.GetUserBrief(ctx, *events[i].ActorUserID); err == nil && u != nil {
					events[i].ActorName = u.FullName
				}
			}
		}
	}
	return &AppealDetail{
		Appeal:       *ap,
		Calls:        calls,
		Contacts:     contacts,
		Applications: apps,
		Certificates: certs,
		Tasks:        tasks,
		Events:       events,
	}, nil
}

func (s *Service) CreateAppeal(ctx context.Context, auth *platform.AuthContext, in AppealInput) (*Appeal, error) {
	return withAppealTx(ctx, s, func(t *Service) (*Appeal, error) { return t.createAppeal(ctx, auth, in) })
}
func (s *Service) createAppeal(ctx context.Context, auth *platform.AuthContext, in AppealInput) (*Appeal, error) {
	repo, err := s.appealRepo()
	if err != nil {
		return nil, err
	}
	startedAt := s.now()
	if in.StartedAt != nil && !in.StartedAt.IsZero() {
		startedAt = *in.StartedAt
	}
	initiative := strings.TrimSpace(in.Initiative)
	if initiative == "" {
		initiative = "unknown"
	}
	if !isValidAppealInitiative(initiative) {
		return nil, platform.NewValidation("Некорректная инициатива обращения", map[string]string{"initiative": "допустимо client, company или unknown"})
	}
	channel := strings.TrimSpace(in.InitialChannel)
	if channel == "" {
		channel = AppealChannelOther
	}
	if !isValidAppealChannel(channel) {
		return nil, platform.NewValidation("Некорректный начальный канал обращения", map[string]string{"initial_channel": "неподдерживаемый канал"})
	}

	if err := scopeAppeals(auth, &in.SubdivisionID); err != nil {
		return nil, err
	}
	subID := in.SubdivisionID
	if subID == nil && auth != nil && auth.SubdivisionID != nil {
		v := *auth.SubdivisionID
		subID = &v
	}
	status := AppealStatusNew
	if in.ResponsibleUserID != nil && *in.ResponsibleUserID > 0 {
		status = AppealStatusInProgress
	}
	var createdBy int64
	if auth != nil {
		createdBy = auth.UserID
	}

	ap := &Appeal{
		StartedAt:         startedAt,
		ContractorID:      in.ContractorID,
		Phone:             strings.TrimSpace(in.Phone),
		SubdivisionID:     subID,
		AddressID:         in.AddressID,
		EquipmentID:       in.EquipmentID,
		Subject:           strings.TrimSpace(in.Subject),
		Description:       strings.TrimSpace(in.Description),
		Direction:         strings.TrimSpace(in.Direction),
		Initiative:        initiative,
		InitialChannel:    channel,
		TrafficSourceID:   in.TrafficSourceID,
		Status:            status,
		ResponsibleUserID: in.ResponsibleUserID,
		NextAction:        strings.TrimSpace(in.NextAction),
		NextActionDueAt:   in.NextActionDueAt,
		CreatedBy:         createdBy,
	}
	if len(in.CallIDs) > 0 {
		if err := requireCapability(auth, "crm.call.view"); err != nil {
			return nil, err
		}
		for _, id := range in.CallIDs {
			if err := s.checkAppealCall(ctx, auth, id); err != nil {
				return nil, err
			}
			if id <= 0 {
				return nil, platform.NewValidation("Некорректный номер звонка", nil)
			}
		}
		if err := repo.CreateAppealWithCalls(ctx, ap, in.CallIDs, createdBy); err != nil {
			return nil, err
		}
	} else {
		if err := repo.CreateAppeal(ctx, ap); err != nil {
			return nil, err
		}
	}
	if in.TaskID != nil {
		if err := requireCapability(auth, "crm.task.update"); err != nil {
			return nil, err
		}
		if err := s.linkTaskToAppeal(ctx, auth, ap.ID, *in.TaskID); err != nil {
			return nil, err
		}
	}
	if err := s.recordAppealEvent(ctx, repo, auth, ap.ID, "created", nil, map[string]any{
		"status":          ap.Status,
		"subject":         ap.Subject,
		"initiative":      ap.Initiative,
		"initial_channel": ap.InitialChannel,
	}, "", ""); err != nil {
		return nil, err
	}
	return accessibleAppeal(ctx, repo, auth, ap.ID)
}

func (s *Service) UpdateAppeal(ctx context.Context, auth *platform.AuthContext, id int64, in AppealUpdateInput) (*Appeal, error) {
	return withAppealTx(ctx, s, func(t *Service) (*Appeal, error) { return t.updateAppeal(ctx, auth, id, in) })
}
func (s *Service) updateAppeal(ctx context.Context, auth *platform.AuthContext, id int64, in AppealUpdateInput) (*Appeal, error) {
	if in.Version <= 0 {
		return nil, platform.NewValidation("Укажите актуальную версию карточки обращения", map[string]string{"version": "должно быть больше 0"})
	}
	repo, err := s.appealRepo()
	if err != nil {
		return nil, err
	}
	cur, err := accessibleAppeal(ctx, repo, auth, id)
	if err != nil {
		return nil, err
	}
	if in.InitialChannel != nil && strings.TrimSpace(*in.InitialChannel) != "" && strings.TrimSpace(*in.InitialChannel) != cur.InitialChannel {
		return nil, platform.NewValidation("Первоначальный канал обращения нельзя изменить", map[string]string{"initial_channel": "изменение запрещено"})
	}
	oldSnap := map[string]any{
		"subject":             cur.Subject,
		"phone":               cur.Phone,
		"description":         cur.Description,
		"contractor_id":       cur.ContractorID,
		"responsible_user_id": cur.ResponsibleUserID,
		"next_action":         cur.NextAction,
	}
	if in.StartedAt != nil && !in.StartedAt.IsZero() {
		cur.StartedAt = *in.StartedAt
	}
	if in.ContractorID != nil {
		cur.ContractorID = in.ContractorID
	}
	if in.Phone != nil {
		cur.Phone = strings.TrimSpace(*in.Phone)
	}
	if in.SubdivisionID != nil {
		if err := scopeAppeals(auth, &in.SubdivisionID); err != nil {
			return nil, err
		}
		cur.SubdivisionID = in.SubdivisionID
	}
	if in.AddressID != nil {
		cur.AddressID = in.AddressID
	}
	if in.EquipmentID != nil {
		cur.EquipmentID = in.EquipmentID
	}
	if in.Subject != nil {
		cur.Subject = strings.TrimSpace(*in.Subject)
	}
	if in.Description != nil {
		cur.Description = strings.TrimSpace(*in.Description)
	}
	if in.Direction != nil {
		cur.Direction = strings.TrimSpace(*in.Direction)
	}
	if in.Initiative != nil {
		initVal := strings.TrimSpace(*in.Initiative)
		if !isValidAppealInitiative(initVal) {
			return nil, platform.NewValidation("Некорректная инициатива", nil)
		}
		cur.Initiative = initVal
	}
	if in.TrafficSourceID != nil {
		cur.TrafficSourceID = in.TrafficSourceID
	}
	if in.ResponsibleUserID != nil {
		cur.ResponsibleUserID = in.ResponsibleUserID
	}
	if in.NextAction != nil {
		cur.NextAction = strings.TrimSpace(*in.NextAction)
	}
	if in.ClearNextActionDueAt {
		cur.NextActionDueAt = nil
	} else if in.NextActionDueAt != nil {
		cur.NextActionDueAt = in.NextActionDueAt
	}

	if err := repo.UpdateAppeal(ctx, cur, in.Version); err != nil {
		return nil, err
	}
	if err := s.recordAppealEvent(ctx, repo, auth, cur.ID, "updated", oldSnap, map[string]any{
		"subject":             cur.Subject,
		"phone":               cur.Phone,
		"description":         cur.Description,
		"contractor_id":       cur.ContractorID,
		"responsible_user_id": cur.ResponsibleUserID,
		"next_action":         cur.NextAction,
	}, "", ""); err != nil {
		return nil, err
	}
	return accessibleAppeal(ctx, repo, auth, cur.ID)
}

func (s *Service) TakeAppeal(ctx context.Context, auth *platform.AuthContext, id int64, responsibleUserID *int64, version int) (*Appeal, error) {
	return withAppealTx(ctx, s, func(t *Service) (*Appeal, error) { return t.takeAppeal(ctx, auth, id, responsibleUserID, version) })
}
func (s *Service) takeAppeal(ctx context.Context, auth *platform.AuthContext, id int64, responsibleUserID *int64, version int) (*Appeal, error) {
	if version <= 0 {
		return nil, platform.NewValidation("Укажите актуальную версию карточки обращения", map[string]string{"version": "должно быть больше 0"})
	}
	repo, err := s.appealRepo()
	if err != nil {
		return nil, err
	}
	cur, err := accessibleAppeal(ctx, repo, auth, id)
	if err != nil {
		return nil, err
	}
	if cur.Status == AppealStatusClosed {
		return nil, newAppealRuleError("Закрытое обращение нельзя взять в работу без переоткрытия")
	}
	uid := responsibleUserID
	if (uid == nil || *uid == 0) && auth != nil && auth.UserID > 0 {
		v := auth.UserID
		uid = &v
	}
	if uid == nil || *uid == 0 {
		return nil, platform.NewValidation("Для перевода в работу требуется ответственный сотрудник", map[string]string{"responsible_user_id": "обязательное поле"})
	}
	oldStatus := cur.Status
	cur.Status = AppealStatusInProgress
	cur.ResponsibleUserID = uid
	if err := repo.UpdateAppeal(ctx, cur, version); err != nil {
		return nil, err
	}
	if err := s.recordAppealEvent(ctx, repo, auth, cur.ID, "taken",
		map[string]any{"status": oldStatus},
		map[string]any{"status": cur.Status, "responsible_user_id": *uid}, "", ""); err != nil {
		return nil, err
	}
	return accessibleAppeal(ctx, repo, auth, cur.ID)
}

func (s *Service) CloseAppeal(ctx context.Context, auth *platform.AuthContext, id int64, in AppealCloseInput) (*Appeal, error) {
	return withAppealTx(ctx, s, func(t *Service) (*Appeal, error) { return t.closeAppeal(ctx, auth, id, in) })
}
func (s *Service) closeAppeal(ctx context.Context, auth *platform.AuthContext, id int64, in AppealCloseInput) (*Appeal, error) {
	if in.Version <= 0 {
		return nil, platform.NewValidation("Укажите актуальную версию карточки обращения", map[string]string{"version": "должно быть больше 0"})
	}
	repo, err := s.appealRepo()
	if err != nil {
		return nil, err
	}
	cur, err := accessibleAppeal(ctx, repo, auth, id)
	if err != nil {
		return nil, err
	}
	if cur.Status == AppealStatusClosed {
		return nil, newAppealRuleError("Обращение уже закрыто")
	}
	if !isValidAppealOutcome(in.Outcome) {
		return nil, platform.NewValidation("Укажите корректный итог закрытия", map[string]string{"outcome": "неподдерживаемый итог"})
	}
	if in.Outcome == AppealOutcomeNotCompleted && strings.TrimSpace(in.LossReason) == "" {
		return nil, platform.NewValidation("Для итога «Не дошло до выполнения» обязательна причина", map[string]string{"loss_reason": "обязательное поле"})
	}
	if in.Outcome == AppealOutcomeCompleted {
		validCerts, openApps, err := repo.CountAppealCompletionStats(ctx, id)
		if err != nil {
			return nil, err
		}
		if validCerts < 1 {
			return nil, newAppealRuleError("Для закрытия с итогом «Выполнено» требуется хотя бы один действующий проведённый акт")
		}
		if openApps > 0 {
			return nil, newAppealRuleError("Для закрытия с итогом «Выполнено» все заявки по обращению должны быть завершены или отменены")
		}
	}

	now := s.now()
	oldStatus := cur.Status
	cur.Status = AppealStatusClosed
	cur.ClosedAt = &now
	cur.Outcome = in.Outcome
	if in.Outcome == AppealOutcomeNotCompleted {
		cur.LossReason = strings.TrimSpace(in.LossReason)
	} else {
		// Причина отказа применима только к итогу «Не дошло до выполнения».
		cur.LossReason = ""
	}
	cur.LossComment = strings.TrimSpace(in.LossComment)
	if cur.ResponsibleUserID == nil && auth != nil && auth.UserID > 0 {
		v := auth.UserID
		cur.ResponsibleUserID = &v
	}
	if err := repo.UpdateAppeal(ctx, cur, in.Version); err != nil {
		return nil, err
	}
	if err := s.recordAppealEvent(ctx, repo, auth, cur.ID, "closed",
		map[string]any{"status": oldStatus},
		map[string]any{"status": cur.Status, "outcome": cur.Outcome, "loss_reason": cur.LossReason, "closed_at": now},
		cur.LossComment, ""); err != nil {
		return nil, err
	}
	return accessibleAppeal(ctx, repo, auth, cur.ID)
}

func (s *Service) ReopenAppeal(ctx context.Context, auth *platform.AuthContext, id int64, in AppealReopenInput) (*Appeal, error) {
	return withAppealTx(ctx, s, func(t *Service) (*Appeal, error) { return t.reopenAppeal(ctx, auth, id, in) })
}
func (s *Service) reopenAppeal(ctx context.Context, auth *platform.AuthContext, id int64, in AppealReopenInput) (*Appeal, error) {
	if in.Version <= 0 {
		return nil, platform.NewValidation("Укажите актуальную версию карточки обращения", map[string]string{"version": "должно быть больше 0"})
	}
	repo, err := s.appealRepo()
	if err != nil {
		return nil, err
	}
	cur, err := accessibleAppeal(ctx, repo, auth, id)
	if err != nil {
		return nil, err
	}
	if cur.Status != AppealStatusClosed {
		return nil, newAppealRuleError("Переоткрыть можно только закрытое обращение")
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, platform.NewValidation("Укажите причину переоткрытия (гарантия / доделка)", map[string]string{"reason": "обязательное поле"})
	}
	prevSnap := map[string]any{
		"status":      cur.Status,
		"outcome":     cur.Outcome,
		"loss_reason": cur.LossReason,
		"closed_at":   cur.ClosedAt, "loss_comment": cur.LossComment,
	}
	cur.Status = AppealStatusInProgress
	cur.ClosedAt = nil
	cur.Outcome = ""
	cur.LossReason = ""
	cur.LossComment = ""
	if in.ResponsibleUserID != nil && *in.ResponsibleUserID > 0 {
		cur.ResponsibleUserID = in.ResponsibleUserID
	} else if cur.ResponsibleUserID == nil && auth != nil && auth.UserID > 0 {
		v := auth.UserID
		cur.ResponsibleUserID = &v
	}
	if err := repo.UpdateAppeal(ctx, cur, in.Version); err != nil {
		return nil, err
	}
	if err := s.recordAppealEvent(ctx, repo, auth, cur.ID, "reopened", prevSnap,
		map[string]any{"status": cur.Status, "responsible_user_id": cur.ResponsibleUserID}, reason, ""); err != nil {
		return nil, err
	}
	return accessibleAppeal(ctx, repo, auth, cur.ID)
}

func (s *Service) LinkCallToAppeal(ctx context.Context, auth *platform.AuthContext, appealID, callID int64) error {
	return appealWrite(ctx, s, func(t *Service) error { return t.linkCallToAppeal(ctx, auth, appealID, callID) })
}
func (s *Service) linkCallToAppeal(ctx context.Context, auth *platform.AuthContext, appealID, callID int64) error {
	repo, err := s.appealRepo()
	if err != nil {
		return err
	}
	if _, err := accessibleAppeal(ctx, repo, auth, appealID); err != nil {
		return err
	}
	var actorID int64
	if auth != nil {
		actorID = auth.UserID
	}
	if err := s.checkAppealCall(ctx, auth, callID); err != nil {
		return err
	}
	if err := repo.LinkCallToAppeal(ctx, appealID, callID, actorID); err != nil {
		return err
	}
	if err := s.recordAppealEvent(ctx, repo, auth, appealID, "call_linked", nil, map[string]any{"call_id": callID}, "", ""); err != nil {
		return err
	}
	return nil
}

func (s *Service) UnlinkCallFromAppeal(ctx context.Context, auth *platform.AuthContext, appealID, callID int64) error {
	return appealWrite(ctx, s, func(t *Service) error { return t.unlinkCallFromAppeal(ctx, auth, appealID, callID) })
}
func (s *Service) unlinkCallFromAppeal(ctx context.Context, auth *platform.AuthContext, appealID, callID int64) error {
	repo, err := s.appealRepo()
	if err != nil {
		return err
	}
	if _, err := accessibleAppeal(ctx, repo, auth, appealID); err != nil {
		return err
	}
	if err := s.checkAppealCall(ctx, auth, callID); err != nil {
		return err
	}
	if err := repo.UnlinkCallFromAppeal(ctx, appealID, callID); err != nil {
		return err
	}
	if err := s.recordAppealEvent(ctx, repo, auth, appealID, "call_unlinked", map[string]any{"call_id": callID}, nil, "", ""); err != nil {
		return err
	}
	return nil
}

func (s *Service) LinkTaskToAppeal(ctx context.Context, auth *platform.AuthContext, appealID, taskID int64) error {
	return appealWrite(ctx, s, func(t *Service) error { return t.linkTaskToAppeal(ctx, auth, appealID, taskID) })
}
func (s *Service) linkTaskToAppeal(ctx context.Context, auth *platform.AuthContext, appealID, taskID int64) error {
	repo, err := s.appealRepo()
	if err != nil {
		return err
	}
	if _, err := accessibleAppeal(ctx, repo, auth, appealID); err != nil {
		return err
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task == nil || !canLinkTask(auth, task) {
		return platform.NewForbidden("Нет доступа к задаче")
	}
	if err := repo.LinkTaskToAppeal(ctx, taskID, &appealID); err != nil {
		return err
	}
	if err := s.recordAppealEvent(ctx, repo, auth, appealID, "task_linked", nil, map[string]any{"task_id": taskID}, "", ""); err != nil {
		return err
	}
	return nil
}

var errContactAlreadyLinked = fmt.Errorf("контакт уже связан")

func (s *Service) CreateAppealContact(ctx context.Context, auth *platform.AuthContext, appealID int64, in CRMContact) (*CRMContact, error) {
	return withAppealTx(ctx, s, func(t *Service) (*CRMContact, error) { return t.createAppealContact(ctx, auth, appealID, in) })
}
func (s *Service) createAppealContact(ctx context.Context, auth *platform.AuthContext, appealID int64, in CRMContact) (*CRMContact, error) {
	repo, err := s.appealRepo()
	if err != nil {
		return nil, err
	}
	ap, err := accessibleAppeal(ctx, repo, auth, appealID)
	if err != nil {
		return nil, err
	}
	in.ContractorID = ap.ContractorID
	in.ExternalID = strings.TrimSpace(in.ExternalID)
	in.Source = strings.TrimSpace(in.Source)
	if in.Source == "" {
		in.Source = AppealChannelOther
	}
	if in.ContactedAt.IsZero() {
		in.ContactedAt = s.now()
	}
	in.TriageStatus = TriageStatusLinked
	if pg, ok := repo.(*PgRepository); ok && in.ExternalID != "" {
		if _, err := pg.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, in.Source+":"+in.ExternalID); err != nil {
			return nil, err
		}
		var conflict bool
		err := pg.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM crm_contacts c JOIN crm_appeal_contacts l ON l.contact_id=c.id JOIN crm_appeals a ON a.id=l.appeal_id WHERE c.source=$1 AND c.external_id=$2 AND (a.subdivision_id IS DISTINCT FROM $3::bigint OR (c.contractor_id IS NOT NULL AND c.contractor_id IS DISTINCT FROM $4::bigint)))`, in.Source, in.ExternalID, ap.SubdivisionID, ap.ContractorID).Scan(&conflict)
		if err != nil {
			return nil, err
		}
		if conflict {
			return nil, platform.NewConflict("Контакт уже относится к другому клиенту или подразделению")
		}
	}
	if err := repo.CreateContact(ctx, &in); err != nil {
		return nil, err
	}
	var actorID int64
	if auth != nil {
		actorID = auth.UserID
	}
	if err := repo.LinkContactToAppeal(ctx, appealID, in.ID, actorID); err != nil {
		if err == errContactAlreadyLinked {
			return &in, nil
		}
		return nil, err
	}
	if err := s.recordAppealEvent(ctx, repo, auth, appealID, "contact_linked", nil, map[string]any{"contact_id": in.ID, "source": in.Source}, "", ""); err != nil {
		return nil, err
	}
	return &in, nil
}

func (s *Service) RelinkAppealEntity(ctx context.Context, auth *platform.AuthContext, in AppealRelinkInput) error {
	return appealWrite(ctx, s, func(t *Service) error { return t.relinkAppealEntity(ctx, auth, in) })
}
func (s *Service) relinkAppealEntity(ctx context.Context, auth *platform.AuthContext, in AppealRelinkInput) error {
	if err := requireCapability(auth, "crm.appeal.relink"); err != nil {
		return err
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return platform.NewValidation("Причина переноса связи обязательна", map[string]string{"reason": "обязательное поле"})
	}
	if in.FromAppealID < 0 || in.EntityID <= 0 || in.ToAppealID <= 0 || in.FromAppealID == in.ToAppealID {
		return platform.NewValidation("Укажите корректные идентификаторы сущности и целевого обращения", nil)
	}
	repo, err := s.appealRepo()
	if err != nil {
		return err
	}
	target, err := accessibleAppeal(ctx, repo, auth, in.ToAppealID)
	if err != nil {
		return err
	}
	if in.FromAppealID > 0 {
		if _, err := accessibleAppeal(ctx, repo, auth, in.FromAppealID); err != nil {
			return err
		}
	}
	var actorID int64
	if auth != nil {
		actorID = auth.UserID
	}
	opID := fmt.Sprintf("relink-%d-%d", s.now().UnixNano(), in.EntityID)
	switch in.EntityType {
	case "application":
		if target.Status == AppealStatusClosed {
			return newAppealRuleError("Переоткройте целевое обращение")
		}
		if err := requireCapability(auth, "crm.application.view"); err != nil {
			return err
		}
		app, err := s.GetApplication(ctx, auth, in.EntityID)
		if err != nil {
			return err
		}
		if !sameAppealScope(auth, app.SubdivisionID) || target.ContractorID != nil && *target.ContractorID != app.ContractorID {
			return platform.NewForbidden("Проверьте клиента и подразделение заявки")
		}
		if target.SubdivisionID != nil && app.SubdivisionID != nil && *target.SubdivisionID != *app.SubdivisionID {
			return newAppealRuleError("Заявка относится к другому подразделению")
		}
		if err := repo.RelinkApplicationAppeal(ctx, in.EntityID, in.FromAppealID, in.ToAppealID); err != nil {
			return err
		}
	case "call":
		if err := requireCapability(auth, "crm.call.view"); err != nil {
			return err
		}
		if err := s.checkAppealCall(ctx, auth, in.EntityID); err != nil {
			return err
		}
		if err := repo.RelinkCallAppeal(ctx, in.EntityID, in.FromAppealID, in.ToAppealID, actorID); err != nil {
			return err
		}
	default:
		return platform.NewValidation("Поддерживается перенос только application или call", map[string]string{"entity_type": "ожидается application или call"})
	}
	payload := map[string]any{
		"entity_type":    in.EntityType,
		"entity_id":      in.EntityID,
		"from_appeal_id": in.FromAppealID,
		"to_appeal_id":   in.ToAppealID,
	}
	if in.FromAppealID > 0 {
		if err := s.recordAppealEvent(ctx, repo, auth, in.FromAppealID, "relinked_out", payload, nil, reason, opID); err != nil {
			return err
		}
	}
	if err := s.recordAppealEvent(ctx, repo, auth, in.ToAppealID, "relinked_in", nil, payload, reason, opID); err != nil {
		return err
	}
	return nil
}

func (s *Service) UpdateCallTriage(ctx context.Context, auth *platform.AuthContext, callID int64, in CallTriageInput) error {
	repo, err := s.appealRepo()
	if err != nil {
		return err
	}
	if err := s.checkAppealCall(ctx, auth, callID); err != nil {
		return err
	}
	if in.TriageStatus == TriageStatusExcluded && strings.TrimSpace(in.TriageReason) == "" {
		return platform.NewValidation("При исключении звонка из очереди укажите причину (спам, ошибка номера, внутренний)", map[string]string{"triage_reason": "обязательное поле"})
	}
	if in.TriageStatus != TriageStatusExcluded {
		return platform.NewValidation("Для обработки звонка привяжите его к обращению", nil)
	}
	return repo.UpdateCallTriage(ctx, callID, in.TriageStatus, strings.TrimSpace(in.TriageReason), in.CallbackOfCallID)
}

func (s *Service) ListTriageCalls(ctx context.Context, auth *platform.AuthContext, limit, offset int) ([]CallRecord, int, error) {
	repo, err := s.appealRepo()
	if err != nil {
		return nil, 0, err
	}
	var sub *int64
	if err := scopeAppeals(auth, &sub); err != nil {
		return nil, 0, err
	}
	return repo.ListTriageCalls(ctx, limit, offset, sub)
}

func (s *Service) FindAppealCandidatesByPhone(ctx context.Context, auth *platform.AuthContext, phone string, includeClosed bool) ([]Appeal, error) {
	repo, err := s.appealRepo()
	if err != nil {
		return nil, err
	}
	items, err := repo.FindAppealsByPhone(ctx, phone, includeClosed)
	if err != nil {
		return nil, err
	}
	visible := items[:0]
	for _, a := range items {
		if sameAppealScope(auth, a.SubdivisionID) {
			visible = append(visible, a)
		}
	}
	s.enrichAppealsUsers(ctx, visible)
	return visible, nil
}

func (s *Service) BuildAppealReport(ctx context.Context, auth *platform.AuthContext, f AppealFilter) (*AppealReport, error) {
	repo, err := s.appealRepo()
	if err != nil {
		return nil, err
	}
	if err := scopeAppeals(auth, &f.SubdivisionID); err != nil {
		return nil, err
	}
	return repo.BuildAppealReport(ctx, f)
}

func (s *Service) ExportAppealReportCSV(ctx context.Context, auth *platform.AuthContext, f AppealFilter) ([]byte, error) {
	rep, err := s.BuildAppealReport(ctx, auth, f)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // UTF-8 BOM для Excel
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	_ = w.Write([]string{
		"ID", "Дата начала", "Дата создания", "Дата закрытия", "Подразделение", "Клиент", "Телефон",
		"Тема", "Направление", "Инициатива", "Канал", "Статус", "Итог", "Причина отказа",
		"ID звонков", "ID заявок", "ID актов", "Сумма",
	})
	joinIDs := func(ids []int64) string {
		parts := make([]string, len(ids))
		for i, id := range ids {
			parts[i] = strconv.FormatInt(id, 10)
		}
		return strings.Join(parts, ",")
	}
	for _, row := range rep.Rows {
		closedStr := ""
		if row.ClosedAt != nil {
			closedStr = row.ClosedAt.In(s.moscowLoc()).Format("2006-01-02 15:04")
		}
		_ = w.Write([]string{
			strconv.FormatInt(row.AppealID, 10),
			row.StartedAt.In(s.moscowLoc()).Format("2006-01-02 15:04"),
			row.CreatedAt.In(s.moscowLoc()).Format("2006-01-02 15:04"),
			closedStr,
			row.SubdivisionName,
			row.ContractorName,
			row.Phone,
			row.Subject,
			row.Direction,
			row.Initiative,
			row.InitialChannel,
			row.Status,
			row.Outcome,
			row.LossReason,
			joinIDs(row.CallIDs),
			joinIDs(row.ApplicationIDs),
			joinIDs(row.CertificateIDs),
			fmt.Sprintf("%.2f", row.TotalAmount),
		})
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func canLinkTask(auth *platform.AuthContext, t *Task) bool {
	if !hasFullContractorAccess(auth) {
		return auth != nil && t.AssignedUserID != nil && *t.AssignedUserID == auth.UserID
	}
	return sameAppealScope(auth, t.SubdivisionID)
}
