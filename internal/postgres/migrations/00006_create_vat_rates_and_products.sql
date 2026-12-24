-- +goose Up
CREATE TABLE IF NOT EXISTS vat_rates (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    percentage bigint NOT NULL CHECK (percentage BETWEEN 0 AND 10000),
    description text NOT NULL,
    exemption_reason text NOT NULL DEFAULT '',
    archived_at timestamptz,
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT vat_rates_reason_only_without_vat CHECK ((percentage = 0) = (exemption_reason <> ''))
);

CREATE UNIQUE INDEX IF NOT EXISTS vat_rates_active_key
    ON vat_rates (percentage, (lower(description COLLATE italian) COLLATE "C"),
        (lower(exemption_reason COLLATE italian) COLLATE "C"))
    WHERE archived_at IS NULL;

INSERT INTO vat_rates (percentage, description)
SELECT seed.percentage, seed.description
FROM (VALUES (2200, 'Aliquota ordinaria'),
    (1000, 'Aliquota ridotta 10%'),
    (500, 'Aliquota ridotta 5%'),
    (400, 'Aliquota minima 4%')) AS seed (percentage, description)
WHERE NOT EXISTS (SELECT 1 FROM vat_rates);

CREATE TABLE IF NOT EXISTS products (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code text NOT NULL,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    unit text NOT NULL DEFAULT '',
    net_unit_price bigint NOT NULL CHECK (net_unit_price BETWEEN 0 AND 99999999999),
    vat_rate_id bigint NOT NULL REFERENCES vat_rates (id),
    kind text NOT NULL CHECK (kind IN ('goods', 'service')),
    track_stock boolean NOT NULL DEFAULT false,
    archived_at timestamptz,
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT products_stock_only_for_goods CHECK (NOT track_stock OR kind = 'goods')
);

CREATE UNIQUE INDEX IF NOT EXISTS products_code_key ON products ((lower(code COLLATE italian) COLLATE "C"));

CREATE INDEX IF NOT EXISTS products_vat_rate ON products (vat_rate_id);

-- +goose Down
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS vat_rates;
