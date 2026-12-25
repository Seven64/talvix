-- +goose Up
-- 00012_files.sql — Dateien von Transaktionen: Uploads (Import, E-Rechnung), Exporte
-- (DATEV, Betriebsprüfung) und archivierte Belegdateien. Der Inhalt liegt in der
-- Datenbank: So gelten Row-Level Security, Transaktion und Backup auch für Dateien.

CREATE TABLE stored_file (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    kind       text NOT NULL CHECK (kind IN ('UPLOAD','EXPORT','ARCHIVE')),
    codes      text[] NOT NULL CHECK (cardinality(codes) > 0), -- eine dieser Transaktionen berechtigt zum Lesen
    name       text NOT NULL CHECK (name <> ''),
    mime       text NOT NULL,
    size       bigint NOT NULL,
    sha256     text NOT NULL,
    content    bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid NOT NULL,
    UNIQUE (tenant_id, id),
    CHECK (size = octet_length(content)),
    CHECK (sha256 = encode(sha256(content), 'hex'))
);
CREATE INDEX idx_stored_file_temporary ON stored_file (tenant_id, created_at) WHERE kind <> 'ARCHIVE';

-- Archivierte Dateien bleiben unverändert, Uploads und Exporte laufen ab.
-- +goose StatementBegin
CREATE FUNCTION stored_file_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND OLD.kind <> 'ARCHIVE' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'gespeicherte Dateien sind unveraenderlich';
END $$;
-- +goose StatementEnd
CREATE TRIGGER stored_file_immutable BEFORE UPDATE OR DELETE ON stored_file
    FOR EACH ROW EXECUTE FUNCTION stored_file_immutable();

ALTER TABLE stored_file ENABLE ROW LEVEL SECURITY;
ALTER TABLE stored_file FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON stored_file
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE IF EXISTS stored_file;
DROP FUNCTION IF EXISTS stored_file_immutable();
