package crm

import (
	"encoding/json"
	"time"
)

// Статусы жизненного цикла обращения клиента.
const (
	AppealStatusNew        = "new"
	AppealStatusInProgress = "in_progress"
	AppealStatusClosed     = "closed"
)

// Итоги закрытия обращения клиента.
const (
	AppealOutcomeCompleted    = "completed"
	AppealOutcomeConsultation = "consultation"
	AppealOutcomeNotCompleted = "not_completed"
	AppealOutcomeNoContact    = "no_contact"
)

// Инициатива обращения.
const (
	AppealInitiativeClient  = "client"
	AppealInitiativeCompany = "company"
)

// Начальный канал обращения.
const (
	AppealChannelPhone = "phone"
	AppealChannelSite  = "site"
	AppealChannelAvito = "avito"
	AppealChannelVK    = "vk"
	AppealChannelChat  = "chat"
	AppealChannelVisit = "visit"
	AppealChannelOther = "other"
)

// Причины отказа / недоведения до выполнения.
const (
	AppealLossReasonPrice         = "price"
	AppealLossReasonTime          = "time"
	AppealLossReasonTerritory     = "territory"
	AppealLossReasonClientRefusal = "client_refusal"
	AppealLossReasonOther         = "other"
)

// Статусы разбора звонка/контакта.
const (
	TriageStatusPending  = "pending"
	TriageStatusLinked   = "linked"
	TriageStatusExcluded = "excluded"
)

// Appeal — карточка обращения клиента в CRM.
type Appeal struct {
	ID                int64      `json:"id"`
	StartedAt         time.Time  `json:"started_at"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	ClosedAt          *time.Time `json:"closed_at,omitempty"`
	ContractorID      *int64     `json:"contractor_id,omitempty"`
	ContractorName    string     `json:"contractor_name,omitempty"`
	Phone             string     `json:"phone"`
	SubdivisionID     *int64     `json:"subdivision_id,omitempty"`
	SubdivisionName   string     `json:"subdivision_name,omitempty"`
	AddressID         *int64     `json:"address_id,omitempty"`
	AddressText       string     `json:"address_text,omitempty"`
	EquipmentID       *int64     `json:"equipment_id,omitempty"`
	EquipmentName     string     `json:"equipment_name,omitempty"`
	Subject           string     `json:"subject"`
	Description       string     `json:"description"`
	Direction         string     `json:"direction"`
	Initiative        string     `json:"initiative"`
	InitialChannel    string     `json:"initial_channel"`
	TrafficSourceID   *int64     `json:"traffic_source_id,omitempty"`
	Status            string     `json:"status"`
	ResponsibleUserID *int64     `json:"responsible_user_id,omitempty"`
	ResponsibleName   string     `json:"responsible_name,omitempty"`
	NextAction        string     `json:"next_action"`
	NextActionDueAt   *time.Time `json:"next_action_due_at,omitempty"`
	Outcome           string     `json:"outcome"`
	LossReason        string     `json:"loss_reason"`
	LossComment       string     `json:"loss_comment"`
	Version           int        `json:"version"`
	CreatedBy         int64      `json:"created_by"`
	Deleted           bool       `json:"deleted"`

	// Агрегированные счётчики для списка
	CallsCount        int `json:"calls_count,omitempty"`
	ApplicationsCount int `json:"applications_count,omitempty"`
	CertificatesCount int `json:"certificates_count,omitempty"`
	TasksCount        int `json:"tasks_count,omitempty"`
}

// AppealDetail — полная карточка обращения со связями и хронологией.
type AppealDetail struct {
	Appeal
	Calls        []CallRecord  `json:"calls"`
	Contacts     []CRMContact  `json:"contacts"`
	Applications []Application `json:"applications"`
	Certificates []Certificate `json:"certificates"`
	Tasks        []Task        `json:"tasks"`
	Events       []AppealEvent `json:"events"`
}

// CRMContact — незвонковый контакт (сайт, Авито, ВК, чат, личный визит).
type CRMContact struct {
	ID           int64           `json:"id"`
	Source       string          `json:"source"`
	ExternalID   string          `json:"external_id"`
	Phone        string          `json:"phone"`
	ContractorID *int64          `json:"contractor_id,omitempty"`
	ContactedAt  time.Time       `json:"contacted_at"`
	Summary      string          `json:"summary"`
	Payload      json.RawMessage `json:"payload,omitempty"`
	TriageStatus string          `json:"triage_status"`
	TriageReason string          `json:"triage_reason"`
	CreatedAt    time.Time       `json:"created_at"`
}

// AppealEvent — запись аудита и истории изменений обращения.
type AppealEvent struct {
	ID          int64           `json:"id"`
	AppealID    int64           `json:"appeal_id"`
	ActorUserID *int64          `json:"actor_user_id,omitempty"`
	ActorName   string          `json:"actor_name,omitempty"`
	ActorSource string          `json:"actor_source"`
	Action      string          `json:"action"`
	OldValues   json.RawMessage `json:"old_values,omitempty"`
	NewValues   json.RawMessage `json:"new_values,omitempty"`
	Reason      string          `json:"reason"`
	OperationID string          `json:"operation_id"`
	CreatedAt   time.Time       `json:"created_at"`
}

// AppealFilter — параметры фильтрации списка обращений.
type AppealFilter struct {
	Query             string
	Status            string
	Outcome           string
	Initiative        string
	InitialChannel    string
	Direction         string
	SubdivisionID     *int64
	ResponsibleUserID *int64
	ContractorID      *int64
	Phone             string
	From              *time.Time
	To                *time.Time
	Limit             int
	Offset            int
}

// AppealInput — входная структура создания/обновления обращения.
type AppealInput struct {
	StartedAt         *time.Time `json:"started_at,omitempty"`
	ContractorID      *int64     `json:"contractor_id,omitempty"`
	Phone             string     `json:"phone"`
	SubdivisionID     *int64     `json:"subdivision_id,omitempty"`
	AddressID         *int64     `json:"address_id,omitempty"`
	EquipmentID       *int64     `json:"equipment_id,omitempty"`
	Subject           string     `json:"subject"`
	Description       string     `json:"description"`
	Direction         string     `json:"direction"`
	Initiative        string     `json:"initiative"`
	InitialChannel    string     `json:"initial_channel"`
	TrafficSourceID   *int64     `json:"traffic_source_id,omitempty"`
	ResponsibleUserID *int64     `json:"responsible_user_id,omitempty"`
	NextAction        string     `json:"next_action"`
	NextActionDueAt   *time.Time `json:"next_action_due_at,omitempty"`
	Version           int        `json:"version"`
	TaskID            *int64     `json:"task_id,omitempty"`
	CallIDs           []int64    `json:"call_ids,omitempty"`
}

// AppealUpdateInput — частичное обновление карточки обращения (nil = поле не изменяется).
type AppealUpdateInput struct {
	StartedAt            *time.Time `json:"started_at,omitempty"`
	ContractorID         *int64     `json:"contractor_id,omitempty"`
	Phone                *string    `json:"phone,omitempty"`
	SubdivisionID        *int64     `json:"subdivision_id,omitempty"`
	AddressID            *int64     `json:"address_id,omitempty"`
	EquipmentID          *int64     `json:"equipment_id,omitempty"`
	Subject              *string    `json:"subject,omitempty"`
	Description          *string    `json:"description,omitempty"`
	Direction            *string    `json:"direction,omitempty"`
	Initiative           *string    `json:"initiative,omitempty"`
	InitialChannel       *string    `json:"initial_channel,omitempty"`
	TrafficSourceID      *int64     `json:"traffic_source_id,omitempty"`
	ResponsibleUserID    *int64     `json:"responsible_user_id,omitempty"`
	NextAction           *string    `json:"next_action,omitempty"`
	NextActionDueAt      *time.Time `json:"next_action_due_at,omitempty"`
	ClearNextActionDueAt bool       `json:"clear_next_action_due_at,omitempty"`
	Version              int        `json:"version"`
}

// AppealCloseInput — входные данные закрытия обращения.
type AppealCloseInput struct {
	Outcome     string `json:"outcome"`
	LossReason  string `json:"loss_reason"`
	LossComment string `json:"loss_comment"`
	Version     int    `json:"version"`
}

// AppealReopenInput — входные данные переоткрытия обращения (гарантия / доделка).
type AppealReopenInput struct {
	Reason            string `json:"reason"`
	ResponsibleUserID *int64 `json:"responsible_user_id,omitempty"`
	Version           int    `json:"version"`
}

// AppealRelinkInput — перенос заявки или звонка между обращениями.
type AppealRelinkInput struct {
	EntityType   string `json:"entity_type"` // "application" или "call"
	EntityID     int64  `json:"entity_id"`
	FromAppealID int64  `json:"from_appeal_id"`
	ToAppealID   int64  `json:"to_appeal_id"`
	Reason       string `json:"reason"`
}

// CallTriageInput — разбор звонка (исключение спама/ошибки номера или указание перезвона).
type CallTriageInput struct {
	TriageStatus     string `json:"triage_status"`
	TriageReason     string `json:"triage_reason"`
	CallbackOfCallID *int64 `json:"callback_of_call_id,omitempty"`
}

// AppealReportRow — строка отчёта по обращению.
type AppealReportRow struct {
	AppealID        int64      `json:"appeal_id"`
	StartedAt       time.Time  `json:"started_at"`
	CreatedAt       time.Time  `json:"created_at"`
	ClosedAt        *time.Time `json:"closed_at,omitempty"`
	SubdivisionName string     `json:"subdivision_name"`
	ContractorName  string     `json:"contractor_name"`
	Phone           string     `json:"phone"`
	Subject         string     `json:"subject"`
	Direction       string     `json:"direction"`
	Initiative      string     `json:"initiative"`
	InitialChannel  string     `json:"initial_channel"`
	Status          string     `json:"status"`
	Outcome         string     `json:"outcome"`
	LossReason      string     `json:"loss_reason"`
	CallIDs         []int64    `json:"call_ids"`
	ApplicationIDs  []int64    `json:"application_ids"`
	CertificateIDs  []int64    `json:"certificate_ids"`
	TotalAmount     float64    `json:"total_amount"`
}

// AppealReport — агрегированный отчёт и воронка по обращениям.
type AppealReport struct {
	Rows                    []AppealReportRow `json:"rows"`
	TotalAppeals            int               `json:"total_appeals"`
	WithApplication         int               `json:"with_application"`
	WithCompletedCert       int               `json:"with_completed_cert"`
	ClosedWithoutAppByLoss  map[string]int    `json:"closed_without_app_by_loss"`
	UniqueCallsCount        int               `json:"unique_calls_count"`
	UniqueApplicationsCount int               `json:"unique_applications_count"`
	UniqueCertificatesCount int               `json:"unique_certificates_count"`
	TotalAmount             float64           `json:"total_amount"`
	ConversionRate          *float64          `json:"conversion_rate"` // nil для пустой выборки
}

func isValidAppealStatus(s string) bool {
	return s == AppealStatusNew || s == AppealStatusInProgress || s == AppealStatusClosed
}

func isValidAppealOutcome(s string) bool {
	return s == AppealOutcomeCompleted || s == AppealOutcomeConsultation ||
		s == AppealOutcomeNotCompleted || s == AppealOutcomeNoContact
}

func isValidAppealInitiative(s string) bool {
	return s == "unknown" || s == AppealInitiativeClient || s == AppealInitiativeCompany
}

func isValidAppealChannel(s string) bool {
	switch s {
	case AppealChannelPhone, AppealChannelSite, AppealChannelAvito,
		AppealChannelVK, AppealChannelChat, AppealChannelVisit, AppealChannelOther:
		return true
	default:
		return false
	}
}
