-- +goose Up
CREATE TABLE IF NOT EXISTS customers (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind text NOT NULL CHECK (kind IN ('business', 'person')),
    name text NOT NULL,
    vat_number text NOT NULL DEFAULT '',
    tax_code text NOT NULL DEFAULT '',
    street text NOT NULL DEFAULT '',
    postal_code text NOT NULL DEFAULT '',
    city text NOT NULL DEFAULT '',
    province text NOT NULL DEFAULT '',
    country text NOT NULL DEFAULT '',
    email text NOT NULL DEFAULT '',
    phone text NOT NULL DEFAULT '',
    notes text NOT NULL DEFAULT '',
    payment_terms_days integer CHECK (payment_terms_days BETWEEN 0 AND 365),
    archived_at timestamptz,
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE OR REPLACE FUNCTION vat_identity(country text, vat_number text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    RETURN CASE
        WHEN vat_number = '' THEN ''
        WHEN vat_number ~ '^CHE?[0-9]' OR (country = 'CH' AND vat_number ~ '^[0-9]')
            THEN 'CHE' || regexp_replace(vat_number, '[^0-9]', '', 'g')
        WHEN vat_number LIKE 'GR%' THEN 'EL' || substr(vat_number, 3)
        WHEN vat_number ~ '^[A-Z]{2}' THEN vat_number
        ELSE CASE country WHEN 'GR' THEN 'EL' WHEN 'MC' THEN 'FR' ELSE country END || vat_number
    END;

CREATE UNIQUE INDEX IF NOT EXISTS customers_active_vat_number ON customers (vat_identity(country, vat_number))
    WHERE archived_at IS NULL AND vat_number <> '';

-- +goose Down
DROP TABLE IF EXISTS customers;
DROP FUNCTION IF EXISTS vat_identity(text, text);
