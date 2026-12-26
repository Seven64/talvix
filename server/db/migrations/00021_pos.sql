-- +goose Up
-- 00021_pos.sql — Kassenumsätze aus einem fremden Kassensystem (ZKASSE, /api/v1/pos).
-- Ein Umsatz wird immer erst gespeichert und dann gebucht: Verkauft ist verkauft, auch
-- wenn ein Material fehlt oder der Bestand nicht reicht.

CREATE TABLE pos_sale (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       uuid NOT NULL REFERENCES tenant(id),
    seq             bigint NOT NULL DEFAULT nextval('logistics_seq'),
    register        text NOT NULL CHECK (register <> ''),  -- Kennung der Kasse
    receipt         text NOT NULL CHECK (receipt <> ''),   -- Bon- oder Abschlussnummer der Kasse
    sold_on         date NOT NULL,
    gross           numeric(17,2) NOT NULL,
    source          text NOT NULL CHECK (source IN ('API','FILE')),
    digest          text NOT NULL, -- SHA-256 des Inhalts: erkennt dieselbe Nummer mit anderem Inhalt
    status          text NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','POSTED','REVERSED','DISCARDED')),
    message         text NOT NULL DEFAULT '', -- Hinderungsgrund oder Grund des Verwerfens
    gl_document_id  uuid,
    issue_id        uuid, -- Warenausgang
    return_id       uuid, -- Rücknahme
    created_at      timestamptz NOT NULL DEFAULT now(),
    created_by      text NOT NULL,
    changed_at      timestamptz NOT NULL DEFAULT now(),
    changed_by      text NOT NULL,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, register, receipt),
    UNIQUE (tenant_id, gl_document_id),
    CHECK (status IN ('POSTED','REVERSED') OR num_nonnulls(gl_document_id, issue_id, return_id) = 0),
    CHECK (status <> 'DISCARDED' OR message <> ''),
    FOREIGN KEY (tenant_id, gl_document_id) REFERENCES gl_document (tenant_id, id),
    FOREIGN KEY (tenant_id, issue_id) REFERENCES goods_movement (tenant_id, id),
    FOREIGN KEY (tenant_id, return_id) REFERENCES goods_movement (tenant_id, id)
);
CREATE INDEX idx_pos_sale_status ON pos_sale (tenant_id, status, seq);

CREATE TABLE pos_sale_item (
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    sale_id     uuid NOT NULL,
    pos         integer NOT NULL,
    code        text NOT NULL DEFAULT '', -- Barcode oder Materialnummer; leer: ohne Artikel
    description text NOT NULL DEFAULT '',
    quantity    numeric(13,3) NOT NULL CHECK (quantity <> 0), -- Rückgabe negativ
    gross       numeric(17,2) NOT NULL,
    tax_rate    numeric(5,2) NOT NULL CHECK (tax_rate BETWEEN 0 AND 100),
    PRIMARY KEY (tenant_id, sale_id, pos),
    FOREIGN KEY (tenant_id, sale_id) REFERENCES pos_sale (tenant_id, id)
);

CREATE TABLE pos_sale_payment (
    tenant_id uuid NOT NULL REFERENCES tenant(id),
    sale_id   uuid NOT NULL,
    method    text NOT NULL CHECK (method IN ('CASH','CARD')),
    amount    numeric(17,2) NOT NULL,
    PRIMARY KEY (tenant_id, sale_id, method),
    FOREIGN KEY (tenant_id, sale_id) REFERENCES pos_sale (tenant_id, id)
);

-- Steuer beim Buchen, je Kennzeichen: Grundlage für Voranmeldung und DATEV.
CREATE TABLE pos_sale_tax (
    tenant_id uuid NOT NULL REFERENCES tenant(id),
    sale_id   uuid NOT NULL,
    tax_code  text NOT NULL,
    rate      numeric(5,2) NOT NULL,
    base      numeric(17,2) NOT NULL,
    tax       numeric(17,2) NOT NULL,
    PRIMARY KEY (tenant_id, sale_id, tax_code),
    FOREIGN KEY (tenant_id, sale_id) REFERENCES pos_sale (tenant_id, id)
);

-- Was die Kasse gemeldet hat, bleibt unverändert. Nur der Stand der Buchung ändert sich.
-- +goose StatementBegin
CREATE FUNCTION pos_sale_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND TG_TABLE_NAME = 'pos_sale' THEN
        IF (NEW.id, NEW.tenant_id, NEW.seq, NEW.register, NEW.receipt, NEW.sold_on, NEW.gross, NEW.source, NEW.digest, NEW.created_at, NEW.created_by)
            IS NOT DISTINCT FROM
           (OLD.id, OLD.tenant_id, OLD.seq, OLD.register, OLD.receipt, OLD.sold_on, OLD.gross, OLD.source, OLD.digest, OLD.created_at, OLD.created_by)
           AND (OLD.status = 'OPEN' OR OLD.status = 'POSTED' AND NEW.status = 'REVERSED'
               AND (NEW.gl_document_id, NEW.issue_id, NEW.return_id) IS NOT DISTINCT FROM (OLD.gl_document_id, OLD.issue_id, OLD.return_id)) THEN
            RETURN NEW;
        END IF;
    END IF;
    RAISE EXCEPTION 'Kassenumsaetze sind unveraenderlich';
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['pos_sale','pos_sale_item','pos_sale_payment','pos_sale_tax'] LOOP
        EXECUTE format('CREATE TRIGGER %I BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION pos_sale_guard()', t || '_guard', t);
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)
            WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- Warenbewegungen der Kasse: Verkauf (POS_OUT) und Rückgabe (POS_IN), ohne Auftrag.
ALTER TABLE goods_movement
    DROP CONSTRAINT goods_movement_kind_check,
    DROP CONSTRAINT goods_movement_order_check,
    ADD CONSTRAINT goods_movement_kind_check CHECK (kind IN ('RECEIPT','ISSUE','RETURN','OPENING','CONSUME','PRODUCE','FREE_IN','FREE_OUT','POS_IN','POS_OUT')),
    ADD CONSTRAINT goods_movement_order_check CHECK (CASE
        WHEN kind = 'RECEIPT' THEN purchase_order_id IS NOT NULL AND sales_order_id IS NULL AND production_order_id IS NULL
        WHEN kind IN ('ISSUE','RETURN') THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL AND production_order_id IS NULL
        WHEN kind IN ('CONSUME','PRODUCE') THEN production_order_id IS NOT NULL AND purchase_order_id IS NULL AND sales_order_id IS NULL
        ELSE num_nonnulls(purchase_order_id, sales_order_id, production_order_id) = 0 END);

-- Kontenfindung erweitern, vorhandene Vorgänge bleiben (wie 00020).
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    SELECT conname, pg_get_constraintdef(oid) AS def INTO STRICT c FROM pg_constraint
        WHERE conrelid = 'account_determination'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%purpose%';
    EXECUTE format('ALTER TABLE account_determination DROP CONSTRAINT %I', c.conname);
    EXECUTE format('ALTER TABLE account_determination ADD CONSTRAINT %I CHECK (%s OR purpose = ''POS_CASH'' OR purpose = ''POS_CARD'')',
        c.conname, substring(c.def FROM 7));
END $$;
-- +goose StatementEnd

-- +goose Down
-- Bricht ab, solange es Warenbewegungen der Kasse gibt: Gebuchtes wird nicht gelöscht.
ALTER TABLE goods_movement
    DROP CONSTRAINT goods_movement_kind_check,
    ADD CONSTRAINT goods_movement_kind_check CHECK (kind IN ('RECEIPT','ISSUE','RETURN','OPENING','CONSUME','PRODUCE','FREE_IN','FREE_OUT'));
DROP TABLE pos_sale_tax, pos_sale_payment, pos_sale_item, pos_sale;
DROP FUNCTION pos_sale_guard();
ALTER TABLE account_determination NO FORCE ROW LEVEL SECURITY;
DELETE FROM account_determination WHERE purpose IN ('POS_CASH','POS_CARD');
ALTER TABLE account_determination FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    SELECT conname, pg_get_constraintdef(oid) AS def INTO STRICT c FROM pg_constraint
        WHERE conrelid = 'account_determination'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%purpose%';
    EXECUTE format('ALTER TABLE account_determination DROP CONSTRAINT %I', c.conname);
    EXECUTE format('ALTER TABLE account_determination ADD CONSTRAINT %I %s', c.conname,
        replace(replace(c.def, ' OR (purpose = ''POS_CASH''::text)', ''), ' OR (purpose = ''POS_CARD''::text)', ''));
END $$;
-- +goose StatementEnd
