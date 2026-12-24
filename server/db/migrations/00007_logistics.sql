-- +goose Up
-- 00007_logistics.sql — Bestand, Warenbewegungen, Rechnungen, Steuerkennzeichen und
-- Kontenfindung. Verbindet Bestellung und Kundenauftrag mit Lager und Buchhaltung.
-- Mengen „bestellt" und „reserviert" werden nicht gespeichert, sondern aus den offenen
-- Positionen abgeleitet (Auftragsmenge minus Summe der Bewegungen).

ALTER TABLE purchase_order_item ADD CONSTRAINT purchase_order_item_tenant_id_key UNIQUE (tenant_id, id);
ALTER TABLE sales_order_item ADD CONSTRAINT sales_order_item_tenant_id_key UNIQUE (tenant_id, id);
CREATE INDEX idx_purchase_order_item_material ON purchase_order_item (tenant_id, material_id);
CREATE INDEX idx_sales_order_item_material ON sales_order_item (tenant_id, material_id);

-- Steuerkennzeichen. account_number ist bewusst kein Fremdschlüssel: Die Vorgabe
-- entsteht, bevor der Mandant Konten hat; beim Buchen wird das Konto geprüft.
CREATE TABLE tax_code (
    tenant_id      uuid NOT NULL REFERENCES tenant(id),
    code           text NOT NULL,
    kind           text NOT NULL CHECK (kind IN ('INPUT','OUTPUT')),
    name           text NOT NULL,
    rate           numeric(5,2) NOT NULL CHECK (rate >= 0 AND rate < 100),
    account_number text NOT NULL,
    PRIMARY KEY (tenant_id, code)
);

-- Kontenfindung: Vorgang → Sachkonto.
CREATE TABLE account_determination (
    tenant_id      uuid NOT NULL REFERENCES tenant(id),
    purpose        text NOT NULL CHECK (purpose IN ('STOCK','GR_IR','PAYABLE','RECEIVABLE','REVENUE','COGS','EXPENSE','PRICE_DIFF')),
    account_number text NOT NULL,
    PRIMARY KEY (tenant_id, purpose)
);

-- Freier Bestand und Bestandswert (gleitender Durchschnitt = value / quantity).
CREATE TABLE stock (
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    material_id uuid NOT NULL,
    quantity    numeric(15,3) NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    value       numeric(17,2) NOT NULL DEFAULT 0 CHECK (value >= 0),
    currency    text NOT NULL,
    PRIMARY KEY (tenant_id, material_id),
    CHECK (quantity > 0 OR value = 0),
    FOREIGN KEY (tenant_id, material_id) REFERENCES material (tenant_id, id)
);

-- Gemeinsame Reihenfolge von Bewegungen und Rechnungen eines Vorgangs.
CREATE SEQUENCE logistics_seq;

CREATE TABLE goods_movement (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         uuid NOT NULL REFERENCES tenant(id),
    seq               bigint NOT NULL DEFAULT nextval('logistics_seq'),
    number            text NOT NULL,
    kind              text NOT NULL CHECK (kind IN ('RECEIPT','ISSUE')),
    purchase_order_id uuid,
    sales_order_id    uuid,
    posting_date      date NOT NULL,
    reference         text NOT NULL DEFAULT '',
    note              text NOT NULL DEFAULT '',
    currency          text NOT NULL,
    reversal_of       uuid,
    gl_document_id    uuid, -- leer, wenn der Vorgang keinen Wert hat
    created_at        timestamptz NOT NULL DEFAULT now(),
    created_by        text NOT NULL,
    UNIQUE (tenant_id, number),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, reversal_of),
    UNIQUE (tenant_id, gl_document_id),
    CHECK ((kind = 'RECEIPT' AND purchase_order_id IS NOT NULL AND sales_order_id IS NULL)
        OR (kind = 'ISSUE' AND sales_order_id IS NOT NULL AND purchase_order_id IS NULL)),
    FOREIGN KEY (tenant_id, purchase_order_id) REFERENCES purchase_order (tenant_id, id),
    FOREIGN KEY (tenant_id, sales_order_id) REFERENCES sales_order (tenant_id, id),
    FOREIGN KEY (tenant_id, reversal_of) REFERENCES goods_movement (tenant_id, id),
    FOREIGN KEY (tenant_id, gl_document_id) REFERENCES gl_document (tenant_id, id)
);
CREATE INDEX idx_goods_movement_po ON goods_movement (tenant_id, purchase_order_id);
CREATE INDEX idx_goods_movement_so ON goods_movement (tenant_id, sales_order_id);
CREATE INDEX idx_goods_movement_date ON goods_movement (tenant_id, posting_date);

-- quantity und value zählen den Fortschritt der Auftragsposition (Storno negativ);
-- stock_quantity und stock_value sind die Änderung des Bestands (0 ohne Lagerführung).
CREATE TABLE goods_movement_item (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        uuid NOT NULL REFERENCES tenant(id),
    movement_id      uuid NOT NULL,
    pos              integer NOT NULL,
    purchase_item_id uuid,
    sales_item_id    uuid,
    material_id      uuid,
    description      text NOT NULL,
    unit             text NOT NULL,
    quantity         numeric(13,3) NOT NULL CHECK (quantity <> 0),
    value            numeric(17,2) NOT NULL,
    stock_quantity   numeric(13,3) NOT NULL,
    stock_value      numeric(17,2) NOT NULL,
    UNIQUE (tenant_id, movement_id, pos),
    CHECK ((purchase_item_id IS NULL) <> (sales_item_id IS NULL)),
    CHECK (stock_quantity = 0 OR (material_id IS NOT NULL AND abs(stock_quantity) = abs(quantity))),
    CHECK (stock_quantity <> 0 OR stock_value = 0),
    FOREIGN KEY (tenant_id, movement_id) REFERENCES goods_movement (tenant_id, id),
    FOREIGN KEY (tenant_id, purchase_item_id) REFERENCES purchase_order_item (tenant_id, id),
    FOREIGN KEY (tenant_id, sales_item_id) REFERENCES sales_order_item (tenant_id, id),
    FOREIGN KEY (tenant_id, material_id) REFERENCES material (tenant_id, id)
);
CREATE INDEX idx_goods_movement_item_po ON goods_movement_item (tenant_id, purchase_item_id);
CREATE INDEX idx_goods_movement_item_so ON goods_movement_item (tenant_id, sales_item_id);
CREATE INDEX idx_goods_movement_item_material ON goods_movement_item (tenant_id, material_id);

CREATE TABLE invoice (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         uuid NOT NULL REFERENCES tenant(id),
    seq               bigint NOT NULL DEFAULT nextval('logistics_seq'),
    number            text NOT NULL,
    kind              text NOT NULL CHECK (kind IN ('SUPPLIER','CUSTOMER')),
    purchase_order_id uuid,
    sales_order_id    uuid,
    partner_id        uuid NOT NULL,
    document_date     date NOT NULL,
    posting_date      date NOT NULL,
    reference         text NOT NULL DEFAULT '', -- Rechnungsnummer des Lieferanten
    note              text NOT NULL DEFAULT '',
    currency          text NOT NULL,
    net               numeric(17,2) NOT NULL,
    tax               numeric(17,2) NOT NULL,
    gross             numeric(17,2) NOT NULL CHECK (gross = net + tax),
    cancelled         boolean NOT NULL DEFAULT false,
    reversal_of       uuid,
    gl_document_id    uuid,
    created_at        timestamptz NOT NULL DEFAULT now(),
    created_by        text NOT NULL,
    UNIQUE (tenant_id, number),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, reversal_of),
    UNIQUE (tenant_id, gl_document_id),
    CHECK ((kind = 'SUPPLIER' AND purchase_order_id IS NOT NULL AND sales_order_id IS NULL AND reference <> '')
        OR (kind = 'CUSTOMER' AND sales_order_id IS NOT NULL AND purchase_order_id IS NULL)),
    FOREIGN KEY (tenant_id, purchase_order_id) REFERENCES purchase_order (tenant_id, id),
    FOREIGN KEY (tenant_id, sales_order_id) REFERENCES sales_order (tenant_id, id),
    FOREIGN KEY (tenant_id, partner_id) REFERENCES partner (tenant_id, id),
    FOREIGN KEY (tenant_id, reversal_of) REFERENCES invoice (tenant_id, id),
    FOREIGN KEY (tenant_id, gl_document_id) REFERENCES gl_document (tenant_id, id)
);
CREATE INDEX idx_invoice_po ON invoice (tenant_id, purchase_order_id);
CREATE INDEX idx_invoice_so ON invoice (tenant_id, sales_order_id);
-- Eine Lieferantenrechnung darf nur einmal wirksam erfasst sein; nach Storno wieder.
CREATE UNIQUE INDEX idx_invoice_supplier_reference ON invoice (tenant_id, partner_id, upper(reference))
    WHERE kind = 'SUPPLIER' AND reversal_of IS NULL AND NOT cancelled;

-- cleared: ausgeglichener Betrag der WE/RE-Verrechnung (nur Eingangsrechnung).
CREATE TABLE invoice_item (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        uuid NOT NULL REFERENCES tenant(id),
    invoice_id       uuid NOT NULL,
    pos              integer NOT NULL,
    purchase_item_id uuid,
    sales_item_id    uuid,
    material_id      uuid,
    description      text NOT NULL,
    unit             text NOT NULL,
    quantity         numeric(13,3) NOT NULL CHECK (quantity <> 0),
    net              numeric(17,2) NOT NULL,
    cleared          numeric(17,2) NOT NULL DEFAULT 0,
    tax_code         text NOT NULL,
    UNIQUE (tenant_id, invoice_id, pos),
    CHECK ((purchase_item_id IS NULL) <> (sales_item_id IS NULL)),
    FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoice (tenant_id, id),
    FOREIGN KEY (tenant_id, purchase_item_id) REFERENCES purchase_order_item (tenant_id, id),
    FOREIGN KEY (tenant_id, sales_item_id) REFERENCES sales_order_item (tenant_id, id),
    FOREIGN KEY (tenant_id, material_id) REFERENCES material (tenant_id, id),
    FOREIGN KEY (tenant_id, tax_code) REFERENCES tax_code (tenant_id, code)
);
CREATE INDEX idx_invoice_item_po ON invoice_item (tenant_id, purchase_item_id);
CREATE INDEX idx_invoice_item_so ON invoice_item (tenant_id, sales_item_id);

-- Steuer je Kennzeichen mit dem Satz zum Zeitpunkt der Buchung.
CREATE TABLE invoice_tax (
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    invoice_id uuid NOT NULL,
    tax_code   text NOT NULL,
    rate       numeric(5,2) NOT NULL,
    base       numeric(17,2) NOT NULL,
    tax        numeric(17,2) NOT NULL,
    PRIMARY KEY (tenant_id, invoice_id, tax_code),
    FOREIGN KEY (tenant_id, invoice_id) REFERENCES invoice (tenant_id, id),
    FOREIGN KEY (tenant_id, tax_code) REFERENCES tax_code (tenant_id, code)
);

-- Gebuchtes bleibt unverändert (Funktion aus 00006); Korrektur nur durch Gegenbeleg.
CREATE TRIGGER goods_movement_immutable BEFORE UPDATE OR DELETE ON goods_movement
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();
CREATE TRIGGER goods_movement_item_immutable BEFORE UPDATE OR DELETE ON goods_movement_item
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();
CREATE TRIGGER invoice_item_immutable BEFORE UPDATE OR DELETE ON invoice_item
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();
CREATE TRIGGER invoice_tax_immutable BEFORE UPDATE OR DELETE ON invoice_tax
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();

-- An einer Rechnung darf sich nur das Stornokennzeichen einmal ändern.
-- +goose StatementBegin
CREATE FUNCTION invoice_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND NEW.cancelled AND NOT OLD.cancelled
        AND to_jsonb(NEW) - 'cancelled' = to_jsonb(OLD) - 'cancelled' THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'gebuchte Belege sind unveraenderlich';
END $$;
-- +goose StatementEnd
CREATE TRIGGER invoice_immutable BEFORE UPDATE OR DELETE ON invoice
    FOR EACH ROW EXECUTE FUNCTION invoice_immutable();

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['tax_code','account_determination','stock','goods_movement','goods_movement_item',
        'invoice','invoice_item','invoice_tax'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)
            WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Entfernt Bestände, Bewegungen und Rechnungen. Bereits erzeugte Buchungsbelege
-- bleiben als normale Sachkontenbelege stehen.
DROP TABLE IF EXISTS invoice_tax, invoice_item, invoice, goods_movement_item, goods_movement, stock,
    account_determination, tax_code;
DROP FUNCTION IF EXISTS invoice_immutable();
DROP SEQUENCE IF EXISTS logistics_seq;
DROP INDEX IF EXISTS idx_purchase_order_item_material;
DROP INDEX IF EXISTS idx_sales_order_item_material;
ALTER TABLE purchase_order_item DROP CONSTRAINT IF EXISTS purchase_order_item_tenant_id_key;
ALTER TABLE sales_order_item DROP CONSTRAINT IF EXISTS sales_order_item_tenant_id_key;
