-- +goose Up
ALTER TABLE vat_rates ADD COLUMN IF NOT EXISTS is_default boolean NOT NULL DEFAULT false;

ALTER TABLE vat_rates DROP CONSTRAINT IF EXISTS vat_rates_default_stays_active;

ALTER TABLE vat_rates ADD CONSTRAINT vat_rates_default_stays_active CHECK (NOT is_default OR archived_at IS NULL);

CREATE UNIQUE INDEX IF NOT EXISTS vat_rates_one_default ON vat_rates (is_default) WHERE is_default;

UPDATE vat_rates SET is_default = true
WHERE id = (SELECT id FROM vat_rates WHERE archived_at IS NULL
        ORDER BY percentage = 2200 DESC, percentage DESC, id
        LIMIT 1)
    AND NOT EXISTS (SELECT 1 FROM vat_rates WHERE is_default);

-- +goose Down
DROP INDEX IF EXISTS vat_rates_one_default;
ALTER TABLE vat_rates DROP CONSTRAINT IF EXISTS vat_rates_default_stays_active;
ALTER TABLE vat_rates DROP COLUMN IF EXISTS is_default;
