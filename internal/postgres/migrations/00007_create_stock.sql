-- +goose Up
ALTER TABLE products ADD COLUMN IF NOT EXISTS minimum_quantity bigint;

ALTER TABLE products DROP CONSTRAINT IF EXISTS products_minimum_not_negative;

ALTER TABLE products ADD CONSTRAINT products_minimum_not_negative
    CHECK (minimum_quantity >= 0);

CREATE TABLE IF NOT EXISTS stock_movements (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products (id),
    kind text NOT NULL CHECK (kind IN ('load', 'unload', 'correction')),
    movement_date date NOT NULL,
    quantity bigint NOT NULL,
    reason text NOT NULL DEFAULT '',
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT stock_movements_quantity_sign CHECK (
        quantity <> 0 AND (kind <> 'load' OR quantity > 0) AND (kind <> 'unload' OR quantity < 0)
    )
);

CREATE INDEX IF NOT EXISTS stock_movements_history
    ON stock_movements (product_id, movement_date DESC, id DESC) INCLUDE (quantity);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION refuse_stock_movement_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'stock movements cannot be changed or deleted' USING ERRCODE = 'restrict_violation';
END
$$;
-- +goose StatementEnd

CREATE OR REPLACE TRIGGER stock_movements_are_final
    BEFORE UPDATE OR DELETE ON stock_movements
    FOR EACH ROW EXECUTE FUNCTION refuse_stock_movement_change();

-- +goose Down
DROP TABLE IF EXISTS stock_movements;
DROP FUNCTION IF EXISTS refuse_stock_movement_change();
ALTER TABLE products DROP CONSTRAINT IF EXISTS products_minimum_not_negative;
ALTER TABLE products DROP COLUMN IF EXISTS minimum_quantity;
