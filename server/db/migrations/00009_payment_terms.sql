-- +goose Up
-- 00009_payment_terms.sql — Zahlungsbedingungen, Fälligkeit, Skonto und Anzahlungen.

ALTER TABLE partner
    ADD COLUMN net_days      integer NOT NULL DEFAULT 0 CHECK (net_days BETWEEN 0 AND 365),
    ADD COLUMN discount_days integer NOT NULL DEFAULT 0 CHECK (discount_days BETWEEN 0 AND 365),
    ADD COLUMN discount_rate numeric(5,2) NOT NULL DEFAULT 0 CHECK (discount_rate >= 0 AND discount_rate < 100),
    ADD COLUMN version       integer NOT NULL DEFAULT 1,
    ADD COLUMN changed_at    timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN changed_by    text NOT NULL DEFAULT '',
    ADD CONSTRAINT partner_terms_check CHECK (discount_days <= net_days);

-- Bedingungen zum Zeitpunkt der Buchung. Rechnungen von vor dieser Migration sind
-- unveränderlich und haben kein Fälligkeitsdatum: Sie gelten als sofort fällig.
ALTER TABLE invoice
    ADD COLUMN due_date      date,
    ADD COLUMN discount_date date,
    ADD COLUMN discount_rate numeric(5,2) NOT NULL DEFAULT 0 CHECK (discount_rate >= 0 AND discount_rate < 100),
    ADD CONSTRAINT invoice_terms_check CHECK (discount_rate = 0 OR discount_date IS NOT NULL);

ALTER TABLE account_determination DROP CONSTRAINT account_determination_purpose_check;
ALTER TABLE account_determination ADD CONSTRAINT account_determination_purpose_check CHECK (purpose IN
    ('STOCK','GR_IR','PAYABLE','RECEIVABLE','REVENUE','COGS','EXPENSE','PRICE_DIFF',
     'DISCOUNT_GRANTED','DISCOUNT_RECEIVED','CUSTOMER_ADVANCE','SUPPLIER_ADVANCE'));

-- amount bleibt der gesamte Ausgleich der Rechnung, discount ist der Skontoanteil daran.
ALTER TABLE payment_item
    ADD COLUMN discount numeric(17,2) NOT NULL DEFAULT 0,
    ADD CONSTRAINT payment_item_discount_check CHECK (discount >= 0 AND discount < amount);

-- advance: Teil der Zahlung ohne Rechnung, gebucht auf advance_account_id.
ALTER TABLE payment
    ADD COLUMN advance            numeric(17,2) NOT NULL DEFAULT 0 CHECK (advance >= 0),
    ADD COLUMN advance_account_id uuid,
    ADD CONSTRAINT payment_advance_booked_check CHECK ((advance > 0) = (advance_account_id IS NOT NULL)),
    ADD CONSTRAINT payment_advance_account_fkey FOREIGN KEY (tenant_id, advance_account_id) REFERENCES gl_account (tenant_id, id);

-- Verrechnung: Der Beleg payment_id verwendet amount aus der Anzahlung advance_id.
CREATE TABLE payment_advance (
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    payment_id uuid NOT NULL,
    advance_id uuid NOT NULL CHECK (advance_id <> payment_id),
    amount     numeric(17,2) NOT NULL CHECK (amount > 0),
    PRIMARY KEY (tenant_id, payment_id, advance_id),
    FOREIGN KEY (tenant_id, payment_id) REFERENCES payment (tenant_id, id),
    FOREIGN KEY (tenant_id, advance_id) REFERENCES payment (tenant_id, id)
);
CREATE INDEX idx_payment_advance_advance ON payment_advance (tenant_id, advance_id);
CREATE INDEX idx_payment_partner ON payment (tenant_id, partner_id);

CREATE TRIGGER payment_advance_immutable BEFORE UPDATE OR DELETE ON payment_advance
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();
ALTER TABLE payment_advance ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_advance FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON payment_advance
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
-- Buchungsbelege bleiben stehen. Verloren gehen Zahlungsbedingungen, Fälligkeiten, der
-- Skontoanteil und die Zuordnung von Anzahlungen samt ihrer Kontenfindung.
DROP TABLE IF EXISTS payment_advance;
DROP INDEX IF EXISTS idx_payment_partner;
ALTER TABLE payment DROP CONSTRAINT payment_advance_account_fkey, DROP CONSTRAINT payment_advance_booked_check,
    DROP COLUMN advance_account_id, DROP COLUMN advance;
ALTER TABLE payment_item DROP CONSTRAINT payment_item_discount_check, DROP COLUMN discount;
-- FORCE RLS gilt auch für den Eigentümer; ohne Mandant wäre die Tabelle hier leer.
ALTER TABLE account_determination NO FORCE ROW LEVEL SECURITY;
DELETE FROM account_determination WHERE purpose IN ('DISCOUNT_GRANTED','DISCOUNT_RECEIVED','CUSTOMER_ADVANCE','SUPPLIER_ADVANCE');
ALTER TABLE account_determination FORCE ROW LEVEL SECURITY;
ALTER TABLE account_determination DROP CONSTRAINT account_determination_purpose_check;
ALTER TABLE account_determination ADD CONSTRAINT account_determination_purpose_check CHECK (purpose IN
    ('STOCK','GR_IR','PAYABLE','RECEIVABLE','REVENUE','COGS','EXPENSE','PRICE_DIFF'));
ALTER TABLE invoice DROP CONSTRAINT invoice_terms_check, DROP COLUMN discount_rate, DROP COLUMN discount_date, DROP COLUMN due_date;
ALTER TABLE partner DROP CONSTRAINT partner_terms_check, DROP COLUMN changed_by, DROP COLUMN changed_at, DROP COLUMN version,
    DROP COLUMN discount_rate, DROP COLUMN discount_days, DROP COLUMN net_days;
