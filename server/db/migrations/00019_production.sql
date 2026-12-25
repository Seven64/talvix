-- +goose Up
-- 00019_production.sql — Stücklisten, Fertigungsaufträge und Rückmeldungen.

CREATE TABLE bom (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid NOT NULL REFERENCES tenant(id),
    material_id   uuid NOT NULL,
    base_quantity numeric(13,3) NOT NULL CHECK (base_quantity > 0),
    note          text NOT NULL DEFAULT '',
    version       integer NOT NULL DEFAULT 1,
    created_at    timestamptz NOT NULL DEFAULT now(),
    created_by    text NOT NULL,
    changed_at    timestamptz NOT NULL DEFAULT now(),
    changed_by    text NOT NULL,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, material_id),
    FOREIGN KEY (tenant_id, material_id) REFERENCES material (tenant_id, id)
);

CREATE TABLE bom_item (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    bom_id      uuid NOT NULL,
    pos         integer NOT NULL,
    material_id uuid NOT NULL,
    quantity    numeric(13,3) NOT NULL CHECK (quantity > 0),
    scrap       numeric(5,2) NOT NULL DEFAULT 0 CHECK (scrap BETWEEN 0 AND 100), -- Zuschlag in Prozent
    valid_from  date NOT NULL,
    valid_to    date NOT NULL,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, bom_id, pos),
    CHECK (valid_to >= valid_from),
    FOREIGN KEY (tenant_id, bom_id) REFERENCES bom (tenant_id, id),
    FOREIGN KEY (tenant_id, material_id) REFERENCES material (tenant_id, id)
);
CREATE INDEX idx_bom_item_material ON bom_item (tenant_id, material_id);

CREATE TABLE production_order (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    number      text NOT NULL,
    material_id uuid NOT NULL,
    quantity    numeric(13,3) NOT NULL CHECK (quantity > 0),
    unit        text NOT NULL,
    start_date  date NOT NULL,
    due_date    date NOT NULL CHECK (due_date >= start_date),
    note        text NOT NULL DEFAULT '',
    status      text NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN','CLOSED','CANCELLED')),
    version     integer NOT NULL DEFAULT 1,
    created_at  timestamptz NOT NULL DEFAULT now(),
    created_by  text NOT NULL,
    changed_at  timestamptz NOT NULL DEFAULT now(),
    changed_by  text NOT NULL,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, number),
    FOREIGN KEY (tenant_id, material_id) REFERENCES material (tenant_id, id)
);
CREATE INDEX idx_production_order_material ON production_order (tenant_id, material_id);

-- Kopie der Stückliste: Spätere Änderungen an ihr wirken nicht auf den Auftrag.
CREATE TABLE production_component (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    order_id    uuid NOT NULL,
    pos         integer NOT NULL,
    material_id uuid NOT NULL,
    description text NOT NULL,
    unit        text NOT NULL,
    quantity    numeric(13,3) NOT NULL CHECK (quantity > 0), -- Bedarf für die Auftragsmenge
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, order_id, pos),
    FOREIGN KEY (tenant_id, order_id) REFERENCES production_order (tenant_id, id),
    FOREIGN KEY (tenant_id, material_id) REFERENCES material (tenant_id, id)
);
CREATE INDEX idx_production_component_material ON production_component (tenant_id, material_id);

ALTER TABLE goods_movement
    ADD COLUMN production_order_id uuid,
    ADD CONSTRAINT goods_movement_production_fkey FOREIGN KEY (tenant_id, production_order_id) REFERENCES production_order (tenant_id, id),
    DROP CONSTRAINT goods_movement_kind_check,
    DROP CONSTRAINT goods_movement_order_check,
    ADD CONSTRAINT goods_movement_kind_check CHECK (kind IN ('RECEIPT','ISSUE','RETURN','OPENING','CONSUME','PRODUCE')),
    ADD CONSTRAINT goods_movement_order_check CHECK (CASE kind
        WHEN 'RECEIPT' THEN purchase_order_id IS NOT NULL AND sales_order_id IS NULL AND production_order_id IS NULL
        WHEN 'ISSUE' THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL AND production_order_id IS NULL
        WHEN 'RETURN' THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL AND production_order_id IS NULL
        WHEN 'OPENING' THEN num_nonnulls(purchase_order_id, sales_order_id, production_order_id) = 0
        ELSE production_order_id IS NOT NULL AND purchase_order_id IS NULL AND sales_order_id IS NULL END);
CREATE INDEX idx_goods_movement_production ON goods_movement (tenant_id, production_order_id) WHERE production_order_id IS NOT NULL;

ALTER TABLE goods_movement_item
    ADD COLUMN component_id uuid,
    ADD CONSTRAINT goods_movement_item_component_fkey FOREIGN KEY (tenant_id, component_id) REFERENCES production_component (tenant_id, id),
    DROP CONSTRAINT goods_movement_item_order_check,
    ADD CONSTRAINT goods_movement_item_order_check CHECK (num_nonnulls(purchase_item_id, sales_item_id, component_id) <= 1);
CREATE INDEX idx_goods_movement_item_component ON goods_movement_item (tenant_id, component_id) WHERE component_id IS NOT NULL;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION goods_movement_item_matches() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE k text;
BEGIN
    SELECT kind INTO k FROM goods_movement WHERE tenant_id = NEW.tenant_id AND id = NEW.movement_id;
    IF coalesce(CASE k
        WHEN 'RECEIPT' THEN NEW.purchase_item_id IS NOT NULL
        WHEN 'ISSUE' THEN NEW.sales_item_id IS NOT NULL
        WHEN 'RETURN' THEN NEW.sales_item_id IS NOT NULL
        WHEN 'CONSUME' THEN NEW.component_id IS NOT NULL AND NEW.material_id IS NOT NULL
        ELSE num_nonnulls(NEW.purchase_item_id, NEW.sales_item_id, NEW.component_id) = 0 AND NEW.material_id IS NOT NULL
    END, false) AND k IS NOT NULL THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'Bewegungsposition passt nicht zur Bewegungsart';
END $$;
-- +goose StatementEnd

-- Eine Rückmeldung verbindet Entnahme und Zugang. issue_id fehlt, wenn nichts entnommen wurde.
-- Storniert ist sie, wenn es zum Zugang einen Gegenbeleg gibt.
CREATE TABLE production_confirmation (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    order_id   uuid NOT NULL,
    issue_id   uuid,
    receipt_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text NOT NULL,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, issue_id),
    UNIQUE (tenant_id, receipt_id),
    FOREIGN KEY (tenant_id, order_id) REFERENCES production_order (tenant_id, id),
    FOREIGN KEY (tenant_id, issue_id) REFERENCES goods_movement (tenant_id, id),
    FOREIGN KEY (tenant_id, receipt_id) REFERENCES goods_movement (tenant_id, id)
);
CREATE INDEX idx_production_confirmation_order ON production_confirmation (tenant_id, order_id);
CREATE TRIGGER production_confirmation_immutable BEFORE UPDATE OR DELETE ON production_confirmation
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();

-- +goose StatementBegin
DO $$
DECLARE t text; c record;
BEGIN
    FOREACH t IN ARRAY ARRAY['bom','bom_item','production_order','production_component','production_confirmation'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)
            WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)', t);
    END LOOP;
    -- Kontenfindung um WIP erweitern, vorhandene Vorgänge bleiben (wie 00010).
    SELECT conname, pg_get_constraintdef(oid) AS def INTO STRICT c FROM pg_constraint
        WHERE conrelid = 'account_determination'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%purpose%';
    EXECUTE format('ALTER TABLE account_determination DROP CONSTRAINT %I', c.conname);
    EXECUTE format('ALTER TABLE account_determination ADD CONSTRAINT %I CHECK (%s OR purpose = ''WIP'')', c.conname, substring(c.def FROM 7));
END $$;
-- +goose StatementEnd

-- +goose Down
-- Bricht ab, solange es Fertigungsbewegungen gibt: Gebuchtes wird nicht gelöscht.
ALTER TABLE goods_movement DROP CONSTRAINT goods_movement_kind_check, DROP CONSTRAINT goods_movement_order_check,
    ADD CONSTRAINT goods_movement_kind_check CHECK (kind IN ('RECEIPT','ISSUE','RETURN','OPENING')),
    ADD CONSTRAINT goods_movement_order_check CHECK (CASE kind
        WHEN 'RECEIPT' THEN purchase_order_id IS NOT NULL AND sales_order_id IS NULL
        WHEN 'ISSUE' THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL
        WHEN 'RETURN' THEN sales_order_id IS NOT NULL AND purchase_order_id IS NULL
        ELSE purchase_order_id IS NULL AND sales_order_id IS NULL END);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION goods_movement_item_matches() RETURNS trigger LANGUAGE plpgsql AS $$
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
DROP TABLE IF EXISTS production_confirmation;
ALTER TABLE goods_movement_item DROP CONSTRAINT goods_movement_item_order_check, DROP CONSTRAINT goods_movement_item_component_fkey,
    DROP COLUMN component_id,
    ADD CONSTRAINT goods_movement_item_order_check CHECK (num_nonnulls(purchase_item_id, sales_item_id) <= 1);
ALTER TABLE goods_movement DROP CONSTRAINT goods_movement_production_fkey, DROP COLUMN production_order_id;
DROP TABLE IF EXISTS production_component, production_order, bom_item, bom;
ALTER TABLE account_determination NO FORCE ROW LEVEL SECURITY;
DELETE FROM account_determination WHERE purpose = 'WIP';
ALTER TABLE account_determination FORCE ROW LEVEL SECURITY;
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    SELECT conname, pg_get_constraintdef(oid) AS def INTO STRICT c FROM pg_constraint
        WHERE conrelid = 'account_determination'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%purpose%';
    EXECUTE format('ALTER TABLE account_determination DROP CONSTRAINT %I', c.conname);
    EXECUTE format('ALTER TABLE account_determination ADD CONSTRAINT %I %s', c.conname, replace(c.def, ' OR (purpose = ''WIP''::text)', ''));
END $$;
-- +goose StatementEnd
