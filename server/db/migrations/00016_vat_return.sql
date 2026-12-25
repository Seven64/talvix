-- +goose Up
-- 00016_vat_return.sql — Umsatzsteuer-Voranmeldungen und das Ergebnis ihrer Übermittlung.

-- PENDING entsteht vor dem Senden: Bricht der Server danach ab, bleibt sichtbar, dass
-- der Stand der Übermittlung zu klären ist. Nur SUBMITTED gilt als abgegeben.
CREATE TABLE vat_return (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid NOT NULL REFERENCES tenant(id),
    seq         bigint GENERATED ALWAYS AS IDENTITY,
    year        integer NOT NULL,
    period      text NOT NULL CHECK (period ~ '^(0[1-9]|1[0-2]|4[1-4])$'), -- Monat oder 41–44 je Quartal
    corrected   boolean NOT NULL,
    provider    text NOT NULL,
    test        boolean NOT NULL,
    boxes       jsonb NOT NULL,
    payload     bytea NOT NULL,
    status      text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','SUBMITTED','TEST','REJECTED')),
    ticket      text NOT NULL DEFAULT '',
    message     text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    created_by  text NOT NULL,
    finished_at timestamptz,
    UNIQUE (tenant_id, id),
    CHECK (status <> 'SUBMITTED' OR NOT test), -- ein Testversand ist nie eine Abgabe
    CHECK (provider <> 'MOCK' OR test)
);
CREATE INDEX idx_vat_return_period ON vat_return (tenant_id, year, period);

-- Nur das Ergebnis darf einmal nachgetragen werden.
-- +goose StatementBegin
CREATE FUNCTION vat_return_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.status = 'PENDING' AND NEW.status <> 'PENDING'
        AND to_jsonb(NEW) - 'status' - 'ticket' - 'message' - 'finished_at'
          = to_jsonb(OLD) - 'status' - 'ticket' - 'message' - 'finished_at' THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'Voranmeldungen sind unveraenderlich';
END $$;
-- +goose StatementEnd
CREATE TRIGGER vat_return_immutable BEFORE UPDATE OR DELETE ON vat_return
    FOR EACH ROW EXECUTE FUNCTION vat_return_immutable();
ALTER TABLE vat_return ENABLE ROW LEVEL SECURITY;
ALTER TABLE vat_return FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON vat_return
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE IF EXISTS vat_return;
DROP FUNCTION IF EXISTS vat_return_immutable();
