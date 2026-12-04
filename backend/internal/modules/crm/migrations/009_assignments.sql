-- Задачник: поручения сотрудникам. Отдельно от crm_tasks (автоматические задачи обзвона и пул),
-- чтобы ручные поручения и обзвоны можно было развивать независимо.
-- id является номером задачи; статусы: 1 — запланирована, 2 — в работе, 3 — выполнена;
-- приоритет: 1 — не срочно, 2 — умеренно срочно, 3 — срочно.
CREATE TABLE IF NOT EXISTS crm_assignments (
    id BIGSERIAL PRIMARY KEY,
    title VARCHAR(255) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    result TEXT NOT NULL DEFAULT '',
    status SMALLINT NOT NULL DEFAULT 1,
    priority SMALLINT NOT NULL DEFAULT 2,
    created_by BIGINT NOT NULL,
    assigned_user_id BIGINT NOT NULL,
    deadline TIMESTAMPTZ,
    remind_at TIMESTAMPTZ,
    reminded_at TIMESTAMPTZ,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    deleted BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT crm_assignments_status CHECK (status BETWEEN 1 AND 3),
    CONSTRAINT crm_assignments_priority CHECK (priority BETWEEN 1 AND 3)
);

CREATE INDEX IF NOT EXISTS idx_crm_assignments_assignee
    ON crm_assignments (assigned_user_id, status) WHERE deleted = FALSE;
CREATE INDEX IF NOT EXISTS idx_crm_assignments_author
    ON crm_assignments (created_by, status) WHERE deleted = FALSE;
CREATE INDEX IF NOT EXISTS idx_crm_assignments_reminders
    ON crm_assignments (remind_at)
    WHERE deleted = FALSE AND status < 3 AND reminded_at IS NULL AND remind_at IS NOT NULL;
