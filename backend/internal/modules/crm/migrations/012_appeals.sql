-- Обращения клиентов в CRM: карточка, связи звонков/контактов/заявок/задач, аудит и права.

CREATE TABLE IF NOT EXISTS crm_appeals (
    id                  BIGSERIAL PRIMARY KEY,
    started_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at           TIMESTAMPTZ,
    contractor_id       BIGINT REFERENCES crm_contractors(id) ON DELETE SET NULL,
    phone               TEXT NOT NULL DEFAULT '',
    subdivision_id      BIGINT REFERENCES crm_subdivisions(id) ON DELETE SET NULL,
    address_id          BIGINT REFERENCES crm_contractor_addresses(id) ON DELETE SET NULL,
    equipment_id        BIGINT REFERENCES crm_equipments(id) ON DELETE SET NULL,
    subject             TEXT NOT NULL DEFAULT '',
    description         TEXT NOT NULL DEFAULT '',
    direction           TEXT NOT NULL DEFAULT '',
    initiative          TEXT NOT NULL DEFAULT 'client',
    initial_channel     TEXT NOT NULL DEFAULT 'phone',
    traffic_source_id   BIGINT REFERENCES crm_traffic_sources(id) ON DELETE SET NULL,
    status              TEXT NOT NULL DEFAULT 'new',
    responsible_user_id BIGINT,
    next_action         TEXT NOT NULL DEFAULT '',
    next_action_due_at  TIMESTAMPTZ,
    outcome             TEXT NOT NULL DEFAULT '',
    loss_reason         TEXT NOT NULL DEFAULT '',
    loss_comment        TEXT NOT NULL DEFAULT '',
    version             INT NOT NULL DEFAULT 1,
    created_by          BIGINT NOT NULL DEFAULT 0,
    deleted             BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE INDEX IF NOT EXISTS idx_crm_appeals_started_at ON crm_appeals (started_at DESC) WHERE NOT deleted;
CREATE INDEX IF NOT EXISTS idx_crm_appeals_status ON crm_appeals (status) WHERE NOT deleted;
CREATE INDEX IF NOT EXISTS idx_crm_appeals_contractor ON crm_appeals (contractor_id) WHERE contractor_id IS NOT NULL AND NOT deleted;
CREATE INDEX IF NOT EXISTS idx_crm_appeals_subdivision ON crm_appeals (subdivision_id) WHERE subdivision_id IS NOT NULL AND NOT deleted;
CREATE INDEX IF NOT EXISTS idx_crm_appeals_responsible ON crm_appeals (responsible_user_id) WHERE responsible_user_id IS NOT NULL AND NOT deleted;
CREATE INDEX IF NOT EXISTS idx_crm_appeals_phone ON crm_appeals (phone) WHERE phone <> '' AND NOT deleted;

CREATE TABLE IF NOT EXISTS crm_appeal_calls (
    appeal_id BIGINT NOT NULL REFERENCES crm_appeals(id) ON DELETE CASCADE,
    call_id   BIGINT NOT NULL REFERENCES crm_calls(id) ON DELETE CASCADE,
    linked_by BIGINT NOT NULL DEFAULT 0,
    linked_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (appeal_id, call_id)
);

CREATE INDEX IF NOT EXISTS idx_crm_appeal_calls_call_id ON crm_appeal_calls (call_id);

CREATE TABLE IF NOT EXISTS crm_contacts (
    id            BIGSERIAL PRIMARY KEY,
    source        TEXT NOT NULL DEFAULT 'other',
    external_id   TEXT NOT NULL DEFAULT '',
    phone         TEXT NOT NULL DEFAULT '',
    contractor_id BIGINT REFERENCES crm_contractors(id) ON DELETE SET NULL,
    contacted_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    summary       TEXT NOT NULL DEFAULT '',
    payload       JSONB NOT NULL DEFAULT '{}'::jsonb,
    triage_status TEXT NOT NULL DEFAULT 'pending',
    triage_reason TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_crm_contacts_source_ext
    ON crm_contacts (source, external_id) WHERE external_id <> '';
CREATE INDEX IF NOT EXISTS idx_crm_contacts_triage ON crm_contacts (triage_status, contacted_at DESC);

CREATE TABLE IF NOT EXISTS crm_appeal_contacts (
    appeal_id  BIGINT NOT NULL REFERENCES crm_appeals(id) ON DELETE CASCADE,
    contact_id BIGINT NOT NULL REFERENCES crm_contacts(id) ON DELETE CASCADE,
    linked_by  BIGINT NOT NULL DEFAULT 0,
    linked_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (appeal_id, contact_id)
);

CREATE INDEX IF NOT EXISTS idx_crm_appeal_contacts_contact_id ON crm_appeal_contacts (contact_id);

CREATE TABLE IF NOT EXISTS crm_appeal_events (
    id            BIGSERIAL PRIMARY KEY,
    appeal_id     BIGINT NOT NULL REFERENCES crm_appeals(id) ON DELETE CASCADE,
    actor_user_id BIGINT,
    actor_source  TEXT NOT NULL DEFAULT 'user',
    action        TEXT NOT NULL,
    old_values    JSONB NOT NULL DEFAULT '{}'::jsonb,
    new_values    JSONB NOT NULL DEFAULT '{}'::jsonb,
    reason        TEXT NOT NULL DEFAULT '',
    operation_id  TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_crm_appeal_events_appeal ON crm_appeal_events (appeal_id, created_at DESC);

ALTER TABLE crm_applications
    ADD COLUMN IF NOT EXISTS appeal_id BIGINT REFERENCES crm_appeals(id) ON DELETE RESTRICT;
CREATE INDEX IF NOT EXISTS idx_crm_applications_appeal ON crm_applications (appeal_id) WHERE appeal_id IS NOT NULL AND NOT deleted;

ALTER TABLE crm_tasks
    ADD COLUMN IF NOT EXISTS appeal_id BIGINT REFERENCES crm_appeals(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_crm_tasks_appeal ON crm_tasks (appeal_id) WHERE appeal_id IS NOT NULL AND NOT deleted;

ALTER TABLE crm_calls
    ADD COLUMN IF NOT EXISTS entry_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS triage_status TEXT NOT NULL DEFAULT 'pending',
    ADD COLUMN IF NOT EXISTS triage_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS callback_of_call_id BIGINT REFERENCES crm_calls(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_crm_calls_entry_id ON crm_calls (entry_id) WHERE entry_id <> '';
CREATE INDEX IF NOT EXISTS idx_crm_calls_triage ON crm_calls (triage_status, started_at DESC);

-- Права на обращения клиентов
DO $$
BEGIN
    IF to_regclass('users_permissions') IS NULL OR to_regclass('users_role_permissions') IS NULL THEN
        RETURN;
    END IF;

    INSERT INTO users_permissions (key, grp, resource, action, description) VALUES
        ('crm.appeal.view', 'CRM', 'appeal', 'view', 'Просмотр обращений клиентов'),
        ('crm.appeal.create', 'CRM', 'appeal', 'create', 'Создание обращений клиентов'),
        ('crm.appeal.update', 'CRM', 'appeal', 'update', 'Редактирование обращений и привязка контактов'),
        ('crm.appeal.close', 'CRM', 'appeal', 'close', 'Закрытие обращений клиентов'),
        ('crm.appeal.reopen', 'CRM', 'appeal', 'reopen', 'Переоткрытие обращений (гарантия / доделка)'),
        ('crm.appeal.relink', 'CRM', 'appeal', 'relink', 'Перенос заявок и звонков между обращениями'),
        ('crm.appeal.report', 'CRM', 'appeal', 'report', 'Отчёт и воронка по обращениям клиентов')
    ON CONFLICT (key) DO NOTHING;

    INSERT INTO users_role_permissions (role_name, permission_key)
    SELECT rp.role_name, m.appeal_key
    FROM users_role_permissions rp
    JOIN (VALUES
        ('crm.application.view', 'crm.appeal.view'),
        ('crm.application.create', 'crm.appeal.create'),
        ('crm.application.update', 'crm.appeal.update'),
        ('crm.application.close', 'crm.appeal.close'),
        ('crm.application.close', 'crm.appeal.reopen'),
        ('crm.report.view', 'crm.appeal.report')
    ) AS m(app_key, appeal_key) ON m.app_key = rp.permission_key
    ON CONFLICT DO NOTHING;
END $$;
