-- +goose Up
-- 00018_returns.sql — Retouren, Gutschriftsanforderungen und Rechnungskorrekturen; Anfangsbestände.

ALTER TABLE invoice_item ADD CONSTRAINT invoice_item_tenant_id_key UNIQUE (tenant_id, id);

-- Retoure (RETURN) und Gutschriftsanforderung (CREDIT) beziehen sich immer auf eine Faktura.
ALTER TABLE sales_order
    ADD COLUMN type text NOT NULL DEFAULT 'STANDARD' CHECK (type IN ('STANDARD','RETURN','CREDIT')),
    ADD COLUMN base_invoice_id uuid,
    ADD CONSTRAINT sales_order_base_check CHECK ((type = 'STANDARD') = (base_invoice_id IS NULL)),
    ADD CONSTRAINT sales_order_base_invoice_fkey FOREIGN KEY (tenant_id, base_invoice_id) REFERENCES invoice (tenant_id, id);
CREATE INDEX idx_sales_order_base_invoice ON sales_order (tenant_id, base_invoice_id) WHERE base_invoice_id IS NOT NULL;
ALTER TABLE sales_order_item
    ADD COLUMN base_invoice_item_id uuid,
    ADD CONSTRAINT sales_order_item_base_fkey FOREIGN KEY (tenant_id, base_invoice_item_id) REFERENCES invoice_item (tenant_id, id);
CREATE INDEX idx_sales_order_item_base ON sales_order_item (tenant_id, base_invoice_item_id) WHERE base_invoice_item_id IS NOT NULL;

-- Eine Rechnungskorrektur hat negative Mengen und Beträge; ihr Stornobeleg wieder positive.
ALTER TABLE invoice
    ADD COLUMN credit_note boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT invoice_credit_note_check CHECK (NOT credit_note OR (kind = 'CUSTOMER' AND (reversal_of IS NOT NULL OR gross <= 0)));

-- Neue Bewegungsarten: RETURN (Kundenretoure) und OPENING (Anfangsbestand ohne Auftrag).
-- Für RECEIPT und ISSUE gilt unverändert dieselbe Bedingung.
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    FOR c IN SELECT conrelid::regclass AS tab, conname FROM pg_constraint WHERE contype = 'c'
        AND ((conrelid = 'goods_movement'::regclass AND pg_get_constraintdef(oid) LIKE '%kind%')
          OR (conrelid = 'goods_movement_item'::regclass AND pg_get_constraintdef(oid) LIKE '%purchase_item_id%')) LOOP
        EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I', c.tab, c.conname);
    END LOOP;
END $$;
-- +goose StatementEnd
ALTER TABLE goods_movement
    ADD CONSTRAINT goods_movement_kind_check CHECK (kind IN ('RECEIPT','ISSUE','RETURN','OPENING')),
    ADD CONSTRAINT goods_movement_order_check CHECK (CASE kind
        WHEN 'RECEIPT' THEN purchase_order_id IS NOT NULL AND sales_order_id IS NULL
        WHEN 'ISSUE' THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL
        WHEN 'RETURN' THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL
        ELSE purchase_order_id IS NULL AND sales_order_id IS NULL END);
ALTER TABLE goods_movement_item
    ADD CONSTRAINT goods_movement_item_order_check CHECK (num_nonnulls(purchase_item_id, sales_item_id) <= 1);

-- Die Position kennt die Bewegungsart nicht. Der Trigger verlangt weiterhin genau den
-- Verweis, der zur Art gehört, statt die Bedingung nur zu lockern.
-- +goose StatementBegin
CREATE FUNCTION goods_movement_item_matches() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE k text;
BEGIN
    SELECT kind INTO k FROM goods_movement WHERE tenant_id = NEW.tenant_id AND id = NEW.movement_id;
    IF coalesce(CASE k
        WHEN 'RECEIPT' THEN NEW.purchase_item_id IS NOT NULL
        WHEN 'ISSUE' THEN NEW.sales_item_id IS NOT NULL
        WHEN 'RETURN' THEN NEW.sales_item_id IS NOT NULL
        WHEN 'OPENING' THEN num_nonnulls(NEW.purchase_item_id, NEW.sales_item_id) = 0 AND NEW.material_id IS NOT NULL
    END, false) THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'Bewegungsposition passt nicht zur Bewegungsart';
END $$;
-- +goose StatementEnd
CREATE TRIGGER goods_movement_item_matches BEFORE INSERT ON goods_movement_item
    FOR EACH ROW EXECUTE FUNCTION goods_movement_item_matches();

-- Kontenfindung um OPENING erweitern, vorhandene Vorgänge bleiben (wie 00010).
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    SELECT conname, pg_get_constraintdef(oid) AS def INTO STRICT c FROM pg_constraint
        WHERE conrelid = 'account_determination'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%purpose%';
    EXECUTE format('ALTER TABLE account_determination DROP CONSTRAINT %I', c.conname);
    EXECUTE format('ALTER TABLE account_determination ADD CONSTRAINT %I CHECK (%s OR purpose = ''OPENING'')', c.conname, substring(c.def FROM 7));
END $$;
-- +goose StatementEnd

-- +goose Down
-- Bricht ab, solange es Retouren oder Anfangsbestände gibt: Gebuchtes wird nicht gelöscht.
ALTER TABLE account_determination NO FORCE ROW LEVEL SECURITY;
DELETE FROM account_determination WHERE purpose = 'OPENING';
ALTER TABLE account_determination FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    SELECT conname, pg_get_constraintdef(oid) AS def INTO STRICT c FROM pg_constraint
        WHERE conrelid = 'account_determination'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%purpose%';
    EXECUTE format('ALTER TABLE account_determination DROP CONSTRAINT %I', c.conname);
    EXECUTE format('ALTER TABLE account_determination ADD CONSTRAINT %I %s', c.conname, replace(c.def, ' OR (purpose = ''OPENING''::text)', ''));
END $$;
-- +goose StatementEnd
DROP TRIGGER goods_movement_item_matches ON goods_movement_item;
DROP FUNCTION goods_movement_item_matches();
ALTER TABLE goods_movement_item DROP CONSTRAINT goods_movement_item_order_check,
    ADD CONSTRAINT goods_movement_item_check CHECK ((purchase_item_id IS NULL) <> (sales_item_id IS NULL));
ALTER TABLE goods_movement DROP CONSTRAINT goods_movement_order_check, DROP CONSTRAINT goods_movement_kind_check,
    ADD CONSTRAINT goods_movement_kind_check CHECK (kind IN ('RECEIPT','ISSUE')),
    ADD CONSTRAINT goods_movement_check CHECK ((kind = 'RECEIPT' AND purchase_order_id IS NOT NULL AND sales_order_id IS NULL)
        OR (kind = 'ISSUE' AND sales_order_id IS NOT NULL AND purchase_order_id IS NULL));
ALTER TABLE invoice DROP CONSTRAINT invoice_credit_note_check, DROP COLUMN credit_note;
ALTER TABLE sales_order_item DROP CONSTRAINT sales_order_item_base_fkey, DROP COLUMN base_invoice_item_id;
ALTER TABLE sales_order DROP CONSTRAINT sales_order_base_invoice_fkey, DROP CONSTRAINT sales_order_base_check,
    DROP COLUMN base_invoice_id, DROP COLUMN type;
ALTER TABLE invoice_item DROP CONSTRAINT invoice_item_tenant_id_key;
