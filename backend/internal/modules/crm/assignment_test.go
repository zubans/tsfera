package crm

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

func (m *memRepo) CreateAssignment(_ context.Context, a *Assignment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a.ID = m.id()
	a.CreatedAt, a.UpdatedAt = time.Now(), time.Now()
	cp := *a
	m.assignments[a.ID] = &cp
	return nil
}

func (m *memRepo) GetAssignment(_ context.Context, id int64) (*Assignment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.assignments[id]
	if !ok {
		return nil, nil
	}
	cp := *a
	return &cp, nil
}

func (m *memRepo) UpdateAssignment(_ context.Context, a *Assignment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.assignments[a.ID]; !ok {
		return platform.NewNotFound("Задача не найдена")
	}
	cp := *a
	m.assignments[a.ID] = &cp
	return nil
}

func (m *memRepo) SoftDeleteAssignment(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.assignments, id)
	return nil
}

func (m *memRepo) ListAssignments(_ context.Context, f AssignmentFilter) ([]Assignment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Assignment{}
	for _, a := range m.assignments {
		if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, a.Status) {
			continue
		}
		if f.AssignedUserID != nil && a.AssignedUserID != *f.AssignedUserID {
			continue
		}
		if f.VisibleTo != nil && a.AssignedUserID != *f.VisibleTo && a.CreatedBy != *f.VisibleTo {
			continue
		}
		if f.OnlyOverdue && !assignmentLate(a, f.Now) {
			continue
		}
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b Assignment) int { return int(a.ID - b.ID) })
	return out, nil
}

func assignmentLate(a *Assignment, now time.Time) bool {
	if a.Deadline == nil {
		return false
	}
	if a.Status == AssignmentDone {
		return a.CompletedAt != nil && a.CompletedAt.After(*a.Deadline)
	}
	return a.Deadline.Before(now)
}

func (m *memRepo) CountAssignments(_ context.Context, userID int64, now time.Time) (AssignmentCounts, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var c AssignmentCounts
	for _, a := range m.assignments {
		if a.AssignedUserID != userID || a.Status == AssignmentDone {
			continue
		}
		c.Active++
		if a.Status == AssignmentPlanned {
			c.Planned++
		}
		if a.Priority == AssignmentPriorityUrgent {
			c.Urgent++
		}
		if a.Deadline != nil && a.Deadline.Before(now) {
			c.Overdue++
		}
	}
	return c, nil
}

func (m *memRepo) ClaimDueAssignmentReminders(_ context.Context, now time.Time, _ int) ([]Assignment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Assignment{}
	for _, a := range m.assignments {
		if a.Status != AssignmentDone && a.RemindedAt == nil && a.RemindAt != nil && !a.RemindAt.After(now) {
			at := now
			a.RemindedAt = &at
			out = append(out, *a)
		}
	}
	return out, nil
}

func assignmentFixture(t *testing.T) (*Service, *memRepo, *platform.AuthContext, *platform.AuthContext, *time.Time) {
	t.Helper()
	repo := newMemRepo()
	users := &fakeUsers{users: map[int64]UserBrief{
		1:  {ID: 1, FullName: "Руководитель", Active: true},
		10: {ID: 10, FullName: "Петров", Active: true},
		11: {ID: 11, FullName: "Уволенный", Active: false},
	}}
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	svc := NewService(repo, users, nil, nil, Config{Clock: func() time.Time { return now }}, nil)
	boss := &platform.AuthContext{UserID: 1, Permissions: map[string]bool{
		"crm.assignment.view": true, "crm.assignment.create": true, "crm.assignment.view_all": true, "crm.assignment.manage": true,
	}}
	worker := &platform.AuthContext{UserID: 10, Permissions: map[string]bool{"crm.assignment.view": true}}
	return svc, repo, boss, worker, &now
}

func TestAssignmentNumberQuery(t *testing.T) {
	for q, want := range map[string]int64{"15": 15, "№15": 15, "# 15": 15, " №7 ": 7} {
		if got, ok := assignmentNumberQuery(q); !ok || got != want {
			t.Fatalf("%q: %d %v", q, got, ok)
		}
	}
	for _, q := range []string{"котёл", "№", "15а", "0"} {
		if _, ok := assignmentNumberQuery(q); ok {
			t.Fatalf("%q не номер", q)
		}
	}
}

func TestAutoAssignmentTitle(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"  Перезвонить   Иванову\nподробности", "Перезвонить Иванову"},
		{"а", "а"},
	} {
		if got := autoAssignmentTitle(tc.in); got != tc.want {
			t.Fatalf("autoAssignmentTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	long := ""
	for range 100 {
		long += "я"
	}
	if got := []rune(autoAssignmentTitle(long)); len(got) != assignmentAutoTitleRunes+1 || got[len(got)-1] != '…' {
		t.Fatalf("long title not trimmed: %q", string(got))
	}
}

func TestAssignmentLifecycle(t *testing.T) {
	svc, repo, boss, worker, now := assignmentFixture(t)
	ctx := context.Background()
	deadline := now.Add(2 * time.Hour)
	assignee := int64(10)

	a, err := svc.CreateAssignment(ctx, boss, AssignmentInput{Description: "Проверить котёл у Иванова", AssignedUserID: &assignee, Deadline: &deadline})
	if err != nil {
		t.Fatal(err)
	}
	if a.Title != "Проверить котёл у Иванова" || a.Priority != AssignmentPriorityModerate || a.Status != AssignmentPlanned || a.AssignedName != "Петров" {
		t.Fatalf("created: %+v", a)
	}
	if len(repo.notifs) != 1 || repo.notifs[0].UserID != 10 || !strings.Contains(repo.notifs[0].Message, "от Руководитель") {
		t.Fatalf("исполнитель должен получить уведомление: %+v", repo.notifs)
	}

	if _, err := svc.CompleteAssignment(ctx, worker, a.ID, AssignmentCompleteInput{Result: "готово"}); !errors.Is(err, platform.ErrRule) {
		t.Fatalf("нельзя выполнить, не взяв в работу: %v", err)
	}
	if _, err := svc.StartAssignment(ctx, boss, a.ID); !errors.Is(err, platform.ErrForbidden) {
		t.Fatalf("в работу берёт только исполнитель: %v", err)
	}
	if _, err := svc.UpdateAssignment(ctx, worker, a.ID, AssignmentInput{Description: "другое"}); !errors.Is(err, platform.ErrForbidden) {
		t.Fatalf("исполнитель не меняет условия: %v", err)
	}
	started, err := svc.StartAssignment(ctx, worker, a.ID)
	if err != nil || started.Status != AssignmentInProgress || started.StartedAt == nil {
		t.Fatalf("start: %+v %v", started, err)
	}
	if _, err := svc.CompleteAssignment(ctx, worker, a.ID, AssignmentCompleteInput{Result: "  "}); !errors.Is(err, platform.ErrValidation) {
		t.Fatalf("результат обязателен: %v", err)
	}

	*now = deadline.Add(30 * time.Minute)
	done, err := svc.CompleteAssignment(ctx, worker, a.ID, AssignmentCompleteInput{Result: "Заменили датчик"})
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != AssignmentDone || done.OnTime == nil || *done.OnTime || done.LateMinutes != 30 {
		t.Fatalf("done: %+v", done)
	}
	if _, err := svc.StartAssignment(ctx, worker, a.ID); !errors.Is(err, platform.ErrRule) {
		t.Fatalf("выполненная задача финальна: %v", err)
	}
	late, _ := svc.ListAssignments(ctx, boss, AssignmentFilter{OnlyOverdue: true})
	if len(late) != 1 || late[0].ID != a.ID {
		t.Fatalf("выполненная позже срока попадает в «С опозданием»: %+v", late)
	}
	if _, err := svc.UpdateAssignment(ctx, boss, a.ID, AssignmentInput{Description: "x"}); !errors.Is(err, platform.ErrRule) {
		t.Fatalf("выполненную нельзя редактировать: %v", err)
	}
}

func TestAssignmentVisibilityAndValidation(t *testing.T) {
	svc, _, boss, worker, _ := assignmentFixture(t)
	ctx := context.Background()
	fired := int64(11)
	if _, err := svc.CreateAssignment(ctx, boss, AssignmentInput{Description: "x", AssignedUserID: &fired}); !errors.Is(err, platform.ErrValidation) {
		t.Fatalf("отключённому сотруднику задачу не ставим: %v", err)
	}
	if _, err := svc.CreateAssignment(ctx, boss, AssignmentInput{Description: "x", Priority: 5}); !errors.Is(err, platform.ErrValidation) {
		t.Fatalf("срочность 1..3: %v", err)
	}
	own, err := svc.CreateAssignment(ctx, boss, AssignmentInput{Description: "Себе"})
	if err != nil || own.AssignedUserID != 1 {
		t.Fatalf("без исполнителя задача ставится автору: %+v %v", own, err)
	}
	if _, err := svc.GetAssignment(ctx, worker, own.ID); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("чужая задача скрыта: %v", err)
	}
	list, err := svc.ListAssignments(ctx, worker, AssignmentFilter{})
	if err != nil || len(list) != 0 {
		t.Fatalf("исполнитель видит только свои: %+v %v", list, err)
	}
	list, _ = svc.ListAssignments(ctx, boss, AssignmentFilter{})
	if len(list) != 1 {
		t.Fatalf("руководитель видит все: %+v", list)
	}
}

func TestAssignmentReassignResetsProgress(t *testing.T) {
	svc, _, boss, worker, _ := assignmentFixture(t)
	ctx := context.Background()
	assignee := int64(10)
	a, _ := svc.CreateAssignment(ctx, boss, AssignmentInput{Description: "x", AssignedUserID: &assignee})
	if _, err := svc.StartAssignment(ctx, worker, a.ID); err != nil {
		t.Fatal(err)
	}
	self := int64(1)
	out, err := svc.UpdateAssignment(ctx, boss, a.ID, AssignmentInput{Description: "x", AssignedUserID: &self})
	if err != nil || out.Status != AssignmentPlanned || out.StartedAt != nil {
		t.Fatalf("переназначение возвращает в «Запланирована»: %+v %v", out, err)
	}
}

func TestAssignmentReminders(t *testing.T) {
	svc, repo, boss, _, now := assignmentFixture(t)
	ctx := context.Background()
	remind := now.Add(time.Hour)
	a, err := svc.CreateAssignment(ctx, boss, AssignmentInput{Description: "Перезвонить Иванову", RemindAt: &remind})
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.notifs) != 0 {
		t.Fatalf("задача себе не шлёт уведомление о постановке: %+v", repo.notifs)
	}
	if n, _ := svc.ProcessAssignmentReminders(ctx); n != 0 {
		t.Fatalf("рано: %d", n)
	}
	*now = remind
	if n, _ := svc.ProcessAssignmentReminders(ctx); n != 1 {
		t.Fatalf("напоминание должно уйти: %d", n)
	}
	if n, _ := svc.ProcessAssignmentReminders(ctx); n != 0 {
		t.Fatalf("напоминание отправляется один раз: %d", n)
	}
	if len(repo.notifs) != 1 || repo.notifs[0].UserID != 1 || repo.notifs[0].EntityID != a.ID {
		t.Fatalf("notifs: %+v", repo.notifs)
	}
	late := now.Add(-time.Hour)
	if _, err := svc.UpdateAssignment(ctx, boss, a.ID, AssignmentInput{Description: "x", RemindAt: &remind, Deadline: &late}); !errors.Is(err, platform.ErrValidation) {
		t.Fatalf("напоминание позже срока: %v", err)
	}
}
