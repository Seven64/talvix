-- +goose Up
-- 00014_datev_tax_settings.sql — Zuordnung der Steuerkennzeichen (DATEV, Voranmeldung,
-- E-Rechnung), DATEV-Einstellungen und die Steuerkorrektur aus Skonto je Kennzeichen.

-- NULL heißt „nicht zugeordnet" und ist beim Export ein Fehler; „-" ist die bewusste
-- Entscheidung für keinen Schlüssel bzw. keine Kennzahl.
CREATE TABLE tax_code_setting (
    tenant_id        uuid NOT NULL REFERENCES tenant(id),
    tax_code         text NOT NULL,
    datev_key        text CHECK (datev_key ~ '^(-|[0-9]{1,4})$'),
    vat_box          text CHECK (vat_box ~ '^(-|[0-9]{2})$'),
    category         text NOT NULL DEFAULT '' CHECK (category IN ('','S','Z','E','AE','K','G','O')), -- UNTDID 5305
    exemption_reason text NOT NULL DEFAULT '',
    changed_at       timestamptz NOT NULL DEFAULT now(),
    changed_by       text NOT NULL,
    PRIMARY KEY (tenant_id, tax_code),
    FOREIGN KEY (tenant_id, tax_code) REFERENCES tax_code (tenant_id, code)
);

CREATE TABLE datev_config (
    tenant_id      uuid PRIMARY KEY REFERENCES tenant(id),
    consultant     integer NOT NULL CHECK (consultant BETWEEN 1001 AND 9999999),
    client         integer NOT NULL CHECK (client BETWEEN 1 AND 99999),
    year_start     text NOT NULL DEFAULT '0101' CHECK (year_start ~ '^(0[1-9]|1[0-2])01$'), -- MMTT
    account_length integer NOT NULL DEFAULT 4 CHECK (account_length BETWEEN 4 AND 8),
    chart          text NOT NULL CHECK (chart IN ('SKR03','SKR04')),
    changed_at     timestamptz NOT NULL DEFAULT now(),
    changed_by     text NOT NULL
);

CREATE TABLE datev_account_map (
    tenant_id     uuid NOT NULL REFERENCES tenant(id),
    account_id    uuid NOT NULL,
    datev_account text NOT NULL CHECK (datev_account ~ '^[1-9][0-9]{0,7}$'),
    changed_at    timestamptz NOT NULL DEFAULT now(),
    changed_by    text NOT NULL,
    PRIMARY KEY (tenant_id, account_id),
    FOREIGN KEY (tenant_id, account_id) REFERENCES gl_account (tenant_id, id)
);

-- Minderung von Entgelt und Steuer durch Skonto; Beträge nicht negativ, base + tax je
-- Rechnung ergibt payment_item.discount.
CREATE TABLE payment_item_tax (
    tenant_id  uuid NOT NULL REFERENCES tenant(id),
    payment_id uuid NOT NULL,
    invoice_id uuid NOT NULL,
    tax_code   text NOT NULL,
    rate       numeric(5,2) NOT NULL,
    base       numeric(17,2) NOT NULL,
    tax        numeric(17,2) NOT NULL,
    PRIMARY KEY (tenant_id, payment_id, invoice_id, tax_code),
    FOREIGN KEY (tenant_id, payment_id, invoice_id) REFERENCES payment_item (tenant_id, payment_id, invoice_id),
    FOREIGN KEY (tenant_id, tax_code) REFERENCES tax_code (tenant_id, code)
);
CREATE TRIGGER payment_item_tax_immutable BEFORE UPDATE OR DELETE ON payment_item_tax
    FOR EACH ROW EXECUTE FUNCTION gl_immutable();

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['tax_code_setting','datev_config','datev_account_map','payment_item_tax'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)
            WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Der Skontobetrag bleibt an der Zahlung, seine Aufteilung je Steuerkennzeichen geht verloren.
DROP TABLE IF EXISTS payment_item_tax, datev_account_map, datev_config, tax_code_setting;
