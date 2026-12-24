-- +goose Up
-- 00002_dictionary_locks_sod.sql — Dictionary-Kerntabelle, Sperrobjekte, SoD (Phase 2)
-- Metadatenmodell: docs/DATA_DICTIONARY.md §3.3–3.4

CREATE TABLE dd_domain (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid REFERENCES tenant(id),
    name        text NOT NULL,
    datatype    text NOT NULL,
    length      integer,
    decimals    integer,
    created_at  timestamptz NOT NULL DEFAULT now(),
    created_by  text NOT NULL DEFAULT 'system',
    changed_at  timestamptz NOT NULL DEFAULT now(),
    changed_by  text NOT NULL DEFAULT 'system',
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS dd_element (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid REFERENCES tenant(id),
    name        text NOT NULL,
    domain_id   uuid REFERENCES dd_domain(id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    created_by  text NOT NULL DEFAULT 'system',
    changed_at  timestamptz NOT NULL DEFAULT now(),
    changed_by  text NOT NULL DEFAULT 'system',
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS dd_table (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid REFERENCES tenant(id),
    name        text NOT NULL,
    is_system   boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    created_by  text NOT NULL DEFAULT 'system',
    changed_at  timestamptz NOT NULL DEFAULT now(),
    changed_by  text NOT NULL DEFAULT 'system',
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS dd_field (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    table_id    uuid NOT NULL REFERENCES dd_table(id),
    element_id  uuid REFERENCES dd_element(id),
    name        text NOT NULL,
    position    integer NOT NULL,
    is_key      boolean NOT NULL DEFAULT false,
    is_required boolean NOT NULL DEFAULT false,
    UNIQUE (table_id, name),
    UNIQUE (table_id, position)
);

CREATE TABLE IF NOT EXISTS dd_change (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id  uuid REFERENCES tenant(id),
    obj_type   text NOT NULL,
    obj_id     uuid,
    action     text NOT NULL,
    actor      text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE lock_object (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    obj_type   text NOT NULL,
    obj_key    text NOT NULL,
    owner      text NOT NULL,
    locked_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, obj_type, obj_key)
);

CREATE TABLE sod_rule (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES role(id),
    name        text NOT NULL,
    role_a_id   uuid NOT NULL REFERENCES role(id),
    role_b_id   uuid NOT NULL REFERENCES role(id),
    UNIQUE (tenant_id, name)
);

CREATE TABLE txt (
    tenant_id  uuid REFERENCES tenant(id),
    lang       text NOT NULL,
    obj_type   text NOT NULL,
    obj_key    text NOT NULL,
    text       text NOT NULL,
    PRIMARY KEY (tenant_id, lang, obj_type, obj_key)
);

-- RLS für neue Tabellen (Mandantentrennung, ADR-0003)
ALTER TABLE dd_domain      ENABLE ROW LEVEL SECURITY;
ALTER TABLE dd_element     ENABLE ROW LEVEL SECURITY;
ALTER TABLE dd_table       ENABLE ROW LEVEL SECURITY;
ALTER TABLE dd_change      ENABLE ROW LEVEL SECURITY;
ALTER TABLE lock_object    ENABLE ROW LEVEL SECURITY;
ALTER TABLE sod_rule       ENABLE ROW LEVEL SECURITY;
ALTER TABLE txt            ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON dd_domain USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON dd_element USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON dd_table USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON dd_change USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON lock_object USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON sod_rule USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON txt USING (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP POLICY IF EXISTS tenant_isolation ON dd_domain;
DROP POLICY IF EXISTS tenant_isolation ON dd_element;
DROP POLICY IF EXISTS tenant_isolation ON dd_table;
DROP POLICY IF EXISTS tenant_isolation ON dd_change;
DROP POLICY IF EXISTS tenant_isolation ON lock_object;
DROP POLICY IF EXISTS tenant_isolation ON sod_rule;
DROP POLICY IF EXISTS tenant_isolation ON txt;

DROP TABLE IF EXISTS txt;
DROP TABLE IF EXISTS sod_rule;
DROP TABLE IF EXISTS lock_object;
DROP TABLE IF EXISTS dd_change;
DROP TABLE IF EXISTS dd_field;
DROP TABLE IF EXISTS dd_table;
DROP TABLE IF EXISTS dd_element;
DROP TABLE IF EXISTS dd_domain;
