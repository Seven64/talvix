-- +goose Up
-- 00017_pricing.sql — Preislisten mit Staffeln, Rabatte und das Schließen offener Restmengen.

-- Ein Staffelpreis. Ohne Partner gilt er allgemein. Zeilen mit gleichem Schlüssel und
-- gleichem Zeitraum bilden eine Staffel; Zeiträume überschneiden sich nicht (prüft die Pflege).
CREATE TABLE price_condition (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid NOT NULL REFERENCES tenant(id),
    side         text NOT NULL CHECK (side IN ('PURCHASE','SALES')),
    material_id  uuid NOT NULL,
    partner_id   uuid,
    currency     text NOT NULL,
    valid_from   date NOT NULL,
    valid_to     date NOT NULL,
    min_quantity numeric(13,3) NOT NULL DEFAULT 0 CHECK (min_quantity >= 0),
    price        numeric(15,2) NOT NULL CHECK (price >= 0), -- je Basismengeneinheit
    created_at   timestamptz NOT NULL DEFAULT now(),
    created_by   text NOT NULL,
    UNIQUE (tenant_id, id),
    UNIQUE NULLS NOT DISTINCT (tenant_id, side, material_id, partner_id, currency, valid_from, min_quantity),
    CHECK (valid_to >= valid_from),
    FOREIGN KEY (tenant_id, material_id) REFERENCES material (tenant_id, id),
    FOREIGN KEY (tenant_id, partner_id) REFERENCES partner (tenant_id, id)
);
ALTER TABLE price_condition ENABLE ROW LEVEL SECURITY;
ALTER TABLE price_condition FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON price_condition
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- amount bleibt der Nettowert der Position, jetzt nach allen Rabatten: Die Summe der
-- Positionen ist die Belegsumme. header_discount ist der verteilte Anteil am Kopfrabatt.
-- closed: Die offene Restmenge wird nicht mehr geliefert.
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['purchase_order','sales_order'] LOOP
        EXECUTE format('ALTER TABLE %I
            ADD COLUMN discount_percent numeric(5,2) NOT NULL DEFAULT 0 CHECK (discount_percent BETWEEN 0 AND 100),
            ADD COLUMN discount_amount numeric(17,2) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0)', t);
        EXECUTE format('ALTER TABLE %I
            ADD COLUMN price_source text NOT NULL DEFAULT ''MANUAL'' CHECK (price_source IN (''MANUAL'',''PARTNER'',''LIST'',''MATERIAL'',''INVOICE'')),
            ADD COLUMN discount_percent numeric(5,2) NOT NULL DEFAULT 0 CHECK (discount_percent BETWEEN 0 AND 100),
            ADD COLUMN discount_amount numeric(17,2) NOT NULL DEFAULT 0 CHECK (discount_amount >= 0),
            ADD COLUMN header_discount numeric(17,2) NOT NULL DEFAULT 0 CHECK (header_discount >= 0),
            ADD COLUMN closed boolean NOT NULL DEFAULT false,
            ADD CONSTRAINT %I CHECK (amount >= 0)', t || '_item', t || '_item_amount_positive');
    END LOOP;
END $$;
-- +goose StatementEnd

-- final: Diese Bewegung hat die Restmenge der Position geschlossen; ihr Storno öffnet sie wieder.
ALTER TABLE goods_movement_item ADD COLUMN final boolean NOT NULL DEFAULT false;

-- +goose Down
-- Preislisten, Rabattangaben und Kennzeichen gehen verloren, die Nettowerte der Positionen bleiben.
ALTER TABLE goods_movement_item DROP COLUMN final;
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['purchase_order','sales_order'] LOOP
        EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I, DROP COLUMN closed, DROP COLUMN header_discount, DROP COLUMN discount_amount,
            DROP COLUMN discount_percent, DROP COLUMN price_source', t || '_item', t || '_item_amount_positive');
        EXECUTE format('ALTER TABLE %I DROP COLUMN discount_amount, DROP COLUMN discount_percent', t);
    END LOOP;
END $$;
-- +goose StatementEnd
DROP TABLE IF EXISTS price_condition;
