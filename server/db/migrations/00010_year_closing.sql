-- +goose Up
-- 00010_year_closing.sql — Jahresabschluss: Erfolgskonten werden zum 31.12. auf den Ergebnisvortrag gebucht.

-- Ein Jahr ist abgeschlossen, solange es eine Zeile ohne reopened_at gibt.
CREATE TABLE fiscal_closing (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    fiscal_year integer NOT NULL,
    closed_at   timestamptz NOT NULL DEFAULT now(),
    closed_by   text NOT NULL,
    reopened_at timestamptz,
    reopened_by text,
    UNIQUE (tenant_id, id),
    CHECK ((reopened_at IS NULL) = (reopened_by IS NULL))
);
CREATE UNIQUE INDEX uq_fiscal_closing_active ON fiscal_closing (tenant_id, fiscal_year) WHERE reopened_at IS NULL;

-- Abschlussbelege, je Währung mit Ergebniskonten einer. Ihre Gegenbelege ergeben sich aus reversal_of.
CREATE TABLE fiscal_closing_document (
    tenant_id      uuid NOT NULL REFERENCES tenant(id),
    closing_id     uuid NOT NULL,
    gl_document_id uuid NOT NULL,
    PRIMARY KEY (tenant_id, gl_document_id),
    FOREIGN KEY (tenant_id, closing_id) REFERENCES fiscal_closing (tenant_id, id),
    FOREIGN KEY (tenant_id, gl_document_id) REFERENCES gl_document (tenant_id, id)
);
CREATE INDEX idx_fiscal_closing_document_closing ON fiscal_closing_document (tenant_id, closing_id);

-- An einem Abschluss darf sich nur die Rücknahme einmal ändern.
-- +goose StatementBegin
CREATE FUNCTION fiscal_closing_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.reopened_at IS NULL AND NEW.reopened_at IS NOT NULL
        AND to_jsonb(NEW) - 'reopened_at' - 'reopened_by' = to_jsonb(OLD) - 'reopened_at' - 'reopened_by' THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'gebuchte Belege sind unveraenderlich';
END $$;
-- +goose StatementEnd
CREATE TRIGGER fiscal_closing_immutable BEFORE UPDATE OR DELETE ON fiscal_closing
    FOR EACH ROW EXECUTE FUNCTION fiscal_closing_immutable();
CREATE TRIGGER fiscal_closing_document_immutable BEFORE UPDATE OR DELETE ON fiscal_closing_document
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();

-- Kontenfindung um RETAINED erweitern, ohne Vorgänge anderer Migrationen zu verlieren:
-- Die vorhandene Bedingung bleibt vollständig Teil der neuen.
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    SELECT conname, pg_get_constraintdef(oid) AS def INTO STRICT c FROM pg_constraint
        WHERE conrelid = 'account_determination'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%purpose%';
    IF c.def NOT LIKE '%RETAINED%' THEN
        EXECUTE format('ALTER TABLE account_determination DROP CONSTRAINT %I', c.conname);
        EXECUTE format('ALTER TABLE account_determination ADD CONSTRAINT %I CHECK (%s OR purpose = ''RETAINED'')',
            c.conname, substring(c.def FROM 7));
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['fiscal_closing','fiscal_closing_document'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)
            WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Abschlussbelege bleiben als normale Sachkontenbelege stehen, das Kennzeichen „abgeschlossen" geht verloren.
DROP TABLE IF EXISTS fiscal_closing_document, fiscal_closing;
DROP FUNCTION IF EXISTS fiscal_closing_immutable();
ALTER TABLE account_determination NO FORCE ROW LEVEL SECURITY; -- sonst sieht der Eigentümer ohne Mandant keine Zeile
DELETE FROM account_determination WHERE purpose = 'RETAINED';
ALTER TABLE account_determination FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    SELECT conname, pg_get_constraintdef(oid) AS def INTO STRICT c FROM pg_constraint
        WHERE conrelid = 'account_determination'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%purpose%';
    EXECUTE format('ALTER TABLE account_determination DROP CONSTRAINT %I', c.conname);
    EXECUTE format('ALTER TABLE account_determination ADD CONSTRAINT %I %s', c.conname,
        replace(c.def, ' OR (purpose = ''RETAINED''::text)', ''));
END $$;
-- +goose StatementEnd
