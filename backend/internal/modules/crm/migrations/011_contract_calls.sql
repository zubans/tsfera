CREATE TABLE crm_call_rules (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    quarterly_enabled boolean NOT NULL DEFAULT true,
    period_months int NOT NULL DEFAULT 3 CHECK (period_months BETWEEN 1 AND 12),
    renewal_enabled boolean NOT NULL DEFAULT true,
    lead_days int NOT NULL DEFAULT 7 CHECK (lead_days BETWEEN 1 AND 90),
    visit_days int NOT NULL DEFAULT 14 CHECK (visit_days BETWEEN 1 AND 90),
    skip_busy boolean NOT NULL DEFAULT true,
    auto_cancel boolean NOT NULL DEFAULT true
);
INSERT INTO crm_call_rules DEFAULT VALUES;

ALTER TABLE crm_tasks ADD COLUMN auto_period date, ADD COLUMN auto_cancelled boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX crm_task_contract_period ON crm_tasks(contract_id, task_type, auto_period)
    WHERE auto_period IS NOT NULL AND NOT deleted AND NOT auto_cancelled;
CREATE INDEX crm_task_contract_history ON crm_tasks(contract_id, task_type, created_at) WHERE NOT deleted;
CREATE INDEX crm_visit_planned ON crm_applications(contractor_id,address_id,plan_datetime_from)
    WHERE NOT deleted AND status=1 AND NOT is_complete;
CREATE INDEX crm_contract_renewal ON crm_maintenance_contracts(contractor_id,address_id,valid_to)
    WHERE NOT deleted AND status IN (1,2);
CREATE INDEX crm_calls_busy ON crm_calls(user_id,started_at) WHERE ended_at IS NULL;

-- Считаем от первоначальной даты, чтобы после 30 апреля восстановилось 31 июля.
CREATE FUNCTION crm_call_period(start_day date, today date, months_step int)
RETURNS date LANGUAGE sql IMMUTABLE STRICT AS $$
    WITH candidate AS (
        SELECT ((extract(year FROM today)::int - extract(year FROM start_day)::int)*12
              + extract(month FROM today)::int - extract(month FROM start_day)::int)
              / months_step * months_step AS n
    ), due AS (
        SELECT n - CASE WHEN (start_day + make_interval(months => n))::date > today
                        THEN months_step ELSE 0 END AS k FROM candidate
    )
    SELECT (start_day + make_interval(months => k))::date FROM due WHERE k > 0
$$;
