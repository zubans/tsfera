package crm

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

const (
	assignmentAutoTitleRunes = 80
	assignmentMaxTitleRunes  = 255
	assignmentMaxTextRunes   = 10000
)

// AssignmentInput — поля поручения, которые задаёт автор (быстрая форма и редактирование).
type AssignmentInput struct {
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	AssignedUserID *int64     `json:"assigned_user_id"`
	Priority       int        `json:"priority"`
	Deadline       *time.Time `json:"deadline"`
	RemindAt       *time.Time `json:"remind_at"`
}

// AssignmentCompleteInput — результат выполнения поручения исполнителем.
type AssignmentCompleteInput struct {
	Result string `json:"result"`
}

func canViewAllAssignments(auth *platform.AuthContext) bool {
	return auth != nil && auth.HasPermission("crm.assignment.view_all")
}

func canManageAssignments(auth *platform.AuthContext) bool {
	return auth != nil && auth.HasPermission("crm.assignment.manage")
}

func canSeeAssignment(auth *platform.AuthContext, a *Assignment) bool {
	return canViewAllAssignments(auth) || a.AssignedUserID == auth.UserID || a.CreatedBy == auth.UserID
}

// autoAssignmentTitle формирует заголовок из первой строки текста, чтобы быстрая форма обходилась одним полем.
func autoAssignmentTitle(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.Join(strings.Fields(line), " ")
	if utf8.RuneCountInString(line) <= assignmentAutoTitleRunes {
		return line
	}
	return string([]rune(line)[:assignmentAutoTitleRunes]) + "…"
}

// normalizeAssignmentInput проверяет и приводит к каноническому виду поля, общие для создания и редактирования.
func normalizeAssignmentInput(in *AssignmentInput) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if in.Title == "" && in.Description == "" {
		return platform.NewValidation("Введите текст задачи", map[string]string{"description": "Обязательное поле"})
	}
	if in.Title == "" {
		in.Title = autoAssignmentTitle(in.Description)
	}
	if utf8.RuneCountInString(in.Title) > assignmentMaxTitleRunes {
		return platform.NewValidation("Название задачи слишком длинное", map[string]string{"title": "Не более 255 символов"})
	}
	if utf8.RuneCountInString(in.Description) > assignmentMaxTextRunes {
		return platform.NewValidation("Текст задачи слишком длинный", map[string]string{"description": "Не более 10 000 символов"})
	}
	if in.Priority == 0 {
		in.Priority = AssignmentPriorityModerate
	}
	if in.Priority < AssignmentPriorityLow || in.Priority > AssignmentPriorityUrgent {
		return platform.NewValidation("Неизвестная срочность задачи", map[string]string{"priority": "Допустимо 1, 2 или 3"})
	}
	if in.RemindAt != nil && in.Deadline != nil && in.RemindAt.After(*in.Deadline) {
		return platform.NewValidation("Напоминание не может быть позже срока", map[string]string{"remind_at": "Позже срока"})
	}
	return nil
}

// checkAssignee убеждается, что исполнитель существует и не отключён.
func (s *Service) checkAssignee(ctx context.Context, userID int64) error {
	if s.users == nil {
		return nil
	}
	u, err := s.users.GetUserBrief(ctx, userID)
	if err != nil {
		return err
	}
	if u == nil || !u.Active {
		return platform.NewValidation("Исполнитель не найден или отключён", map[string]string{"assigned_user_id": "Неверный исполнитель"})
	}
	return nil
}

func (s *Service) fillAssignmentComputed(a *Assignment, now time.Time) {
	a.Overdue, a.OnTime, a.LateMinutes = false, nil, 0
	if a.Deadline == nil {
		return
	}
	if a.Status == AssignmentDone {
		if a.CompletedAt == nil {
			return
		}
		onTime := !a.CompletedAt.After(*a.Deadline)
		a.OnTime = &onTime
		if !onTime {
			a.LateMinutes = int64(a.CompletedAt.Sub(*a.Deadline) / time.Minute)
		}
		return
	}
	a.Overdue = now.After(*a.Deadline)
}

func (s *Service) decorateAssignments(ctx context.Context, items []Assignment) {
	now := s.now()
	cache := map[int64]*UserBrief{}
	for i := range items {
		a := &items[i]
		if u := s.resolveUserCached(ctx, a.AssignedUserID, cache); u != nil {
			a.AssignedName = u.FullName
		}
		if u := s.resolveUserCached(ctx, a.CreatedBy, cache); u != nil {
			a.CreatedByName = u.FullName
		}
		s.fillAssignmentComputed(a, now)
	}
}

func (s *Service) loadAssignment(ctx context.Context, auth *platform.AuthContext, id int64) (*Assignment, error) {
	if auth == nil {
		return nil, platform.NewUnauthorized("Требуется авторизация")
	}
	a, err := s.repo.GetAssignment(ctx, id)
	if err != nil {
		return nil, err
	}
	// Чужую задачу не раскрываем: для постороннего она выглядит как несуществующая.
	if a == nil || !canSeeAssignment(auth, a) {
		return nil, platform.NewNotFound("Задача не найдена")
	}
	return a, nil
}

func (s *Service) saveAndDecorate(ctx context.Context, a *Assignment) (*Assignment, error) {
	if err := s.repo.UpdateAssignment(ctx, a); err != nil {
		return nil, err
	}
	items := []Assignment{*a}
	s.decorateAssignments(ctx, items)
	return &items[0], nil
}

// ListAssignments возвращает журнал поручений: руководитель с правом view_all видит все,
// остальные — только свои (как исполнитель или как автор).
func (s *Service) ListAssignments(ctx context.Context, auth *platform.AuthContext, f AssignmentFilter) ([]Assignment, error) {
	if auth == nil {
		return nil, platform.NewUnauthorized("Требуется авторизация")
	}
	if !canViewAllAssignments(auth) {
		uid := auth.UserID
		f.VisibleTo = &uid
	}
	f.Now = s.now()
	items, err := s.repo.ListAssignments(ctx, f)
	if err != nil {
		return nil, err
	}
	s.decorateAssignments(ctx, items)
	return items, nil
}

func (s *Service) GetAssignment(ctx context.Context, auth *platform.AuthContext, id int64) (*Assignment, error) {
	a, err := s.loadAssignment(ctx, auth, id)
	if err != nil {
		return nil, err
	}
	items := []Assignment{*a}
	s.decorateAssignments(ctx, items)
	return &items[0], nil
}

// AssignmentSummary — счётчики активных поручений текущего пользователя как исполнителя.
func (s *Service) AssignmentSummary(ctx context.Context, auth *platform.AuthContext) (AssignmentCounts, error) {
	if auth == nil {
		return AssignmentCounts{}, platform.NewUnauthorized("Требуется авторизация")
	}
	return s.repo.CountAssignments(ctx, auth.UserID, s.now())
}

// CreateAssignment ставит поручение; без указанного исполнителя задача назначается самому автору (напоминание себе).
func (s *Service) CreateAssignment(ctx context.Context, auth *platform.AuthContext, in AssignmentInput) (*Assignment, error) {
	if auth == nil {
		return nil, platform.NewUnauthorized("Требуется авторизация")
	}
	if err := normalizeAssignmentInput(&in); err != nil {
		return nil, err
	}
	assignee := auth.UserID
	if in.AssignedUserID != nil && *in.AssignedUserID > 0 {
		assignee = *in.AssignedUserID
	}
	if err := s.checkAssignee(ctx, assignee); err != nil {
		return nil, err
	}
	a := &Assignment{
		Title:          in.Title,
		Description:    in.Description,
		Status:         AssignmentPlanned,
		Priority:       in.Priority,
		CreatedBy:      auth.UserID,
		AssignedUserID: assignee,
		Deadline:       in.Deadline,
		RemindAt:       in.RemindAt,
	}
	if err := s.repo.CreateAssignment(ctx, a); err != nil {
		return nil, err
	}
	s.logChange(ctx, auth, "assignment", a.ID, "create", a)
	items := []Assignment{*a}
	s.decorateAssignments(ctx, items)
	out := &items[0]
	// Уведомляем уже с именами автора и исполнителя: их показывает всплывающее сообщение.
	s.notifyAssignmentAssigned(ctx, out)
	s.broadcastAssignmentChanged(out)
	return out, nil
}

// UpdateAssignment правит условия поручения. Менять может автор или руководитель с правом manage;
// выполненное поручение зафиксировано и не редактируется.
func (s *Service) UpdateAssignment(ctx context.Context, auth *platform.AuthContext, id int64, in AssignmentInput) (*Assignment, error) {
	a, err := s.loadAssignment(ctx, auth, id)
	if err != nil {
		return nil, err
	}
	if a.CreatedBy != auth.UserID && !canManageAssignments(auth) {
		return nil, platform.NewForbidden("Редактировать задачу может её автор или руководитель")
	}
	if a.Status == AssignmentDone {
		return nil, platform.NewRuleError("Выполненную задачу нельзя изменить")
	}
	if err := normalizeAssignmentInput(&in); err != nil {
		return nil, err
	}
	prevAssignee := a.AssignedUserID
	a.Title, a.Description, a.Priority = in.Title, in.Description, in.Priority
	if in.AssignedUserID != nil && *in.AssignedUserID > 0 && *in.AssignedUserID != a.AssignedUserID {
		if err := s.checkAssignee(ctx, *in.AssignedUserID); err != nil {
			return nil, err
		}
		a.AssignedUserID = *in.AssignedUserID
		// Новый исполнитель начинает с чистого листа: прежний статус «в работе» ему не принадлежит.
		a.Status, a.StartedAt = AssignmentPlanned, nil
	}
	a.Deadline = in.Deadline
	if !sameOptionalTime(a.RemindAt, in.RemindAt) || a.AssignedUserID != prevAssignee {
		a.RemindedAt = nil
	}
	a.RemindAt = in.RemindAt
	out, err := s.saveAndDecorate(ctx, a)
	if err != nil {
		return nil, err
	}
	s.logChange(ctx, auth, "assignment", id, "update", out)
	if out.AssignedUserID != prevAssignee {
		s.notifyAssignmentAssigned(ctx, out)
	}
	s.broadcastAssignmentChanged(out, prevAssignee)
	return out, nil
}

// StartAssignment переводит поручение в статус «В работе»; доступно только исполнителю.
func (s *Service) StartAssignment(ctx context.Context, auth *platform.AuthContext, id int64) (*Assignment, error) {
	a, err := s.loadAssignment(ctx, auth, id)
	if err != nil {
		return nil, err
	}
	if a.AssignedUserID != auth.UserID {
		return nil, platform.NewForbidden("Взять задачу в работу может только исполнитель")
	}
	switch a.Status {
	case AssignmentInProgress:
		return nil, platform.NewRuleError("Задача уже в работе")
	case AssignmentDone:
		return nil, platform.NewRuleError("Задача уже выполнена")
	}
	now := s.now()
	a.Status, a.StartedAt = AssignmentInProgress, &now
	out, err := s.saveAndDecorate(ctx, a)
	if err != nil {
		return nil, err
	}
	s.logChange(ctx, auth, "assignment", id, "start", nil)
	s.notifyAssignmentAuthor(ctx, out, fmt.Sprintf("Задача №%d взята в работу", out.ID), out.AssignedName+": "+out.Title)
	s.broadcastAssignmentChanged(out)
	return out, nil
}

// CompleteAssignment фиксирует результат и время выполнения. После этого статус изменить нельзя.
func (s *Service) CompleteAssignment(ctx context.Context, auth *platform.AuthContext, id int64, in AssignmentCompleteInput) (*Assignment, error) {
	a, err := s.loadAssignment(ctx, auth, id)
	if err != nil {
		return nil, err
	}
	if a.AssignedUserID != auth.UserID {
		return nil, platform.NewForbidden("Отметить выполнение может только исполнитель")
	}
	switch a.Status {
	case AssignmentPlanned:
		return nil, platform.NewRuleError("Сначала возьмите задачу в работу")
	case AssignmentDone:
		return nil, platform.NewRuleError("Задача уже выполнена")
	}
	result := strings.TrimSpace(in.Result)
	if result == "" {
		return nil, platform.NewValidation("Опишите результат выполнения", map[string]string{"result": "Обязательное поле"})
	}
	if utf8.RuneCountInString(result) > assignmentMaxTextRunes {
		return nil, platform.NewValidation("Результат слишком длинный", map[string]string{"result": "Не более 10 000 символов"})
	}
	now := s.now()
	a.Status, a.Result, a.CompletedAt = AssignmentDone, result, &now
	out, err := s.saveAndDecorate(ctx, a)
	if err != nil {
		return nil, err
	}
	s.logChange(ctx, auth, "assignment", id, "complete", nil)
	s.notifyAssignmentAuthor(ctx, out, fmt.Sprintf("Задача №%d выполнена", out.ID), completionNotificationText(out))
	s.broadcastAssignmentChanged(out)
	return out, nil
}

// DeleteAssignment удаляет поручение: руководитель с правом manage — любое, автор — пока оно не взято в работу.
func (s *Service) DeleteAssignment(ctx context.Context, auth *platform.AuthContext, id int64) error {
	a, err := s.loadAssignment(ctx, auth, id)
	if err != nil {
		return err
	}
	if !canManageAssignments(auth) && (a.CreatedBy != auth.UserID || a.Status != AssignmentPlanned) {
		return platform.NewForbidden("Удалить можно свою задачу, пока она не взята в работу")
	}
	if err := s.repo.SoftDeleteAssignment(ctx, id); err != nil {
		return err
	}
	s.logChange(ctx, auth, "assignment", id, "delete", nil)
	s.broadcastAssignmentChanged(a)
	return nil
}

// ProcessAssignmentReminders отправляет исполнителям напоминания, срок которых наступил.
func (s *Service) ProcessAssignmentReminders(ctx context.Context) (int, error) {
	due, err := s.repo.ClaimDueAssignmentReminders(ctx, s.now(), 200)
	if err != nil {
		return 0, err
	}
	s.decorateAssignments(ctx, due)
	for i := range due {
		a := &due[i]
		text := a.Title
		if a.Deadline != nil {
			text += " · срок " + a.Deadline.In(s.moscowLoc()).Format("02.01 15:04")
		}
		s.pushNotification(ctx, a.AssignedUserID, "assignment", fmt.Sprintf("Напоминание: задача №%d", a.ID), text, "assignment", a.ID)
		if s.hub != nil {
			s.hub.BroadcastToUsers([]int64{a.AssignedUserID}, WSEvent{Type: "assignment:reminder", Payload: a})
		}
	}
	return len(due), nil
}

func sameOptionalTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func completionNotificationText(a *Assignment) string {
	text := a.AssignedName + ": " + a.Title
	if a.OnTime != nil {
		if *a.OnTime {
			return text + " · в срок"
		}
		return fmt.Sprintf("%s · позже срока на %d мин", text, a.LateMinutes)
	}
	return text
}

// notifyAssignmentAssigned уведомляет исполнителя о новой задаче; о задаче, поставленной самому себе, напоминает воркер.
func (s *Service) notifyAssignmentAssigned(ctx context.Context, a *Assignment) {
	if a.AssignedUserID == a.CreatedBy {
		return
	}
	text := a.Title + " · " + AssignmentPriorityLabel(a.Priority)
	if a.Deadline != nil {
		text += " · срок " + a.Deadline.In(s.moscowLoc()).Format("02.01 15:04")
	}
	if a.CreatedByName != "" {
		text += " · от " + a.CreatedByName
	}
	s.pushNotification(ctx, a.AssignedUserID, "assignment", fmt.Sprintf("Новая задача №%d", a.ID), text, "assignment", a.ID)
	if s.hub != nil {
		s.hub.BroadcastToUsers([]int64{a.AssignedUserID}, WSEvent{Type: "assignment:assigned", Payload: a})
	}
}

// notifyAssignmentAuthor сообщает автору о движении задачи, чтобы он не переспрашивал исполнителя.
func (s *Service) notifyAssignmentAuthor(ctx context.Context, a *Assignment, title, text string) {
	if a.CreatedBy == a.AssignedUserID {
		return
	}
	s.pushNotification(ctx, a.CreatedBy, "assignment", title, text, "assignment", a.ID)
}

// broadcastAssignmentChanged просит клиентов автора, исполнителя и прежнего исполнителя обновить журнал и счётчики.
func (s *Service) broadcastAssignmentChanged(a *Assignment, extraUserIDs ...int64) {
	if s.hub == nil {
		return
	}
	seen := map[int64]bool{}
	var ids []int64
	for _, id := range append([]int64{a.AssignedUserID, a.CreatedBy}, extraUserIDs...) {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	s.hub.BroadcastToUsers(ids, WSEvent{Type: "assignment:changed", Payload: map[string]any{"id": a.ID, "status": a.Status}})
}
