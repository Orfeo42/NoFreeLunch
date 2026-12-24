-- +goose Up
CREATE TABLE IF NOT EXISTS company_profile (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    name text NOT NULL DEFAULT '',
    vat_number text NOT NULL DEFAULT '',
    tax_code text NOT NULL DEFAULT '',
    street text NOT NULL DEFAULT '',
    postal_code text NOT NULL DEFAULT '',
    city text NOT NULL DEFAULT '',
    province text NOT NULL DEFAULT '',
    country text NOT NULL DEFAULT '',
    email text NOT NULL DEFAULT '',
    certified_email text NOT NULL DEFAULT '',
    phone text NOT NULL DEFAULT '',
    website text NOT NULL DEFAULT '',
    bank_name text NOT NULL DEFAULT '',
    iban text NOT NULL DEFAULT '',
    version bigint NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS company_logo (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    content bytea NOT NULL,
    media_type text NOT NULL,
    sha256 text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS company_logo;
DROP TABLE IF EXISTS company_profile;
