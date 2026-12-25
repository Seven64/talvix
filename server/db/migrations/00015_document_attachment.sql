-- +goose Up
-- 00015_document_attachment.sql — Belegablage: verbindet Buchungsbelege und Rechnungen mit
-- archivierten Dateien (00012). Der SHA-256 der Datei steht zusätzlich im Audit-Log-Eintrag
-- des Belegs und ist damit Teil der Hash-Kette.

CREATE TABLE document_attachment (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid NOT NULL REFERENCES tenant(id),
    gl_document_id uuid,
    invoice_id     uuid,
    file_id        uuid NOT NULL,
    kind           text NOT NULL CHECK (kind IN ('INVOICE_PDF','XRECHNUNG','ZUGFERD','ORIGINAL','OTHER')),
    sha256         text NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    created_by     text NOT NULL,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, file_id),
    CHECK (gl_document_id IS NOT NULL OR invoice_id IS NOT NULL),
    FOREIGN KEY (tenant_id, gl_document_id) REFERENCES gl_document (tenant_id, id),
    FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoice (tenant_id, id),
    FOREIGN KEY (tenant_id, file_id) REFERENCES stored_file (tenant_id, id)
);
CREATE INDEX idx_document_attachment_gl ON document_attachment (tenant_id, gl_document_id);
CREATE INDEX idx_document_attachment_invoice ON document_attachment (tenant_id, invoice_id);

CREATE TRIGGER document_attachment_immutable BEFORE UPDATE OR DELETE ON document_attachment
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();
ALTER TABLE document_attachment ENABLE ROW LEVEL SECURITY;
ALTER TABLE document_attachment FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON document_attachment
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
-- Die Dateien bleiben in stored_file, ihre Zuordnung steht noch im Audit-Log.
DROP TABLE IF EXISTS document_attachment;
