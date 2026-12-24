-- +goose Up
DELETE FROM company_logo WHERE to_jsonb(company_logo) ? 'content';
ALTER TABLE company_logo ADD COLUMN IF NOT EXISTS object_key text NOT NULL;
ALTER TABLE company_logo DROP COLUMN IF EXISTS content;

-- +goose Down
DELETE FROM company_logo WHERE to_jsonb(company_logo) ? 'object_key';
ALTER TABLE company_logo ADD COLUMN IF NOT EXISTS content bytea NOT NULL;
ALTER TABLE company_logo DROP COLUMN IF EXISTS object_key;
