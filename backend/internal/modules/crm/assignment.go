package crm

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// AssignmentStatus — статус поручения в задачнике.
type AssignmentStatus int16

const (
	AssignmentPlanned    AssignmentStatus = 1
	AssignmentInProgress AssignmentStatus = 2
	AssignmentDone       AssignmentStatus = 3
)

// Valid сообщает, что статус входит в допустимый набор задачника.
func (s AssignmentStatus) Valid() bool {
	return s >= AssignmentPlanned && s <= AssignmentDone
}

// Label — подпись статуса для уведомлений и журнала.
func (s AssignmentStatus) Label() string {
	switch s {
	case AssignmentPlanned:
		return "Запланирована"
	case AssignmentInProgress:
		return "В работе"
	case AssignmentDone:
		return "Выполнена"
	}
	return ""
}

// Приоритеты (срочность) поручения.
const (
	AssignmentPriorityLow      = 1
	AssignmentPriorityModerate = 2
	AssignmentPriorityUrgent   = 3
)

// AssignmentPriorityLabel — подпись срочности для уведомлений.
func AssignmentPriorityLabel(priority int) string {
	switch priority {
	case AssignmentPriorityLow:
		return "Не срочно"
	case AssignmentPriorityModerate:
		return "Умеренно срочно"
	case AssignmentPriorityUrgent:
		return "Срочно"
	}
	return ""
}

// Assignment — поручение (задача задачника). ID служит номером задачи.
type Assignment struct {
	ID             int64            `json:"id"`
	Title          string           `json:"title"`
	Description    string           `json:"description"`
	Result         string           `json:"result"`
	Status         AssignmentStatus `json:"status"`
	Priority       int              `json:"priority"`
	CreatedBy      int64            `json:"created_by"`
	CreatedByName  string           `json:"created_by_name,omitempty"`
	AssignedUserID int64            `json:"assigned_user_id"`
	AssignedName   string           `json:"assigned_name,omitempty"`
	Deadline       *time.Time       `json:"deadline,omitempty"`
	RemindAt       *time.Time       `json:"remind_at,omitempty"`
	RemindedAt     *time.Time       `json:"reminded_at,omitempty"`
	StartedAt      *time.Time       `json:"started_at,omitempty"`
	CompletedAt    *time.Time       `json:"completed_at,omitempty"`
	// Вычисляемые поля для журнала и будущей аналитики исполнительской дисциплины.
	Overdue     bool      `json:"overdue"`
	OnTime      *bool     `json:"on_time,omitempty"`
	LateMinutes int64     `json:"late_minutes,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// AssignmentFilter отбирает поручения для журнала.
type AssignmentFilter struct {
	Query          string
	Statuses       []AssignmentStatus
	Priorities     []int
	AssignedUserID *int64
	CreatedByID    *int64
	// VisibleTo ограничивает выборку поручениями, где пользователь — исполнитель или автор.
	VisibleTo *int64
	// DateBy выбирает поле для периода: created (по умолчанию), deadline или completed.
	DateBy   string
	From, To *time.Time // полуоткрытый интервал [From, To)
	// OnlyOverdue оставляет задачи с нарушенным сроком: просроченные невыполненные и выполненные позже срока.
	OnlyOverdue bool
	Now         time.Time
	Limit       int
	Offset      int
}

// assignmentNumberQuery распознаёт поиск по номеру задачи: «15», «№15», «# 15».
func assignmentNumberQuery(q string) (int64, bool) {
	q = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(q), "№#"))
	id, err := strconv.ParseInt(q, 10, 64)
	return id, err == nil && id > 0
}

// AssignmentCounts — счётчики активных поручений исполнителя для быстрого доступа в шапке.
type AssignmentCounts struct {
	Active  int `json:"active"`
	Planned int `json:"planned"`
	Urgent  int `json:"urgent"`
	Overdue int `json:"overdue"`
}

// AssignmentRepository хранит поручения задачника.
type AssignmentRepository interface {
	CreateAssignment(ctx context.Context, a *Assignment) error
	GetAssignment(ctx context.Context, id int64) (*Assignment, error)
	UpdateAssignment(ctx context.Context, a *Assignment) error
	SoftDeleteAssignment(ctx context.Context, id int64) error
	ListAssignments(ctx context.Context, f AssignmentFilter) ([]Assignment, error)
	CountAssignments(ctx context.Context, userID int64, now time.Time) (AssignmentCounts, error)
	// ClaimDueAssignmentReminders отмечает отправленными и возвращает невыполненные поручения
	// с наступившим напоминанием; каждое поручение возвращается один раз.
	ClaimDueAssignmentReminders(ctx context.Context, now time.Time, limit int) ([]Assignment, error)
}
