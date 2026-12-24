-- +goose Up
CREATE TABLE IF NOT EXISTS settings (
    key text PRIMARY KEY,
    value jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS setting_changes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    key text NOT NULL,
    old_value jsonb NOT NULL,
    new_value jsonb NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX IF NOT EXISTS setting_changes_newest ON setting_changes (changed_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS setting_changes;
DROP TABLE IF EXISTS settings;
