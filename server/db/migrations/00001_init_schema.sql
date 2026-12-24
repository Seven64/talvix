-- +goose Up
-- 00001_init_schema.sql — Kern-Schema Phase 1/2
-- Format: goose SQL migration (ADR-0005).
-- Metadatenmodell: docs/DATA_DICTIONARY.md §3.
-- Mandantentrennung: tenant_id in jeder Tabelle + Row-Level Security (ADR-0003).

CREATE TABLE tenant (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name          text NOT NULL,
    status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active','locked','deleted')),
    schema_version integer NOT NULL DEFAULT 1,
    created_at    timestamptz NOT NULL DEFAULT now(),
    created_by    text NOT NULL DEFAULT 'system',
    changed_at    timestamptz NOT NULL DEFAULT now(),
    changed_by    text NOT NULL DEFAULT 'system'
);

CREATE TABLE IF NOT EXISTS user_account (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenant(id),
    username      text NOT NULL,
    password_hash text NOT NULL,
    status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active','locked','deleted')),
    mfa_secret    text,
    last_login_at timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    created_by    text NOT NULL DEFAULT 'system',
    changed_at    timestamptz NOT NULL DEFAULT now(),
    changed_by    text NOT NULL DEFAULT 'system',
    UNIQUE (tenant_id, username)
);

CREATE TABLE IF NOT EXISTS role (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    name        text NOT NULL,
    description text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    created_by  text NOT NULL DEFAULT 'system',
    changed_at  timestamptz NOT NULL DEFAULT now(),
    changed_by  text NOT NULL DEFAULT 'system',
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS role_assignment (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    user_id    uuid NOT NULL REFERENCES user_account(id),
    role_id    uuid NOT NULL REFERENCES role(id),
    valid_from timestamptz NOT NULL DEFAULT now(),
    valid_to   timestamptz,
    UNIQUE (tenant_id, user_id, role_id)
);

CREATE TABLE IF NOT EXISTS perm_object (
    id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenant(id),
    obj_type  text NOT NULL,
    obj_name  text NOT NULL,
    UNIQUE (tenant_id, obj_type, obj_name)
);

CREATE TABLE IF NOT EXISTS perm_activity (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    object_id  uuid NOT NULL REFERENCES perm_object(id),
    activity   text NOT NULL,           -- z. B. 'display','create','change','delete','lock'
    UNIQUE (object_id, activity)
);

CREATE TABLE IF NOT EXISTS role_perm (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    role_id     uuid NOT NULL REFERENCES role(id),
    object_id   uuid NOT NULL REFERENCES perm_object(id),
    activity_id uuid NOT NULL REFERENCES perm_activity(id),
    UNIQUE (tenant_id, role_id, object_id, activity_id)
);

CREATE TABLE IF NOT EXISTS session (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenant(id),
    user_id       uuid NOT NULL REFERENCES user_account(id),
    token_hash    text NOT NULL UNIQUE,
    expires_at    timestamptz NOT NULL,
    last_activity timestamptz NOT NULL DEFAULT now(),
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS audit_log (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    actor      text NOT NULL,
    action     text NOT NULL,
    obj_type   text NOT NULL,
    obj_id     text NOT NULL,
    old_value  jsonb,
    new_value  jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    prev_hash  text,
    hash       text NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_tenant_time ON audit_log (tenant_id, created_at);
CREATE INDEX IF NOT EXISTS idx_audit_obj ON audit_log (tenant_id, obj_type, obj_id);

CREATE TABLE number_range (
    id        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenant(id),
    obj_name  text NOT NULL,
    current_nr bigint NOT NULL DEFAULT 0,
    UNIQUE (tenant_id, obj_name)
);

CREATE TABLE change_document (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    obj_type   text NOT NULL,
    obj_id     text NOT NULL,
    action     text NOT NULL,
    actor      text NOT NULL,
    old_value  jsonb,
    new_value  jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Row-Level Security: Mandantentrennung auf DB-Ebene (ADR-0003)
ALTER TABLE user_account   ENABLE ROW LEVEL SECURITY;
ALTER TABLE role           ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_assignment ENABLE ROW LEVEL SECURITY;
ALTER TABLE perm_object    ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_perm      ENABLE ROW LEVEL SECURITY;
ALTER TABLE session        ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_log      ENABLE ROW LEVEL SECURITY;
ALTER TABLE number_range   ENABLE ROW LEVEL SECURITY;
ALTER TABLE change_document ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON user_account USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON role USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON role_assignment USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON perm_object USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON role_perm USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON session USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON audit_log USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON number_range USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON change_document USING (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY IF EXISTS tenant_isolation ON user_account;
DROP POLICY IF EXISTS tenant_isolation ON role;
DROP POLICY IF EXISTS tenant_isolation ON role_assignment;
DROP POLICY IF EXISTS tenant_isolation ON perm_object;
DROP POLICY IF EXISTS tenant_isolation ON role_perm;
DROP POLICY IF EXISTS tenant_isolation ON session;
DROP POLICY IF EXISTS tenant_isolation ON audit_log;
DROP POLICY IF EXISTS tenant_isolation ON number_range;
DROP POLICY IF EXISTS tenant_isolation ON change_document;

DROP TABLE IF EXISTS change_document;
DROP TABLE IF EXISTS number_range;
DROP TABLE IF EXISTS audit_log;
DROP TABLE IF EXISTS session;
DROP TABLE IF EXISTS role_perm;
DROP TABLE IF EXISTS perm_activity;
DROP TABLE IF EXISTS perm_object;
DROP TABLE IF EXISTS role_assignment;
DROP TABLE IF EXISTS role;
DROP TABLE IF EXISTS user_account;
DROP TABLE IF EXISTS tenant;
