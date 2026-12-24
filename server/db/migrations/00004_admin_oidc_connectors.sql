-- +goose Up
-- 00004_admin_oidc_connectors.sql — Verwaltung (Teil 2): Systemmeldungen, API-Keys,
-- Webhooks, Connectoren (Konfig/Läufe/Staging), MFA-Pending-Secret für TOTP-Enrollment.
-- RLS wie 00003 (FORCE, fail-closed). Ausnahmen wie session (GAPS G-09):
-- api_key wird per Hash-Lookup vor Mandanten-Kontext aufgelöst (Capability).

-- MFA: ausstehendes Secret während der Enrollment (wird beim Aktivieren nach mfa_secret übernommen)
ALTER TABLE user_account ADD COLUMN IF NOT EXISTS mfa_pending_secret text;

CREATE TABLE system_message (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid REFERENCES tenant(id),  -- NULL = global (alle Mandanten)
    title      text NOT NULL,
    body       text NOT NULL DEFAULT '',
    severity   text NOT NULL DEFAULT 'info' CHECK (severity IN ('info','warning','critical','maintenance')),
    starts_at  timestamptz NOT NULL DEFAULT now(),
    ends_at    timestamptz,
    created_by text NOT NULL DEFAULT 'system',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE api_key (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid NOT NULL REFERENCES tenant(id),
    name         text NOT NULL,
    key_hash     text NOT NULL UNIQUE,
    scopes       text[] NOT NULL DEFAULT '{}',
    description  text,
    created_by   uuid,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    expires_at   timestamptz,
    revoked_at   timestamptz
);

CREATE TABLE webhook (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    name       text NOT NULL,
    url        text NOT NULL,
    secret_env text,  -- Name der Umgebungsvariable mit dem HMAC-Secret (Wert nie in DB)
    events     text[] NOT NULL DEFAULT '{}',
    enabled    boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

CREATE TABLE webhook_delivery (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    webhook_id uuid NOT NULL REFERENCES webhook(id) ON DELETE CASCADE,
    event      text NOT NULL,
    payload    jsonb NOT NULL DEFAULT '{}',
    status     integer,
    error      text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE connector_config (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       uuid NOT NULL REFERENCES tenant(id),
    connector_id    text NOT NULL,
    name            text NOT NULL,
    config          jsonb NOT NULL DEFAULT '{}',
    mapping         jsonb NOT NULL DEFAULT '{}',
    schedule_interval_minutes integer NOT NULL DEFAULT 0,
    enabled         boolean NOT NULL DEFAULT true,
    last_run_at     timestamptz,
    created_by      text NOT NULL DEFAULT 'system',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);

CREATE TABLE connector_run (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id    uuid NOT NULL REFERENCES tenant(id),
    config_id    uuid NOT NULL REFERENCES connector_config(id) ON DELETE CASCADE,
    dry_run      boolean NOT NULL DEFAULT false,
    status       text NOT NULL DEFAULT 'running' CHECK (status IN ('running','ok','error')),
    rows_seen    integer NOT NULL DEFAULT 0,
    rows_written integer NOT NULL DEFAULT 0,
    error        text,
    started_at   timestamptz NOT NULL DEFAULT now(),
    finished_at  timestamptz
);

CREATE TABLE connector_stage_row (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id uuid NOT NULL REFERENCES tenant(id),
    run_id    bigint NOT NULL REFERENCES connector_run(id) ON DELETE CASCADE,
    row_no    integer NOT NULL,
    data      jsonb NOT NULL DEFAULT '{}'
);

CREATE INDEX idx_system_message_tenant ON system_message (tenant_id, starts_at);
CREATE INDEX idx_api_key_tenant ON api_key (tenant_id);
CREATE INDEX idx_webhook_tenant ON webhook (tenant_id);
CREATE INDEX idx_webhook_delivery_tenant ON webhook_delivery (tenant_id, created_at);
CREATE INDEX idx_connector_config_tenant ON connector_config (tenant_id);
CREATE INDEX idx_connector_run_tenant ON connector_run (tenant_id, started_at);
CREATE INDEX idx_connector_stage_run ON connector_stage_row (tenant_id, run_id, row_no);

-- RLS: FORCE + fail-closed (wie 00003); system_message zusätzlich tenant_id NULL (global) sichtbar
ALTER TABLE system_message      ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhook             ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhook_delivery    ENABLE ROW LEVEL SECURITY;
ALTER TABLE connector_config    ENABLE ROW LEVEL SECURITY;
ALTER TABLE connector_run       ENABLE ROW LEVEL SECURITY;
ALTER TABLE connector_stage_row ENABLE ROW LEVEL SECURITY;
-- api_key: RLS deaktiviert (Hash-Lookup vor Mandanten-Kontext, wie session/GAPS G-09)
ALTER TABLE api_key             DISABLE ROW LEVEL SECURITY;

ALTER TABLE system_message      FORCE ROW LEVEL SECURITY;
ALTER TABLE webhook             FORCE ROW LEVEL SECURITY;
ALTER TABLE webhook_delivery    FORCE ROW LEVEL SECURITY;
ALTER TABLE connector_config    FORCE ROW LEVEL SECURITY;
ALTER TABLE connector_run       FORCE ROW LEVEL SECURITY;
ALTER TABLE connector_stage_row FORCE ROW LEVEL SECURITY;

-- +goose StatementBegin
DO $$
DECLARE
    t text;
    tabellen text[] := ARRAY['webhook','webhook_delivery','connector_config','connector_run','connector_stage_row'];
BEGIN
    FOREACH t IN ARRAY tabellen LOOP
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)
            WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)', t);
    END LOOP;
END $$;
-- +goose StatementEnd

CREATE POLICY tenant_isolation ON system_message
    USING (tenant_id IS NULL OR tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id IS NULL OR tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- api_key hat bewusst keine Policy (RLS deaktiviert, s. o.): Der Abgleich
-- erfolgt über den SHA-256-Hash eines 256-Bit-Zufallsschlüssels; alle
-- Verwaltungszugriffe prüfen Mandant + Berechtigung explizit im Code.

-- +goose Down
DROP TABLE IF EXISTS connector_stage_row;
DROP TABLE IF EXISTS connector_run;
DROP TABLE IF EXISTS connector_config;
DROP TABLE IF EXISTS webhook_delivery;
DROP TABLE IF EXISTS webhook;
DROP TABLE IF EXISTS api_key;
DROP TABLE IF EXISTS system_message;
ALTER TABLE user_account DROP COLUMN IF EXISTS mfa_pending_secret;
