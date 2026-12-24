-- +goose Up
-- 00005_audit_hash_version.sql — Nachrechenbare Audit-Kette.
-- Bis hier wurde der Hash über Nanosekunden und den JSON-Text vor der
-- jsonb-Normalisierung gebildet; beides ist nicht gespeichert. Bestandszeilen
-- behalten Version 1 (nur Verkettung prüfbar), neue Zeilen erhalten Version 2.
ALTER TABLE audit_log ADD COLUMN hash_version smallint NOT NULL DEFAULT 1;

-- Kettenende je Mandant (ORDER BY id DESC LIMIT 1 läuft unter Advisory-Lock)
CREATE INDEX idx_audit_tenant_id ON audit_log (tenant_id, id);

-- +goose Down
DROP INDEX IF EXISTS idx_audit_tenant_id;
ALTER TABLE audit_log DROP COLUMN IF EXISTS hash_version;
