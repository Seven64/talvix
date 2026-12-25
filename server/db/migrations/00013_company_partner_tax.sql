-- +goose Up
-- 00013_company_partner_tax.sql — Firmenprofil je Mandant und steuerliche Angaben am
-- Geschäftspartner: Grundlage für Rechnung, E-Rechnung, DATEV und Voranmeldung.

CREATE TABLE company_profile (
    tenant_id          uuid PRIMARY KEY REFERENCES tenant(id),
    name               text NOT NULL,
    street             text NOT NULL DEFAULT '',
    postal_code        text NOT NULL DEFAULT '',
    city               text NOT NULL DEFAULT '',
    country            text NOT NULL DEFAULT 'DE',
    vat_id             text NOT NULL DEFAULT '',
    tax_number         text NOT NULL DEFAULT '', -- wie auf dem Steuerbescheid
    elster_number      text NOT NULL DEFAULT '' CHECK (elster_number ~ '^([0-9]{13})?$'), -- bundeseinheitlich, 13 Stellen
    iban               text NOT NULL DEFAULT '',
    bic                text NOT NULL DEFAULT '',
    contact_name       text NOT NULL DEFAULT '',
    contact_phone      text NOT NULL DEFAULT '',
    contact_email      text NOT NULL DEFAULT '',
    electronic_address text NOT NULL DEFAULT '',
    legal_note         text NOT NULL DEFAULT '', -- Registergericht, Geschäftsführung
    version            integer NOT NULL DEFAULT 1,
    changed_at         timestamptz NOT NULL DEFAULT now(),
    changed_by         text NOT NULL
);

ALTER TABLE company_profile ENABLE ROW LEVEL SECURITY;
ALTER TABLE company_profile FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON company_profile
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- datev_account: Debitoren 10000–69999, Kreditoren 70000–99999, leer = noch nicht vergeben.
ALTER TABLE partner
    ADD COLUMN vat_id             text NOT NULL DEFAULT '',
    ADD COLUMN tax_number         text NOT NULL DEFAULT '',
    ADD COLUMN buyer_reference    text NOT NULL DEFAULT '', -- Leitweg-ID oder Käuferreferenz (BT-10)
    ADD COLUMN electronic_address text NOT NULL DEFAULT '', -- BT-49, leer = E-Mail
    ADD COLUMN datev_account      text NOT NULL DEFAULT '',
    ADD CONSTRAINT partner_datev_account_check CHECK (datev_account = ''
        OR (role = 'CUSTOMER' AND datev_account ~ '^[1-6][0-9]{4}$')
        OR (role = 'SUPPLIER' AND datev_account ~ '^[7-9][0-9]{4}$'));
CREATE UNIQUE INDEX uq_partner_datev_account ON partner (tenant_id, datev_account) WHERE datev_account <> '';

-- +goose Down
DROP INDEX IF EXISTS uq_partner_datev_account;
ALTER TABLE partner DROP CONSTRAINT partner_datev_account_check, DROP COLUMN datev_account, DROP COLUMN electronic_address,
    DROP COLUMN buyer_reference, DROP COLUMN tax_number, DROP COLUMN vat_id;
DROP TABLE IF EXISTS company_profile;
