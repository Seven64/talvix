-- +goose Up
-- 00020_scan.sql — Barcode am Material; Ein- und Ausgänge ohne Auftrag (FREE_IN, FREE_OUT).

ALTER TABLE material ADD COLUMN barcode text NOT NULL DEFAULT '';
CREATE UNIQUE INDEX material_barcode_key ON material (tenant_id, barcode) WHERE barcode <> '';

-- Der Trigger goods_movement_item_matches (00019) passt schon: Andere Arten verlangen ein
-- Material und keinen Verweis auf eine Auftragsposition.
ALTER TABLE goods_movement
    DROP CONSTRAINT goods_movement_kind_check,
    DROP CONSTRAINT goods_movement_order_check,
    ADD CONSTRAINT goods_movement_kind_check CHECK (kind IN ('RECEIPT','ISSUE','RETURN','OPENING','CONSUME','PRODUCE','FREE_IN','FREE_OUT')),
    ADD CONSTRAINT goods_movement_order_check CHECK (CASE kind
        WHEN 'RECEIPT' THEN purchase_order_id IS NOT NULL AND sales_order_id IS NULL AND production_order_id IS NULL
        WHEN 'ISSUE' THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL AND production_order_id IS NULL
        WHEN 'RETURN' THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL AND production_order_id IS NULL
        WHEN 'OPENING' THEN num_nonnulls(purchase_order_id, sales_order_id, production_order_id) = 0
        WHEN 'FREE_IN' THEN num_nonnulls(purchase_order_id, sales_order_id, production_order_id) = 0
        WHEN 'FREE_OUT' THEN num_nonnulls(purchase_order_id, sales_order_id, production_order_id) = 0
        ELSE production_order_id IS NOT NULL AND purchase_order_id IS NULL AND sales_order_id IS NULL END),
    -- Ohne Auftrag erklärt nur der Grund die Buchung. Das Storno verweist auf sein Original.
    ADD CONSTRAINT goods_movement_reason_check CHECK (kind NOT IN ('FREE_IN','FREE_OUT') OR reversal_of IS NOT NULL OR note <> '');

-- Kontenfindung erweitern, vorhandene Vorgänge bleiben (wie 00010).
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    SELECT conname, pg_get_constraintdef(oid) AS def INTO STRICT c FROM pg_constraint
        WHERE conrelid = 'account_determination'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%purpose%';
    EXECUTE format('ALTER TABLE account_determination DROP CONSTRAINT %I', c.conname);
    EXECUTE format('ALTER TABLE account_determination ADD CONSTRAINT %I CHECK (%s OR purpose = ''FREE_RECEIPT'' OR purpose = ''FREE_ISSUE'')',
        c.conname, substring(c.def FROM 7));
END $$;
-- +goose StatementEnd

-- +goose Down
-- Bricht ab, solange es Bewegungen ohne Auftrag gibt: Gebuchtes wird nicht gelöscht.
ALTER TABLE goods_movement
    DROP CONSTRAINT goods_movement_reason_check,
    DROP CONSTRAINT goods_movement_kind_check,
    DROP CONSTRAINT goods_movement_order_check,
    ADD CONSTRAINT goods_movement_kind_check CHECK (kind IN ('RECEIPT','ISSUE','RETURN','OPENING','CONSUME','PRODUCE')),
    ADD CONSTRAINT goods_movement_order_check CHECK (CASE kind
        WHEN 'RECEIPT' THEN purchase_order_id IS NOT NULL AND sales_order_id IS NULL AND production_order_id IS NULL
        WHEN 'ISSUE' THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL AND production_order_id IS NULL
        WHEN 'RETURN' THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL AND production_order_id IS NULL
        WHEN 'OPENING' THEN num_nonnulls(purchase_order_id, sales_order_id, production_order_id) = 0
        ELSE production_order_id IS NOT NULL AND purchase_order_id IS NULL AND sales_order_id IS NULL END);
ALTER TABLE account_determination NO FORCE ROW LEVEL SECURITY;
DELETE FROM account_determination WHERE purpose IN ('FREE_RECEIPT','FREE_ISSUE');
ALTER TABLE account_determination FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    SELECT conname, pg_get_constraintdef(oid) AS def INTO STRICT c FROM pg_constraint
        WHERE conrelid = 'account_determination'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%purpose%';
    EXECUTE format('ALTER TABLE account_determination DROP CONSTRAINT %I', c.conname);
    EXECUTE format('ALTER TABLE account_determination ADD CONSTRAINT %I %s', c.conname,
        replace(replace(c.def, ' OR (purpose = ''FREE_RECEIPT''::text)', ''), ' OR (purpose = ''FREE_ISSUE''::text)', ''));
END $$;
-- +goose StatementEnd
DROP INDEX material_barcode_key;
ALTER TABLE material DROP COLUMN barcode;
