-- +goose Up
CREATE TABLE IF NOT EXISTS payment_terms (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    description text NOT NULL,
    days integer NOT NULL CHECK (days BETWEEN 0 AND 365),
    is_default boolean NOT NULL DEFAULT false,
    archived_at timestamptz,
    version bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT payment_terms_default_stays_active CHECK (NOT is_default OR archived_at IS NULL)
);

CREATE UNIQUE INDEX IF NOT EXISTS payment_terms_description_key
    ON payment_terms ((lower(description COLLATE italian) COLLATE "C"));

CREATE UNIQUE INDEX IF NOT EXISTS payment_terms_one_default ON payment_terms (is_default) WHERE is_default;

INSERT INTO payment_terms (description, days)
SELECT seed.description, seed.days
FROM (VALUES ('Pagamento immediato', 0),
    ('30 giorni', 30),
    ('60 giorni', 60),
    ('90 giorni', 90)) AS seed (description, days)
WHERE NOT EXISTS (SELECT 1 FROM payment_terms);

ALTER TABLE customers ADD COLUMN IF NOT EXISTS payment_term_id bigint
    CONSTRAINT customers_payment_term REFERENCES payment_terms (id);

CREATE INDEX IF NOT EXISTS customers_payment_term_id ON customers (payment_term_id);

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'customers' AND column_name = 'payment_terms_days')
    THEN
        INSERT INTO payment_terms (description, days)
        SELECT CASE wanted.days WHEN 1 THEN '1 giorno' ELSE wanted.days || ' giorni' END, wanted.days
        FROM (SELECT payment_terms_days AS days FROM customers WHERE payment_terms_days IS NOT NULL
            UNION
            SELECT CASE WHEN jsonb_typeof(value) = 'number' THEN
                    CASE WHEN CAST(value #>> '{}' AS numeric) BETWEEN 0 AND 365
                            AND CAST(value #>> '{}' AS numeric) % 1 = 0
                        THEN CAST(CAST(value #>> '{}' AS numeric) AS integer)
                    END
                END
            FROM settings WHERE key = 'payment_terms_days') AS wanted
        WHERE wanted.days IS NOT NULL AND NOT EXISTS (SELECT 1 FROM payment_terms AS t WHERE t.days = wanted.days)
        ORDER BY wanted.days;

        UPDATE customers AS c SET payment_term_id =
            (SELECT t.id FROM payment_terms AS t WHERE t.days = c.payment_terms_days ORDER BY t.id LIMIT 1)
        WHERE c.payment_terms_days IS NOT NULL;

        ALTER TABLE customers DROP COLUMN payment_terms_days;
    END IF;
END
$$;
-- +goose StatementEnd

UPDATE payment_terms SET is_default = true
WHERE id = (SELECT t.id FROM payment_terms AS t
        WHERE t.archived_at IS NULL
            AND t.days = coalesce((SELECT CASE WHEN jsonb_typeof(value) = 'number' THEN
                        CASE WHEN CAST(value #>> '{}' AS numeric) BETWEEN 0 AND 365
                                AND CAST(value #>> '{}' AS numeric) % 1 = 0
                            THEN CAST(CAST(value #>> '{}' AS numeric) AS integer)
                        END
                    END
                FROM settings WHERE key = 'payment_terms_days'), 30)
        ORDER BY t.id
        LIMIT 1)
    AND NOT EXISTS (SELECT 1 FROM payment_terms WHERE is_default);

DELETE FROM settings WHERE key = 'payment_terms_days';

-- +goose Down
ALTER TABLE customers ADD COLUMN IF NOT EXISTS payment_terms_days integer
    CHECK (payment_terms_days BETWEEN 0 AND 365);

-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('payment_terms') IS NOT NULL THEN
        UPDATE customers AS c SET payment_terms_days = t.days
        FROM payment_terms AS t WHERE t.id = c.payment_term_id;

        INSERT INTO settings (key, value)
        SELECT 'payment_terms_days', to_jsonb(days) FROM payment_terms WHERE is_default AND days <> 30
        ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = now();
    END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE customers DROP COLUMN IF EXISTS payment_term_id;
DROP TABLE IF EXISTS payment_terms;
