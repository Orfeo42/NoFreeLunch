-- +goose Up
CREATE COLLATION IF NOT EXISTS italian (provider = icu, locale = 'it-IT');

-- +goose Down
DROP COLLATION IF EXISTS italian;
