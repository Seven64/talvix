-- +goose Up
-- 00006_business.sql — Stammdaten und Belege: Material, Geschäftspartner,
-- Bestellung, Kundenauftrag, Sachkonten und Buchungsbelege.
-- Alle Verweise laufen über (tenant_id, id): Fremdschlüsselprüfungen umgehen RLS,
-- ohne tenant_id im Schlüssel wären Verweise auf fremde Mandanten möglich.

CREATE TABLE material (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid NOT NULL REFERENCES tenant(id),
    number         text NOT NULL,
    description    text NOT NULL,
    type           text NOT NULL CHECK (type IN ('RAW','SEMI','FINISHED','TRADE','SERVICE')),
    material_group text NOT NULL DEFAULT '',
    base_unit      text NOT NULL,
    price          numeric(15,2) NOT NULL DEFAULT 0 CHECK (price >= 0),
    currency       text NOT NULL DEFAULT 'EUR',
    net_weight     numeric(13,3) NOT NULL DEFAULT 0 CHECK (net_weight >= 0),
    weight_unit    text NOT NULL DEFAULT 'KG',
    note           text NOT NULL DEFAULT '',
    blocked        boolean NOT NULL DEFAULT false,
    version        integer NOT NULL DEFAULT 1,
    created_at     timestamptz NOT NULL DEFAULT now(),
    created_by     text NOT NULL,
    changed_at     timestamptz NOT NULL DEFAULT now(),
    changed_by     text NOT NULL,
    UNIQUE (tenant_id, number),
    UNIQUE (tenant_id, id)
);

CREATE TABLE partner (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    role        text NOT NULL CHECK (role IN ('SUPPLIER','CUSTOMER')),
    number      text NOT NULL,
    name        text NOT NULL,
    street      text NOT NULL DEFAULT '',
    postal_code text NOT NULL DEFAULT '',
    city        text NOT NULL DEFAULT '',
    country     text NOT NULL DEFAULT 'DE',
    email       text NOT NULL DEFAULT '',
    currency    text NOT NULL DEFAULT 'EUR',
    blocked     boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    created_by  text NOT NULL,
    UNIQUE (tenant_id, role, number),
    UNIQUE (tenant_id, id)
);

CREATE TABLE purchase_order (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    number      text NOT NULL,
    supplier_id uuid NOT NULL,
    order_date  date NOT NULL,
    currency    text NOT NULL,
    note        text NOT NULL DEFAULT '',
    status      text NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','CANCELLED')),
    total       numeric(17,2) NOT NULL DEFAULT 0,
    version     integer NOT NULL DEFAULT 1,
    created_at  timestamptz NOT NULL DEFAULT now(),
    created_by  text NOT NULL,
    changed_at  timestamptz NOT NULL DEFAULT now(),
    changed_by  text NOT NULL,
    UNIQUE (tenant_id, number),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, supplier_id) REFERENCES partner (tenant_id, id)
);

CREATE TABLE purchase_order_item (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenant(id),
    order_id      uuid NOT NULL,
    pos           integer NOT NULL,
    material_id   uuid,
    description   text NOT NULL,
    quantity      numeric(13,3) NOT NULL CHECK (quantity > 0),
    unit          text NOT NULL,
    price         numeric(15,2) NOT NULL CHECK (price >= 0),
    amount        numeric(17,2) NOT NULL,
    delivery_date date NOT NULL,
    UNIQUE (tenant_id, order_id, pos),
    FOREIGN KEY (tenant_id, order_id) REFERENCES purchase_order (tenant_id, id),
    FOREIGN KEY (tenant_id, material_id) REFERENCES material (tenant_id, id)
);

CREATE TABLE sales_order (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          uuid NOT NULL REFERENCES tenant(id),
    number             text NOT NULL,
    customer_id        uuid NOT NULL,
    order_date         date NOT NULL,
    customer_reference text NOT NULL DEFAULT '',
    currency           text NOT NULL,
    note               text NOT NULL DEFAULT '',
    status             text NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','CANCELLED')),
    total              numeric(17,2) NOT NULL DEFAULT 0,
    version            integer NOT NULL DEFAULT 1,
    created_at         timestamptz NOT NULL DEFAULT now(),
    created_by         text NOT NULL,
    changed_at         timestamptz NOT NULL DEFAULT now(),
    changed_by         text NOT NULL,
    UNIQUE (tenant_id, number),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, customer_id) REFERENCES partner (tenant_id, id)
);

CREATE TABLE sales_order_item (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenant(id),
    order_id      uuid NOT NULL,
    pos           integer NOT NULL,
    material_id   uuid,
    description   text NOT NULL,
    quantity      numeric(13,3) NOT NULL CHECK (quantity > 0),
    unit          text NOT NULL,
    price         numeric(15,2) NOT NULL CHECK (price >= 0),
    amount        numeric(17,2) NOT NULL,
    delivery_date date NOT NULL,
    UNIQUE (tenant_id, order_id, pos),
    FOREIGN KEY (tenant_id, order_id) REFERENCES sales_order (tenant_id, id),
    FOREIGN KEY (tenant_id, material_id) REFERENCES material (tenant_id, id)
);

CREATE TABLE gl_account (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    number     text NOT NULL,
    name       text NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('ASSET','LIABILITY','EQUITY','REVENUE','EXPENSE')),
    blocked    boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    UNIQUE (tenant_id, number),
    UNIQUE (tenant_id, id)
);

CREATE TABLE gl_document (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenant(id),
    fiscal_year   integer NOT NULL,
    number        text NOT NULL,
    document_date date NOT NULL,
    posting_date  date NOT NULL,
    reference     text NOT NULL DEFAULT '',
    header_text   text NOT NULL DEFAULT '',
    currency      text NOT NULL,
    reversal_of   uuid,
    created_at    timestamptz NOT NULL DEFAULT now(),
    created_by    text NOT NULL,
    UNIQUE (tenant_id, fiscal_year, number),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, reversal_of),
    FOREIGN KEY (tenant_id, reversal_of) REFERENCES gl_document (tenant_id, id)
);

CREATE TABLE gl_item (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    document_id uuid NOT NULL,
    pos         integer NOT NULL,
    account_id  uuid NOT NULL,
    side        text NOT NULL CHECK (side IN ('DEBIT','CREDIT')),
    amount      numeric(17,2) NOT NULL CHECK (amount > 0),
    text        text NOT NULL DEFAULT '',
    UNIQUE (tenant_id, document_id, pos),
    FOREIGN KEY (tenant_id, document_id) REFERENCES gl_document (tenant_id, id),
    FOREIGN KEY (tenant_id, account_id) REFERENCES gl_account (tenant_id, id)
);
CREATE INDEX idx_gl_item_account ON gl_item (tenant_id, account_id);
CREATE INDEX idx_purchase_order_supplier ON purchase_order (tenant_id, supplier_id);
CREATE INDEX idx_sales_order_customer ON sales_order (tenant_id, customer_id);

-- Gebuchte Belege sind unveränderlich; Korrektur nur durch Stornobeleg.
-- +goose StatementBegin
CREATE FUNCTION gl_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'gebuchte Belege sind unveraenderlich';
END $$;
-- +goose StatementEnd
CREATE TRIGGER gl_document_immutable BEFORE UPDATE OR DELETE ON gl_document
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();
CREATE TRIGGER gl_item_immutable BEFORE UPDATE OR DELETE ON gl_item
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();

-- Soll = Haben, geprüft beim Commit.
-- +goose StatementBegin
CREATE FUNCTION gl_balanced() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    doc uuid;
    diff numeric;
    n integer;
BEGIN
    IF TG_TABLE_NAME = 'gl_document' THEN doc := NEW.id; ELSE doc := NEW.document_id; END IF;
    SELECT coalesce(sum(CASE side WHEN 'DEBIT' THEN amount ELSE -amount END), 0), count(*)
      INTO diff, n FROM gl_item WHERE tenant_id = NEW.tenant_id AND document_id = doc;
    IF diff <> 0 OR n < 2 THEN
        RAISE EXCEPTION 'Beleg nicht ausgeglichen';
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER gl_document_balanced AFTER INSERT ON gl_document
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION gl_balanced();
CREATE CONSTRAINT TRIGGER gl_item_balanced AFTER INSERT ON gl_item
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION gl_balanced();

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['material','partner','purchase_order','purchase_order_item',
        'sales_order','sales_order_item','gl_account','gl_document','gl_item'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)
            WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS gl_item, gl_document, gl_account, sales_order_item, sales_order,
    purchase_order_item, purchase_order, partner, material;
DROP FUNCTION IF EXISTS gl_balanced();
DROP FUNCTION IF EXISTS gl_immutable();
