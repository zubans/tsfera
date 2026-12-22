package crm

import (
	"context"
	"github.com/zubans/tsfera/backend/pkg/platform"
	"net/http"
)

type CallRules struct {
	QuarterlyEnabled bool `json:"quarterly_enabled"`
	PeriodMonths     int  `json:"period_months"`
	RenewalEnabled   bool `json:"renewal_enabled"`
	LeadDays         int  `json:"lead_days"`
	VisitDays        int  `json:"visit_days"`
	SkipBusy         bool `json:"skip_busy"`
	AutoCancel       bool `json:"auto_cancel"`
}

func (r *PgRepository) CallRules(ctx context.Context) (CallRules, error) {
	var v CallRules
	err := r.db.QueryRow(ctx, `SELECT quarterly_enabled, period_months, renewal_enabled, lead_days, visit_days, skip_busy, auto_cancel FROM crm_call_rules WHERE singleton`).Scan(&v.QuarterlyEnabled, &v.PeriodMonths, &v.RenewalEnabled, &v.LeadDays, &v.VisitDays, &v.SkipBusy, &v.AutoCancel)
	return v, err
}

func (r *PgRepository) SaveCallRules(ctx context.Context, v CallRules) error {
	return platform.ExecExpectingOne(ctx, r.db, `UPDATE crm_call_rules SET quarterly_enabled=$1, period_months=$2, renewal_enabled=$3, lead_days=$4, visit_days=$5, skip_busy=$6, auto_cancel=$7 WHERE singleton`, "Настройки обзвона не найдены", v.QuarterlyEnabled, v.PeriodMonths, v.RenewalEnabled, v.LeadDays, v.VisitDays, v.SkipBusy, v.AutoCancel)
}

func (h *Handler) callRules(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method == http.MethodPost {
		var v CallRules
		if err := platform.DecodeJSON(r, &v); err != nil {
			platform.WriteError(w, h.logger, err)
			return
		}
		if v.PeriodMonths < 1 || v.PeriodMonths > 12 || v.LeadDays < 1 || v.LeadDays > 90 || v.VisitDays < 1 || v.VisitDays > 90 {
			platform.WriteError(w, h.logger, platform.NewValidation("Период обзвона от 1 до 12 месяцев, сроки от 1 до 90 дней", nil))
			return
		}
		if err := h.svc.repo.SaveCallRules(ctx, v); err != nil {
			platform.WriteError(w, h.logger, err)
			return
		}
		ac, _ := platform.AuthFromContext(ctx)
		h.svc.logChange(ctx, ac, "call_rules", 1, "update", v)
		platform.WriteJSON(w, http.StatusOK, v)
		return
	}
	v, err := h.svc.repo.CallRules(ctx)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, v)
}

const hasRenewalSQL = `EXISTS (
 SELECT 1 FROM crm_maintenance_contracts newer
 WHERE newer.contractor_id=mc.contractor_id AND newer.address_id=mc.address_id
 AND NOT newer.deleted AND newer.status IN (1,2)
 AND newer.valid_from>mc.valid_from AND newer.valid_to>mc.valid_to
)`
const hasVisitSQL = `EXISTS (
 SELECT 1 FROM crm_applications a
 WHERE a.contractor_id=mc.contractor_id AND a.address_id=mc.address_id
 AND NOT a.deleted AND a.status=1 AND NOT a.is_complete
 AND a.plan_datetime_to>=clock_at
 AND a.plan_datetime_from<=clock_at+rules.visit_days*interval '24 hours'
)`
const currentContractSQL = `(NOT mc.deleted AND mc.status IN (1,2) AND today BETWEEN mc.valid_from AND mc.valid_to)`
const renewalSQL = `(` + currentContractSQL + ` AND mc.valid_to<=today+rules.lead_days AND NOT ` + hasRenewalSQL + ` AND NOT ` + hasVisitSQL + `)`
const clockSQL = ` CROSS JOIN crm_call_rules rules
 CROSS JOIN (SELECT now() AS clock_at, (now() AT TIME ZONE 'Europe/Moscow')::date AS today) business_clock `

func (r *PgRepository) CancelObsoleteCalls(ctx context.Context) error {
	_, err := r.db.Exec(ctx, `WITH RECURSIVE obsolete AS (
 SELECT t.id FROM crm_tasks t JOIN crm_maintenance_contracts mc ON mc.id=t.contract_id `+clockSQL+`
 WHERE rules.auto_cancel AND t.auto_period IS NOT NULL AND NOT t.deleted AND t.status IN (1,2,4)
 AND (NOT `+currentContractSQL+` OR
 (t.task_type='prolongation' AND (mc.valid_to<>t.auto_period OR `+hasRenewalSQL+` OR `+hasVisitSQL+`)))
 UNION
 SELECT child.id FROM crm_tasks child JOIN obsolete o ON child.prev_task_id=o.id
 WHERE child.task_type='no_answer' AND NOT child.deleted
 )
 UPDATE crm_tasks SET status=6, auto_cancelled=true, is_urgent=false, updated_at=now(),
 note=concat_ws(E'\\n',nullif(note,''),'Автоотмена: изменился срок или статус договора, оформлено продление либо запланирован визит.')
 WHERE id IN (SELECT id FROM obsolete) AND status IN (1,2)`)
	return err
}

func (r *PgRepository) ClaimPoolTask(ctx context.Context, id, uid int64) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE crm_tasks SET assigned_user_id=$2,status=2,updated_at=now()
 WHERE id=$1 AND assigned_user_id IS NULL AND status IN (1,2) AND NOT deleted`, id, uid)
	return tag.RowsAffected() == 1, err
}
func (r *PgRepository) BusyCallUsers(ctx context.Context) (map[int64]bool, error) {
	rows, err := r.db.Query(ctx, `SELECT DISTINCT user_id FROM crm_calls WHERE user_id IS NOT NULL AND ended_at IS NULL
 AND status IN ('ringing','answered','held','connected') AND started_at>now()-interval '4 hours'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
