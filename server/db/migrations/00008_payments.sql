-- +goose Up
-- 00008_payments.sql — Zahlungen mit Ausgleich offener Rechnungen und Sperre von Buchungsperioden.

-- Fehlt die Zeile, ist die Periode offen. Periode = Monat des Buchungsdatums.
CREATE TABLE posting_period (
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    fiscal_year integer NOT NULL,
    period      integer NOT NULL CHECK (period BETWEEN 1 AND 12),
    locked      boolean NOT NULL,
    changed_at  timestamptz NOT NULL DEFAULT now(),
    changed_by  text NOT NULL,
    PRIMARY KEY (tenant_id, fiscal_year, period)
);

-- Eine Zahlung ist genau ein Buchungsbeleg. Sie gilt, solange dieser nicht storniert ist;
-- der offene Betrag einer Rechnung wird daraus abgeleitet und nirgends gespeichert.
CREATE TABLE payment (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid NOT NULL REFERENCES tenant(id),
    kind           text NOT NULL CHECK (kind IN ('IN','OUT')),
    partner_id     uuid NOT NULL,
    gl_document_id uuid NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    created_by     text NOT NULL,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, gl_document_id),
    FOREIGN KEY (tenant_id, partner_id) REFERENCES partner (tenant_id, id),
    FOREIGN KEY (tenant_id, gl_document_id) REFERENCES gl_document (tenant_id, id)
);

CREATE TABLE payment_item (
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    payment_id uuid NOT NULL,
    invoice_id uuid NOT NULL,
    amount     numeric(17,2) NOT NULL CHECK (amount > 0),
    PRIMARY KEY (tenant_id, payment_id, invoice_id),
    FOREIGN KEY (tenant_id, payment_id) REFERENCES payment (tenant_id, id),
    FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoice (tenant_id, id)
);
CREATE INDEX idx_payment_item_invoice ON payment_item (tenant_id, invoice_id);
CREATE INDEX idx_invoice_partner ON invoice (tenant_id, partner_id);

CREATE TRIGGER payment_immutable BEFORE UPDATE OR DELETE ON payment
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();
CREATE TRIGGER payment_item_immutable BEFORE UPDATE OR DELETE ON payment_item
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['posting_period','payment','payment_item'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)
            WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Zahlungsbelege bleiben als normale Sachkontenbelege stehen, ihre Zuordnung zu Rechnungen geht verloren.
DROP TABLE IF EXISTS payment_item, payment, posting_period;
DROP INDEX IF EXISTS idx_invoice_partner;
