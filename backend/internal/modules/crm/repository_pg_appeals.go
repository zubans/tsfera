package crm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zubans/tsfera/backend/pkg/platform"
)

// AppealRepository — хранилище обращений клиентов и их связей.
type AppealRepository interface {
	ListAppeals(ctx context.Context, f AppealFilter) ([]Appeal, int, error)
	GetAppeal(ctx context.Context, id int64) (*Appeal, error)
	CreateAppeal(ctx context.Context, a *Appeal) error
	CreateAppealWithCalls(ctx context.Context, a *Appeal, callIDs []int64, createdBy int64) error
	UpdateAppeal(ctx context.Context, a *Appeal, expectedVersion int) error
	LinkCallToAppeal(ctx context.Context, appealID, callID, linkedBy int64) error
	UnlinkCallFromAppeal(ctx context.Context, appealID, callID int64) error
	ListAppealCalls(ctx context.Context, appealID int64) ([]CallRecord, error)
	ListAppealApplications(ctx context.Context, appealID int64) ([]Application, error)
	ListAppealCertificates(ctx context.Context, appealID int64) ([]Certificate, error)
	ListAppealTasks(ctx context.Context, appealID int64) ([]Task, error)
	ListAppealContacts(ctx context.Context, appealID int64) ([]CRMContact, error)
	ListAppealEvents(ctx context.Context, appealID int64) ([]AppealEvent, error)
	CreateAppealEvent(ctx context.Context, ev *AppealEvent) error
	CreateContact(ctx context.Context, c *CRMContact) error
	LinkContactToAppeal(ctx context.Context, appealID, contactID, linkedBy int64) error
	LinkTaskToAppeal(ctx context.Context, taskID int64, appealID *int64) error
	RelinkApplicationAppeal(ctx context.Context, appID, fromAppealID, toAppealID int64) error
	RelinkCallAppeal(ctx context.Context, callID, fromAppealID, toAppealID, actorID int64) error
	CountAppealCompletionStats(ctx context.Context, appealID int64) (validCerts int, openApps int, err error)
	UpdateCallTriage(ctx context.Context, callID int64, status, reason string, callbackOf *int64) error
	ListTriageCalls(ctx context.Context, limit, offset int, sub *int64) ([]CallRecord, int, error)
	FindAppealsByPhone(ctx context.Context, phone string, includeClosed bool) ([]Appeal, error)
	BuildAppealReport(ctx context.Context, f AppealFilter) (*AppealReport, error)
}

const appealSelectCols = `
	ap.id, ap.started_at, ap.created_at, ap.updated_at, ap.closed_at,
	ap.contractor_id, COALESCE(c.name, ''),
	ap.phone, ap.subdivision_id, COALESCE(sub.name, ''),
	ap.address_id, COALESCE(addr.address, ''),
	ap.equipment_id, COALESCE(eq.name, ''),
	ap.subject, ap.description, ap.direction, ap.initiative, ap.initial_channel,
	ap.traffic_source_id, ap.status, ap.responsible_user_id,
	ap.next_action, ap.next_action_due_at, ap.outcome, ap.loss_reason, ap.loss_comment,
	ap.version, ap.created_by, ap.deleted,
	(SELECT COUNT(*) FROM crm_appeal_calls ac WHERE ac.appeal_id = ap.id),
	(SELECT COUNT(*) FROM crm_applications a WHERE a.appeal_id = ap.id AND NOT a.deleted),
	(SELECT COUNT(*) FROM crm_certificates cert JOIN crm_applications a ON a.id = cert.application_id WHERE a.appeal_id = ap.id AND NOT a.deleted AND NOT cert.deleted),
	(SELECT COUNT(*) FROM crm_tasks t WHERE t.appeal_id = ap.id AND NOT t.deleted)
`

const appealFromJoins = `
	FROM crm_appeals ap
	LEFT JOIN crm_contractors c ON c.id = ap.contractor_id
	LEFT JOIN crm_subdivisions sub ON sub.id = ap.subdivision_id
	LEFT JOIN crm_contractor_addresses addr ON addr.id = ap.address_id
	LEFT JOIN crm_equipments eq ON eq.id = ap.equipment_id
`

func scanAppeal(row pgx.Row) (*Appeal, error) {
	var a Appeal
	err := row.Scan(
		&a.ID, &a.StartedAt, &a.CreatedAt, &a.UpdatedAt, &a.ClosedAt,
		&a.ContractorID, &a.ContractorName,
		&a.Phone, &a.SubdivisionID, &a.SubdivisionName,
		&a.AddressID, &a.AddressText,
		&a.EquipmentID, &a.EquipmentName,
		&a.Subject, &a.Description, &a.Direction, &a.Initiative, &a.InitialChannel,
		&a.TrafficSourceID, &a.Status, &a.ResponsibleUserID,
		&a.NextAction, &a.NextActionDueAt, &a.Outcome, &a.LossReason, &a.LossComment,
		&a.Version, &a.CreatedBy, &a.Deleted,
		&a.CallsCount, &a.ApplicationsCount, &a.CertificatesCount, &a.TasksCount,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, platform.NewNotFound("Обращение не найдено")
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func buildAppealWhere(f AppealFilter) (string, []any) {
	where := []string{"ap.deleted = FALSE"}
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		p := addArg("%" + q + "%")
		where = append(where, fmt.Sprintf(
			"(CAST(ap.id AS TEXT) = %s OR ap.phone ILIKE %s OR ap.subject ILIKE %s OR COALESCE(c.name, '') ILIKE %s)",
			addArg(q), p, p, p,
		))
	}
	if f.Status != "" {
		where = append(where, "ap.status = "+addArg(f.Status))
	}
	if f.Outcome != "" {
		where = append(where, "ap.outcome = "+addArg(f.Outcome))
	}
	if f.Initiative != "" {
		where = append(where, "ap.initiative = "+addArg(f.Initiative))
	}
	if f.InitialChannel != "" {
		where = append(where, "ap.initial_channel = "+addArg(f.InitialChannel))
	}
	if f.Direction != "" {
		where = append(where, "ap.direction = "+addArg(f.Direction))
	}
	if f.SubdivisionID != nil {
		where = append(where, "ap.subdivision_id = "+addArg(*f.SubdivisionID))
	}
	if f.ResponsibleUserID != nil {
		where = append(where, "ap.responsible_user_id = "+addArg(*f.ResponsibleUserID))
	}
	if f.ContractorID != nil {
		where = append(where, "ap.contractor_id = "+addArg(*f.ContractorID))
	}
	if f.Phone != "" {
		where = append(where, "ap.phone ILIKE "+addArg("%"+strings.TrimSpace(f.Phone)+"%"))
	}
	if f.From != nil {
		where = append(where, "ap.started_at >= "+addArg(*f.From))
	}
	if f.To != nil {
		where = append(where, "ap.started_at < "+addArg(*f.To))
	}
	return " WHERE " + strings.Join(where, " AND "), args
}

func (r *PgRepository) ListAppeals(ctx context.Context, f AppealFilter) ([]Appeal, int, error) {
	whereSQL, args := buildAppealWhere(f)
	var total int
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) "+appealFromJoins+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	args = append(args, limit, offset)
	q := "SELECT " + appealSelectCols + appealFromJoins + whereSQL +
		fmt.Sprintf(" ORDER BY ap.started_at DESC, ap.id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]Appeal, 0)
	for rows.Next() {
		item, err := scanAppeal(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *item)
	}
	return out, total, rows.Err()
}

func (r *PgRepository) GetAppeal(ctx context.Context, id int64) (*Appeal, error) {
	return scanAppeal(r.db.QueryRow(ctx,
		"SELECT "+appealSelectCols+appealFromJoins+" WHERE ap.id = $1 AND ap.deleted = FALSE", id))
}

func (r *PgRepository) CreateAppeal(ctx context.Context, a *Appeal) error {
	return r.db.QueryRow(ctx, `
		INSERT INTO crm_appeals (
			started_at, contractor_id, phone, subdivision_id, address_id, equipment_id,
			subject, description, direction, initiative, initial_channel, traffic_source_id,
			status, responsible_user_id, next_action, next_action_due_at,
			outcome, loss_reason, loss_comment, created_by
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11, $12,
			$13, $14, $15, $16,
			$17, $18, $19, $20
		)
		RETURNING id, created_at, updated_at, version
	`, a.StartedAt, a.ContractorID, a.Phone, a.SubdivisionID, a.AddressID, a.EquipmentID,
		a.Subject, a.Description, a.Direction, a.Initiative, a.InitialChannel, a.TrafficSourceID,
		a.Status, a.ResponsibleUserID, a.NextAction, a.NextActionDueAt,
		a.Outcome, a.LossReason, a.LossComment, a.CreatedBy,
	).Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.Version)
}

func (r *PgRepository) CreateAppealWithCalls(ctx context.Context, a *Appeal, callIDs []int64, createdBy int64) error {
	run := func(q platform.Querier) error {
		if err := NewPgRepository(q).CreateAppeal(ctx, a); err != nil {
			return err
		}
		for _, callID := range callIDs {
			if callID <= 0 {
				continue
			}
			if _, err := q.Exec(ctx, `
				INSERT INTO crm_appeal_calls (appeal_id, call_id, linked_by)
				VALUES ($1, $2, $3)
				ON CONFLICT (appeal_id, call_id) DO NOTHING
			`, a.ID, callID, createdBy); err != nil {
				return err
			}
			if _, err := q.Exec(ctx, `UPDATE crm_calls SET triage_status = $2, updated_at = now() WHERE id = $1 AND triage_status = $3`,
				callID, TriageStatusLinked, TriageStatusPending); err != nil {
				return err
			}
		}
		return nil
	}
	if tx, ok := r.db.(pgx.Tx); ok {
		return run(tx)
	}
	if b, ok := r.db.(interface {
		Begin(context.Context) (pgx.Tx, error)
	}); ok {
		tx, err := b.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := run(tx); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	return platform.NewNotConfigured("Недоступна транзакция CRM")
}

func (r *PgRepository) UpdateAppeal(ctx context.Context, a *Appeal, expectedVersion int) error {
	if expectedVersion <= 0 {
		return platform.NewValidation("Укажите актуальную версию карточки обращения", map[string]string{"version": "должно быть больше 0"})
	}
	var newVersion int
	err := r.db.QueryRow(ctx, `
		UPDATE crm_appeals
		SET started_at=$2, closed_at=$3, contractor_id=$4, phone=$5, subdivision_id=$6,
		    address_id=$7, equipment_id=$8, subject=$9, description=$10, direction=$11,
		    initiative=$12, initial_channel=$13, traffic_source_id=$14, status=$15,
		    responsible_user_id=$16, next_action=$17, next_action_due_at=$18,
		    outcome=$19, loss_reason=$20, loss_comment=$21,
		    version=version+1, updated_at=now()
		WHERE id=$1 AND deleted=FALSE AND version = $22
		RETURNING version, updated_at
	`, a.ID, a.StartedAt, a.ClosedAt, a.ContractorID, a.Phone, a.SubdivisionID,
		a.AddressID, a.EquipmentID, a.Subject, a.Description, a.Direction,
		a.Initiative, a.InitialChannel, a.TrafficSourceID, a.Status,
		a.ResponsibleUserID, a.NextAction, a.NextActionDueAt,
		a.Outcome, a.LossReason, a.LossComment, expectedVersion,
	).Scan(&newVersion, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return platform.NewConflict("Карточка обращения была изменена другим пользователем, обновите данные")
	}
	if err != nil {
		return err
	}
	a.Version = newVersion
	return nil
}

func (r *PgRepository) LinkCallToAppeal(ctx context.Context, appealID, callID, linkedBy int64) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO crm_appeal_calls (appeal_id, call_id, linked_by)
		VALUES ($1, $2, $3)
		ON CONFLICT (appeal_id, call_id) DO NOTHING
	`, appealID, callID, linkedBy)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `UPDATE crm_calls SET triage_status = $2, updated_at = now() WHERE id = $1 AND triage_status = $3`,
		callID, TriageStatusLinked, TriageStatusPending)
	return err
}

func (r *PgRepository) UnlinkCallFromAppeal(ctx context.Context, appealID, callID int64) error {
	if err := platform.ExecExpectingOne(ctx, r.db, `DELETE FROM crm_appeal_calls WHERE appeal_id = $1 AND call_id = $2`, "Связь уже удалена", appealID, callID); err != nil {
		return err
	}
	_, err := r.db.Exec(ctx, `UPDATE crm_calls SET triage_status='pending' WHERE id=$1 AND direction IN ('in','inbound') AND status='missed' AND answer_time IS NULL AND ended_at IS NOT NULL AND triage_status='linked' AND NOT EXISTS (SELECT 1 FROM crm_appeal_calls WHERE call_id=$1)`, callID)
	return err
}

func (r *PgRepository) ListAppealCalls(ctx context.Context, appealID int64) ([]CallRecord, error) {
	rows, err := r.db.Query(ctx, `
		SELECT cl.id, cl.external_call_id, cl.entry_id, cl.triage_status, cl.triage_reason, cl.callback_of_call_id,
		       cl.abonent_id, cl.ext_tracking_id, cl.direction, cl.status,
		       cl.caller_phone, cl.callee_phone, cl.sip_login, cl.user_id, cl.contractor_id,
		       COALESCE(c.name, ''), cl.traffic_source_id, cl.caller_type, cl.call_result,
		       cl.type_of_appeal, cl.comment, cl.record_url, cl.duration_sec,
		       cl.started_at, cl.answer_time, cl.ended_at, cl.created_at, cl.updated_at
		FROM crm_appeal_calls ac
		JOIN crm_calls cl ON cl.id = ac.call_id
		LEFT JOIN crm_contractors c ON c.id = cl.contractor_id
		WHERE ac.appeal_id = $1
		ORDER BY cl.started_at ASC, cl.id ASC
	`, appealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CallRecord, 0)
	for rows.Next() {
		var rec CallRecord
		if err := rows.Scan(
			&rec.ID, &rec.ExternalCallID, &rec.EntryID, &rec.TriageStatus, &rec.TriageReason, &rec.CallbackOfCallID,
			&rec.AbonentID, &rec.ExtTrackingID, &rec.Direction, &rec.Status,
			&rec.CallerPhone, &rec.CalleePhone, &rec.SipLogin, &rec.UserID, &rec.ContractorID,
			&rec.ContractorName, &rec.TrafficSourceID, &rec.CallerType, &rec.CallResult,
			&rec.TypeOfAppeal, &rec.Comment, &rec.RecordURL, &rec.DurationSec,
			&rec.StartedAt, &rec.AnswerTime, &rec.EndedAt, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *PgRepository) ListAppealApplications(ctx context.Context, appealID int64) ([]Application, error) {
	rows, err := r.db.Query(ctx, `
		SELECT a.id, COALESCE(a.contractor_id, 0), COALESCE(c.name, ''), COALESCE(a.address_id, 0), COALESCE(addr.address, ''),
		       a.engineer_id, a.subdivision_id, a.planned_sum, a.plan_datetime_from, a.plan_datetime_to,
		       a.status, a.is_complete, a.is_duty, a.comment, a.appeal_id, a.created_at, a.updated_at
		FROM crm_applications a
		LEFT JOIN crm_contractors c ON c.id = a.contractor_id
		LEFT JOIN crm_contractor_addresses addr ON addr.id = a.address_id
		WHERE a.appeal_id = $1 AND a.deleted = FALSE
		ORDER BY a.plan_datetime_from ASC, a.id ASC
	`, appealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Application, 0)
	for rows.Next() {
		var app Application
		var start, end *time.Time
		if err := rows.Scan(
			&app.ID, &app.ContractorID, &app.ContractorName, &app.AddressID, &app.AddressText,
			&app.EngineerID, &app.SubdivisionID, &app.PlannedSum, &start, &end,
			&app.Status, &app.IsComplete, &app.IsDuty, &app.Comment, &app.AppealID, &app.CreatedAt, &app.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if start != nil {
			app.PlanDatetimeFrom = *start
		}
		if end != nil {
			app.PlanDatetimeTo = *end
		}
		app.Incomplete = start == nil || end == nil
		out = append(out, app)
	}
	return out, rows.Err()
}

func (r *PgRepository) ListAppealCertificates(ctx context.Context, appealID int64) ([]Certificate, error) {
	rows, err := r.db.Query(ctx, `
		SELECT cert.id, cert.application_id, cert.contractor_id, COALESCE(c.name, ''),
		       cert.address_id, cert.engineer_id, cert.work_date,
		       cert.status, cert.total_amount, cert.payment_method, cert.comment, cert.created_at, cert.updated_at
		FROM crm_certificates cert
		JOIN crm_applications a ON a.id = cert.application_id
		LEFT JOIN crm_contractors c ON c.id = cert.contractor_id
		WHERE a.appeal_id = $1 AND a.deleted = FALSE AND cert.deleted = FALSE
		ORDER BY cert.work_date ASC, cert.id ASC
	`, appealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Certificate, 0)
	for rows.Next() {
		var cert Certificate
		if err := rows.Scan(
			&cert.ID, &cert.ApplicationID, &cert.ContractorID, &cert.ContractorName,
			&cert.AddressID, &cert.EngineerID, &cert.WorkDate,
			&cert.Status, &cert.TotalAmount, &cert.PaymentMethod, &cert.Comment, &cert.CreatedAt, &cert.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, cert)
	}
	return out, rows.Err()
}

func (r *PgRepository) ListAppealTasks(ctx context.Context, appealID int64) ([]Task, error) {
	rows, err := r.db.Query(ctx, `
		SELECT t.id, t.contractor_id, COALESCE(c.name, ''), t.application_id, t.appeal_id,
		       t.task_type, t.title, t.description, t.status, t.priority,
		       t.assigned_user_id,t.subdivision_id, t.plan_datetime_to, t.execution_datetime, t.created_at, t.updated_at
		FROM crm_tasks t
		LEFT JOIN crm_contractors c ON c.id = t.contractor_id
		WHERE t.appeal_id = $1 AND t.deleted = FALSE
		ORDER BY t.created_at ASC, t.id ASC
	`, appealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Task, 0)
	for rows.Next() {
		var t Task
		var deadline *time.Time
		if err := rows.Scan(
			&t.ID, &t.ContractorID, &t.ContractorName, &t.ApplicationID, &t.AppealID,
			&t.TaskType, &t.Title, &t.Description, &t.Status, &t.Priority,
			&t.AssignedUserID, &t.SubdivisionID, &deadline, &t.ExecutionDatetime, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if deadline != nil {
			t.PlanDatetimeTo = *deadline
		} else {
			t.MissingDeadline = true
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *PgRepository) ListAppealContacts(ctx context.Context, appealID int64) ([]CRMContact, error) {
	rows, err := r.db.Query(ctx, `
		SELECT ct.id, ct.source, ct.external_id, ct.phone, ct.contractor_id,
		       ct.contacted_at, ct.summary, ct.payload, ct.triage_status, ct.triage_reason, ct.created_at
		FROM crm_appeal_contacts ac
		JOIN crm_contacts ct ON ct.id = ac.contact_id
		WHERE ac.appeal_id = $1
		ORDER BY ct.contacted_at ASC, ct.id ASC
	`, appealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CRMContact, 0)
	for rows.Next() {
		var ct CRMContact
		if err := rows.Scan(
			&ct.ID, &ct.Source, &ct.ExternalID, &ct.Phone, &ct.ContractorID,
			&ct.ContactedAt, &ct.Summary, &ct.Payload, &ct.TriageStatus, &ct.TriageReason, &ct.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, ct)
	}
	return out, rows.Err()
}

func (r *PgRepository) ListAppealEvents(ctx context.Context, appealID int64) ([]AppealEvent, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, appeal_id, actor_user_id, actor_source, action, old_values, new_values, reason, operation_id, created_at
		FROM crm_appeal_events
		WHERE appeal_id = $1
		ORDER BY created_at DESC, id DESC
	`, appealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AppealEvent, 0)
	for rows.Next() {
		var ev AppealEvent
		if err := rows.Scan(
			&ev.ID, &ev.AppealID, &ev.ActorUserID, &ev.ActorSource, &ev.Action,
			&ev.OldValues, &ev.NewValues, &ev.Reason, &ev.OperationID, &ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (r *PgRepository) CreateAppealEvent(ctx context.Context, ev *AppealEvent) error {
	oldV := ev.OldValues
	if len(oldV) == 0 {
		oldV = json.RawMessage(`{}`)
	}
	newV := ev.NewValues
	if len(newV) == 0 {
		newV = json.RawMessage(`{}`)
	}
	return r.db.QueryRow(ctx, `
		INSERT INTO crm_appeal_events (appeal_id, actor_user_id, actor_source, action, old_values, new_values, reason, operation_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at
	`, ev.AppealID, ev.ActorUserID, ev.ActorSource, ev.Action, oldV, newV, ev.Reason, ev.OperationID).Scan(&ev.ID, &ev.CreatedAt)
}

func (r *PgRepository) CreateContact(ctx context.Context, c *CRMContact) error {
	payload := c.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	if strings.TrimSpace(c.ExternalID) != "" {
		return r.db.QueryRow(ctx, `
			INSERT INTO crm_contacts (source, external_id, phone, contractor_id, contacted_at, summary, payload, triage_status, triage_reason)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (source, external_id) WHERE external_id <> ''
			DO UPDATE SET payload = CASE WHEN EXCLUDED.payload='{}'::jsonb THEN crm_contacts.payload ELSE EXCLUDED.payload END,
 phone=COALESCE(NULLIF(EXCLUDED.phone,''),crm_contacts.phone),summary=COALESCE(NULLIF(EXCLUDED.summary,''),crm_contacts.summary),
 contractor_id=COALESCE(crm_contacts.contractor_id,EXCLUDED.contractor_id),contacted_at=LEAST(crm_contacts.contacted_at,EXCLUDED.contacted_at)
			RETURNING id, created_at, triage_status, triage_reason,phone,contractor_id,contacted_at,summary,payload
		`, c.Source, c.ExternalID, c.Phone, c.ContractorID, c.ContactedAt, c.Summary, payload, c.TriageStatus, c.TriageReason).
			Scan(&c.ID, &c.CreatedAt, &c.TriageStatus, &c.TriageReason, &c.Phone, &c.ContractorID, &c.ContactedAt, &c.Summary, &c.Payload)
	}
	return r.db.QueryRow(ctx, `
		INSERT INTO crm_contacts (source, external_id, phone, contractor_id, contacted_at, summary, payload, triage_status, triage_reason)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at
	`, c.Source, c.ExternalID, c.Phone, c.ContractorID, c.ContactedAt, c.Summary, payload, c.TriageStatus, c.TriageReason).Scan(&c.ID, &c.CreatedAt)
}

func (r *PgRepository) LinkContactToAppeal(ctx context.Context, appealID, contactID, linkedBy int64) error {
	tag, err := r.db.Exec(ctx, `
		INSERT INTO crm_appeal_contacts (appeal_id, contact_id, linked_by)
		VALUES ($1, $2, $3)
		ON CONFLICT (appeal_id, contact_id) DO NOTHING
	`, appealID, contactID, linkedBy)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errContactAlreadyLinked
	}
	_, err = r.db.Exec(ctx, `UPDATE crm_contacts SET triage_status = $2 WHERE id = $1 AND triage_status = $3`,
		contactID, TriageStatusLinked, TriageStatusPending)
	return err
}

func (r *PgRepository) LinkTaskToAppeal(ctx context.Context, taskID int64, appealID *int64) error {
	return platform.ExecExpectingOne(ctx, r.db, `
		UPDATE crm_tasks SET appeal_id = $2, updated_at = now()
		WHERE id = $1 AND deleted = FALSE AND (appeal_id IS NULL OR appeal_id=$2)
	`, "Задача не найдена", taskID, appealID)
}

func (r *PgRepository) RelinkApplicationAppeal(ctx context.Context, appID, fromAppealID, toAppealID int64) error {
	return platform.ExecExpectingOne(ctx, r.db, `
		UPDATE crm_applications SET appeal_id = $3, updated_at = now()
		WHERE id = $1 AND deleted = FALSE
		  AND (($2::bigint = 0 AND appeal_id IS NULL) OR ($2 > 0 AND appeal_id = $2))
	`, "Заявка не найдена или не принадлежит исходному обращению", appID, fromAppealID, toAppealID)
}

func (r *PgRepository) RelinkCallAppeal(ctx context.Context, callID, fromAppealID, toAppealID, actorID int64) error {
	if fromAppealID > 0 {
		if err := platform.ExecExpectingOne(ctx, r.db, `DELETE FROM crm_appeal_calls WHERE appeal_id = $1 AND call_id = $2`, "Связь уже изменена", fromAppealID, callID); err != nil {
			return err
		}
	}
	return r.LinkCallToAppeal(ctx, toAppealID, callID, actorID)
}

func (r *PgRepository) CountAppealCompletionStats(ctx context.Context, appealID int64) (int, int, error) {
	if _, err := r.db.Exec(ctx, "SELECT id FROM crm_appeals WHERE id=$1 FOR UPDATE", appealID); err != nil {
		return 0, 0, err
	}
	var validCerts, openApps int
	err := r.db.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*)
			 FROM crm_certificates cert
			 JOIN crm_applications a ON a.id = cert.application_id
			 WHERE a.appeal_id = $1 AND a.deleted = FALSE AND cert.deleted = FALSE AND cert.status = $2),
			(SELECT COUNT(*)
			 FROM crm_applications a
			 WHERE a.appeal_id = $1 AND a.deleted = FALSE AND a.is_complete = FALSE AND a.status <> $3)
	`, appealID, StatusProcessed, StatusCancelled).Scan(&validCerts, &openApps)
	return validCerts, openApps, err
}

func (r *PgRepository) UpdateCallTriage(ctx context.Context, callID int64, status, reason string, callbackOf *int64) error {
	return platform.ExecExpectingOne(ctx, r.db, `
		UPDATE crm_calls
		SET triage_status = $2, triage_reason = $3, callback_of_call_id = COALESCE($4, callback_of_call_id), updated_at = now()
		WHERE id = $1
	`, "Звонок не найден", callID, status, reason, callbackOf)
}

const triageScope = `($2::bigint IS NULL OR c.subdivision_id=$2 OR EXISTS (SELECT 1 FROM crm_sip_accounts sa WHERE sa.abonent_id=cl.abonent_id AND sa.subdivision_id=$2))`

func (r *PgRepository) ListTriageCalls(ctx context.Context, limit, offset int, sub *int64) ([]CallRecord, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM crm_calls cl LEFT JOIN crm_contractors c ON c.id=cl.contractor_id WHERE cl.triage_status=$1 AND `+triageScope, TriageStatusPending, sub).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT cl.id, cl.external_call_id, cl.entry_id, cl.triage_status, cl.triage_reason, cl.callback_of_call_id,
		       cl.abonent_id, cl.ext_tracking_id, cl.direction, cl.status,
		       cl.caller_phone, cl.callee_phone, cl.sip_login, cl.user_id, cl.contractor_id,
		       COALESCE(c.name, ''), cl.traffic_source_id, cl.caller_type, cl.call_result,
		       cl.type_of_appeal, cl.comment, cl.record_url, cl.duration_sec,
		       cl.started_at, cl.answer_time, cl.ended_at, cl.created_at, cl.updated_at
		FROM crm_calls cl
		LEFT JOIN crm_contractors c ON c.id = cl.contractor_id
		WHERE cl.triage_status = $1 AND `+triageScope+` ORDER BY cl.started_at DESC, cl.id DESC LIMIT $3 OFFSET $4
	`, TriageStatusPending, sub, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]CallRecord, 0)
	for rows.Next() {
		var rec CallRecord
		if err := rows.Scan(
			&rec.ID, &rec.ExternalCallID, &rec.EntryID, &rec.TriageStatus, &rec.TriageReason, &rec.CallbackOfCallID,
			&rec.AbonentID, &rec.ExtTrackingID, &rec.Direction, &rec.Status,
			&rec.CallerPhone, &rec.CalleePhone, &rec.SipLogin, &rec.UserID, &rec.ContractorID,
			&rec.ContractorName, &rec.TrafficSourceID, &rec.CallerType, &rec.CallResult,
			&rec.TypeOfAppeal, &rec.Comment, &rec.RecordURL, &rec.DurationSec,
			&rec.StartedAt, &rec.AnswerTime, &rec.EndedAt, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		out = append(out, rec)
	}
	return out, total, rows.Err()
}

func appealPhoneDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (r *PgRepository) FindAppealsByPhone(ctx context.Context, phone string, includeClosed bool) ([]Appeal, error) {
	digits := appealPhoneDigits(phone)
	if len(digits) == 11 && (digits[0] == '7' || digits[0] == '8') {
		digits = digits[1:]
	}
	if digits == "" {
		return []Appeal{}, nil
	}
	cond := "ap.deleted = FALSE AND regexp_replace(ap.phone, '[^0-9]', '', 'g') LIKE '%' || $1"
	if !includeClosed {
		cond += " AND ap.status <> 'closed'"
	}
	rows, err := r.db.Query(ctx, "SELECT "+appealSelectCols+appealFromJoins+" WHERE "+cond+" ORDER BY ap.started_at DESC LIMIT 20", digits)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Appeal, 0)
	for rows.Next() {
		item, err := scanAppeal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (r *PgRepository) BuildAppealReport(ctx context.Context, f AppealFilter) (*AppealReport, error) {
	if pool, ok := r.db.(interface {
		BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
	}); ok {
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		if err != nil {
			return nil, err
		}
		defer tx.Rollback(context.Background())
		return NewPgRepository(tx).readAppealReport(ctx, f)
	}
	return r.readAppealReport(ctx, f)
}
func (r *PgRepository) readAppealReport(ctx context.Context, f AppealFilter) (*AppealReport, error) {
	whereSQL, args := buildAppealWhere(f)
	rows, err := r.db.Query(ctx, `
  SELECT ap.id, ap.started_at, ap.created_at, ap.closed_at,
		       COALESCE(sub.name, ''), COALESCE(c.name, ''), ap.phone, ap.subject,
		       ap.direction, ap.initiative, ap.initial_channel, ap.status, ap.outcome, ap.loss_reason
		`+appealFromJoins+whereSQL+` ORDER BY ap.started_at ASC, ap.id ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	report := &AppealReport{
		Rows:                   make([]AppealReportRow, 0),
		ClosedWithoutAppByLoss: make(map[string]int),
	}
	appealIdx := make(map[int64]int)
	var appealIDs []int64
	for rows.Next() {
		var row AppealReportRow
		if err := rows.Scan(
			&row.AppealID, &row.StartedAt, &row.CreatedAt, &row.ClosedAt,
			&row.SubdivisionName, &row.ContractorName, &row.Phone, &row.Subject,
			&row.Direction, &row.Initiative, &row.InitialChannel, &row.Status, &row.Outcome, &row.LossReason,
		); err != nil {
			return nil, err
		}
		row.CallIDs = make([]int64, 0)
		row.ApplicationIDs = make([]int64, 0)
		row.CertificateIDs = make([]int64, 0)
		appealIdx[row.AppealID] = len(report.Rows)
		appealIDs = append(appealIDs, row.AppealID)
		report.Rows = append(report.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	report.TotalAppeals = len(report.Rows)
	if len(appealIDs) == 0 {
		return report, nil
	}

	// Независимая агрегация звонков, заявок и актов без декартова произведения.

	cRows, err := r.db.Query(ctx, `SELECT appeal_id, call_id FROM crm_appeal_calls WHERE appeal_id = ANY($1) ORDER BY call_id`, appealIDs)
	if err != nil {
		return nil, err
	}
	for cRows.Next() {
		var apID, callID int64
		if err := cRows.Scan(&apID, &callID); err != nil {
			cRows.Close()
			return nil, err
		}
		idx := appealIdx[apID]
		report.Rows[idx].CallIDs = append(report.Rows[idx].CallIDs, callID)

	}
	cRows.Close()
	if err := cRows.Err(); err != nil {
		return nil, err
	}

	aRows, err := r.db.Query(ctx, `SELECT appeal_id, id FROM crm_applications WHERE appeal_id = ANY($1) AND deleted = FALSE ORDER BY id`, appealIDs)
	if err != nil {
		return nil, err
	}
	for aRows.Next() {
		var apID, appID int64
		if err := aRows.Scan(&apID, &appID); err != nil {
			aRows.Close()
			return nil, err
		}
		idx := appealIdx[apID]
		report.Rows[idx].ApplicationIDs = append(report.Rows[idx].ApplicationIDs, appID)

	}
	aRows.Close()
	if err := aRows.Err(); err != nil {
		return nil, err
	}

	uniqueCerts := make(map[int64]float64)
	certRows, err := r.db.Query(ctx, `
		SELECT a.appeal_id, cert.id, cert.total_amount
		FROM crm_certificates cert
		JOIN crm_applications a ON a.id = cert.application_id
		WHERE a.appeal_id = ANY($1) AND a.deleted = FALSE AND cert.deleted = FALSE AND cert.status = $2
		ORDER BY cert.id
	`, appealIDs, StatusProcessed)
	if err != nil {
		return nil, err
	}
	for certRows.Next() {
		var apID, certID int64
		var amount float64
		if err := certRows.Scan(&apID, &certID, &amount); err != nil {
			certRows.Close()
			return nil, err
		}
		idx := appealIdx[apID]
		report.Rows[idx].CertificateIDs = append(report.Rows[idx].CertificateIDs, certID)
		report.Rows[idx].TotalAmount += amount
		uniqueCerts[certID] = amount
	}
	certRows.Close()
	if err := certRows.Err(); err != nil {
		return nil, err
	}

	return summarizeAppeals(report.Rows, uniqueCerts), nil
}
func summarizeAppeals(rows []AppealReportRow, uniqueCerts map[int64]float64) *AppealReport {
	report := &AppealReport{Rows: rows, TotalAppeals: len(rows), ClosedWithoutAppByLoss: map[string]int{}}
	if len(rows) == 0 {
		return report
	}
	uniqueCalls := map[int64]bool{}
	uniqueApps := map[int64]bool{}
	for _, row := range report.Rows {
		for _, id := range row.CallIDs {
			uniqueCalls[id] = true
		}
		for _, id := range row.ApplicationIDs {
			uniqueApps[id] = true
		}
		if len(row.ApplicationIDs) > 0 {
			report.WithApplication++
		} else if row.Status == AppealStatusClosed {
			key := row.LossReason
			if key == "" {
				key = row.Outcome
			}
			report.ClosedWithoutAppByLoss[key]++
		}
		if len(row.CertificateIDs) > 0 {
			report.WithCompletedCert++
		}
	}
	report.UniqueCallsCount = len(uniqueCalls)
	report.UniqueApplicationsCount = len(uniqueApps)
	report.UniqueCertificatesCount = len(uniqueCerts)
	for _, amount := range uniqueCerts {
		report.TotalAmount += amount
	}
	rate := math.Round(float64(report.WithApplication)/float64(report.TotalAppeals)*10000) / 100
	report.ConversionRate = &rate
	return report
}
