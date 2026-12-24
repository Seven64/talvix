-- +goose Up
-- 00003_rls_hardening.sql — RLS-Härtung (ADR-0003)
-- Behebt drei Fundstellen aus dem Code-Review:
--  1. FORCE ROW LEVEL SECURITY: Bisher umging der Tabellen-Eigentümer (App-User)
--     die RLS-Policies — die Mandantentrennung war damit nicht erzwungen.
--  2. Fail-closed Policies: current_setting(..., true) + nullif(...) ergibt bei
--     fehlendem Mandanten-Kontext NULL (keine Zeilen) statt eines Cast-Fehlers
--     oder — schlimmer — einer stillen „alles offen"-Semantik.
--  3. session-Tabelle: RLS entfernt (GAPS G-09). Der Session-Lookup ermittelt den
--     Mandanten erst aus dem Token; eine Policy könnte ihn nicht auswerten.
--     Lookup nur über SHA-256-Hash eines 256-Bit-Zufallstokens (Capability).

-- 1) FORCE RLS + fail-closed Policies für alle Mandantentabellen
-- +goose StatementBegin
DO $$
DECLARE
    t text;
    mandantentabellen text[] := ARRAY[
        'user_account','role','role_assignment','perm_object','role_perm',
        'number_range','change_document','audit_log',
        'dd_domain','dd_element','dd_table','dd_change','lock_object','sod_rule','txt'
    ];
BEGIN
    FOREACH t IN ARRAY mandantentabellen LOOP
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON %I', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)
            WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- 2) session: RLS aus (siehe Kopfkommentar)
DROP POLICY IF EXISTS tenant_isolation ON session;
ALTER TABLE session DISABLE ROW LEVEL SECURITY;

-- 3) sod_rule.tenant_id verwies versehentlich auf role(id) statt tenant(id)
ALTER TABLE sod_rule DROP CONSTRAINT IF EXISTS sod_rule_tenant_id_fkey;
ALTER TABLE sod_rule ADD CONSTRAINT sod_rule_tenant_id_fkey
    FOREIGN KEY (tenant_id) REFERENCES tenant(id);

-- 4) Mandantennamen eindeutig (resolveTenant löst per Name auf)
CREATE UNIQUE INDEX IF NOT EXISTS uq_tenant_name ON tenant (name);

-- 5) Fehlende Indexe für Session-Cleanup, Rollenprüfung und DequeueAll
CREATE INDEX IF NOT EXISTS idx_session_user ON session (tenant_id, user_id);
CREATE INDEX IF NOT EXISTS idx_session_expires ON session (expires_at);
CREATE INDEX IF NOT EXISTS idx_role_assignment_user ON role_assignment (tenant_id, user_id);
CREATE INDEX IF NOT EXISTS idx_lock_owner ON lock_object (tenant_id, owner);

-- +goose Down
DROP INDEX IF EXISTS idx_lock_owner;
DROP INDEX IF EXISTS idx_role_assignment_user;
DROP INDEX IF EXISTS idx_session_expires;
DROP INDEX IF EXISTS idx_session_user;
DROP INDEX IF EXISTS uq_tenant_name;

ALTER TABLE sod_rule DROP CONSTRAINT IF EXISTS sod_rule_tenant_id_fkey;
ALTER TABLE sod_rule ADD CONSTRAINT sod_rule_tenant_id_fkey
    FOREIGN KEY (tenant_id) REFERENCES role(id);

ALTER TABLE session ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON session
    USING (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose StatementBegin
DO $$
DECLARE
    t text;
    mandantentabellen text[] := ARRAY[
        'user_account','role','role_assignment','perm_object','role_perm',
        'number_range','change_document','audit_log',
        'dd_domain','dd_element','dd_table','dd_change','lock_object','sod_rule','txt'
    ];
BEGIN
    FOREACH t IN ARRAY mandantentabellen LOOP
        EXECUTE format('DROP POLICY IF EXISTS tenant_isolation ON %I', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = current_setting(''app.tenant_id'')::uuid)', t);
        EXECUTE format('ALTER TABLE %I NO FORCE ROW LEVEL SECURITY', t);
    END LOOP;
END $$;
-- +goose StatementEnd
