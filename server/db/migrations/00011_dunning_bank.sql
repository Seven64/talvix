-- +goose Up
-- 00011_dunning_bank.sql — Mahnungen und Kontoumsätze aus Bankdateien.

-- Eine Mahnung ist unveränderlich. letter ist der Brief im Wortlaut.
CREATE TABLE dunning (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    number     text NOT NULL,
    partner_id uuid NOT NULL,
    currency   text NOT NULL,
    level      integer NOT NULL CHECK (level BETWEEN 1 AND 3),
    run_date   date NOT NULL,
    pay_by     date NOT NULL CHECK (pay_by >= run_date),
    total      numeric(17,2) NOT NULL CHECK (total > 0),
    letter     text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, number),
    FOREIGN KEY (tenant_id, partner_id) REFERENCES partner (tenant_id, id)
);

CREATE TABLE dunning_item (
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    dunning_id uuid NOT NULL,
    invoice_id uuid NOT NULL,
    level      integer NOT NULL CHECK (level BETWEEN 1 AND 3),
    due_date   date NOT NULL,
    amount     numeric(17,2) NOT NULL CHECK (amount > 0),
    PRIMARY KEY (tenant_id, dunning_id, invoice_id),
    FOREIGN KEY (tenant_id, dunning_id) REFERENCES dunning (tenant_id, id),
    FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoice (tenant_id, id)
);
CREATE INDEX idx_dunning_item_invoice ON dunning_item (tenant_id, invoice_id);

CREATE TRIGGER dunning_immutable BEFORE UPDATE OR DELETE ON dunning
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();
CREATE TRIGGER dunning_item_immutable BEFORE UPDATE OR DELETE ON dunning_item
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();

-- Zuordnung einer IBAN zum Sachkonto.
CREATE TABLE bank_account (
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    iban       text NOT NULL,
    account_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    PRIMARY KEY (tenant_id, iban),
    FOREIGN KEY (tenant_id, account_id) REFERENCES gl_account (tenant_id, id)
);

-- Ein Kontoumsatz: Eingang positiv, Ausgang negativ. dedup_key verhindert, dass derselbe
-- Umsatz aus einer zweiten Datei noch einmal entsteht. Offen ist ein Umsatz ohne wirksame
-- Zahlung, der nicht als erledigt gekennzeichnet ist.
CREATE TABLE bank_line (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid NOT NULL REFERENCES tenant(id),
    seq          bigint GENERATED ALWAYS AS IDENTITY,
    iban         text NOT NULL,
    dedup_key    text NOT NULL,
    booking_date date NOT NULL,
    value_date   date,
    amount       numeric(17,2) NOT NULL CHECK (amount <> 0),
    currency     text NOT NULL,
    party_name   text NOT NULL,
    party_iban   text NOT NULL,
    purpose      text NOT NULL,
    reference    text NOT NULL,
    payment_id   uuid,
    closed       boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    created_by   text NOT NULL,
    UNIQUE (tenant_id, iban, dedup_key),
    UNIQUE (tenant_id, payment_id),
    FOREIGN KEY (tenant_id, iban) REFERENCES bank_account (tenant_id, iban),
    FOREIGN KEY (tenant_id, payment_id) REFERENCES payment (tenant_id, id)
);
CREATE INDEX idx_bank_line_seq ON bank_line (tenant_id, seq);

-- An einem Umsatz ändern sich nur Zuordnung und Erledigt-Kennzeichen.
-- +goose StatementBegin
CREATE FUNCTION bank_line_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND to_jsonb(NEW) - 'payment_id' - 'closed' = to_jsonb(OLD) - 'payment_id' - 'closed' THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'Kontoumsaetze sind unveraenderlich';
END $$;
-- +goose StatementEnd
CREATE TRIGGER bank_line_immutable BEFORE UPDATE OR DELETE ON bank_line
    FOR EACH ROW EXECUTE FUNCTION bank_line_immutable();

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['dunning','dunning_item','bank_account','bank_line'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)
            WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Zahlungen und Buchungsbelege bleiben stehen, Mahnungen und Kontoumsätze gehen verloren.
DROP TABLE IF EXISTS bank_line;
DROP FUNCTION IF EXISTS bank_line_immutable();
DROP TABLE IF EXISTS bank_account;
DROP TABLE IF EXISTS dunning_item;
DROP TABLE IF EXISTS dunning;
