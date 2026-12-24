-- +goose Up
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS number bigint;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS year integer;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS issued_at timestamptz;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS cancelled_at timestamptz;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS cancel_reason text NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS document jsonb;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS document_customer_name text
    GENERATED ALWAYS AS (document -> 'customer' ->> 'name') STORED;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS document_order_number bigint
    GENERATED ALWAYS AS (CAST(document ->> 'order_number' AS bigint)) STORED;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS document_order_year integer
    GENERATED ALWAYS AS (CAST(document ->> 'order_year' AS integer)) STORED;

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_issued_complete;

ALTER TABLE invoices ADD CONSTRAINT invoices_issued_complete
    CHECK (num_nonnulls(number, year, issued_at, document) IN (0, 4));

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_cancelled_was_issued;

ALTER TABLE invoices ADD CONSTRAINT invoices_cancelled_was_issued
    CHECK (cancelled_at IS NULL OR issued_at IS NOT NULL);

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_year_number;

ALTER TABLE invoices ADD CONSTRAINT invoices_year_number UNIQUE (year, number);

ALTER TABLE invoice_lines DROP CONSTRAINT IF EXISTS invoice_lines_order_line_id_fkey;

ALTER TABLE invoice_lines ADD CONSTRAINT invoice_lines_order_line_id_fkey
    FOREIGN KEY (order_line_id) REFERENCES order_lines (id) ON DELETE SET NULL;

ALTER TABLE stock_movements ADD COLUMN IF NOT EXISTS invoice_id bigint REFERENCES invoices (id);

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_kind_check;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_kind_check
    CHECK (kind IN ('load', 'unload', 'correction', 'sale', 'sale_cancelled'));

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_quantity_sign;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_quantity_sign CHECK (
    quantity <> 0
    AND (kind NOT IN ('load', 'sale_cancelled') OR quantity > 0)
    AND (kind NOT IN ('unload', 'sale') OR quantity < 0)
);

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_invoice;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_invoice
    CHECK ((invoice_id IS NOT NULL) = (kind IN ('sale', 'sale_cancelled')));

CREATE INDEX IF NOT EXISTS stock_movements_invoice_id ON stock_movements (invoice_id)
    WHERE invoice_id IS NOT NULL;

CREATE OR REPLACE VIEW counted_invoices AS
    SELECT id, order_id FROM invoices WHERE cancelled_at IS NULL;

CREATE OR REPLACE VIEW promised_quantities AS
    SELECT l.product_id,
        CAST(sum(CASE WHEN o.closed_at IS NULL THEN l.quantity - coalesce(q.issued, 0)
            ELSE coalesce(q.drafted, 0) END) AS bigint) AS quantity
    FROM order_lines AS l
    JOIN orders AS o ON o.id = l.order_id
    LEFT JOIN (
        SELECT il.order_line_id,
            sum(il.quantity) FILTER (WHERE i.issued_at IS NOT NULL) AS issued,
            sum(il.quantity) FILTER (WHERE i.issued_at IS NULL) AS drafted
        FROM invoice_lines AS il
        JOIN counted_invoices AS c ON c.id = il.invoice_id
        JOIN invoices AS i ON i.id = c.id
        WHERE il.order_line_id IS NOT NULL
        GROUP BY il.order_line_id
    ) AS q ON q.order_line_id = l.id
    WHERE o.cancelled_at IS NULL AND l.product_id IS NOT NULL
    GROUP BY l.product_id;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION refuse_issued_invoice_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    changeable text[] := ARRAY['cancelled_at', 'cancel_reason', 'version', 'updated_at',
        'document_customer_name', 'document_order_number', 'document_order_year'];
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.cancelled_at IS NULL AND NEW.cancelled_at IS NOT NULL
        AND to_jsonb(NEW) - changeable = to_jsonb(OLD) - changeable THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'issued invoices cannot be changed or deleted' USING ERRCODE = 'restrict_violation';
END
$$;
-- +goose StatementEnd

CREATE OR REPLACE TRIGGER issued_invoices_are_final
    BEFORE UPDATE OR DELETE ON invoices
    FOR EACH ROW WHEN (OLD.issued_at IS NOT NULL) EXECUTE FUNCTION refuse_issued_invoice_change();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION refuse_issued_invoice_line_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    parent record;
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.order_line_id IS NOT NULL AND NEW.order_line_id IS NULL
        AND to_jsonb(NEW) - 'order_line_id' = to_jsonb(OLD) - 'order_line_id'
        AND NOT EXISTS (SELECT 1 FROM order_lines WHERE id = OLD.order_line_id) THEN
        RETURN NEW;
    END IF;
    FOR parent IN SELECT issued_at FROM invoices WHERE id IN (OLD.invoice_id, NEW.invoice_id) FOR SHARE LOOP
        IF parent.issued_at IS NOT NULL THEN
            RAISE EXCEPTION 'lines of issued invoices cannot be changed' USING ERRCODE = 'restrict_violation';
        END IF;
    END LOOP;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE OR REPLACE TRIGGER issued_invoice_lines_are_final
    BEFORE INSERT OR UPDATE OR DELETE ON invoice_lines
    FOR EACH ROW EXECUTE FUNCTION refuse_issued_invoice_line_change();

-- +goose Down
DROP TRIGGER IF EXISTS issued_invoice_lines_are_final ON invoice_lines;
DROP FUNCTION IF EXISTS refuse_issued_invoice_line_change();
DROP TRIGGER IF EXISTS issued_invoices_are_final ON invoices;
DROP FUNCTION IF EXISTS refuse_issued_invoice_change();

CREATE OR REPLACE VIEW promised_quantities AS
    SELECT l.product_id,
        CAST(sum(CASE WHEN o.closed_at IS NULL THEN l.quantity ELSE coalesce(q.quantity, 0) END) AS bigint)
            AS quantity
    FROM order_lines AS l
    JOIN orders AS o ON o.id = l.order_id
    LEFT JOIN invoiced_quantities AS q ON q.order_line_id = l.id
    WHERE o.cancelled_at IS NULL AND l.product_id IS NOT NULL
    GROUP BY l.product_id;

CREATE OR REPLACE VIEW counted_invoices AS
    SELECT id, order_id FROM invoices;

ALTER TABLE stock_movements DISABLE TRIGGER stock_movements_are_final;

DELETE FROM stock_movements WHERE kind IN ('sale', 'sale_cancelled');

ALTER TABLE stock_movements ENABLE TRIGGER stock_movements_are_final;

DROP INDEX IF EXISTS stock_movements_invoice_id;
ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_invoice;
ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_quantity_sign;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_quantity_sign CHECK (
    quantity <> 0 AND (kind <> 'load' OR quantity > 0) AND (kind <> 'unload' OR quantity < 0)
);

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_kind_check;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_kind_check
    CHECK (kind IN ('load', 'unload', 'correction'));

ALTER TABLE stock_movements DROP COLUMN IF EXISTS invoice_id;

ALTER TABLE invoice_lines DROP CONSTRAINT IF EXISTS invoice_lines_order_line_id_fkey;

ALTER TABLE invoice_lines ADD CONSTRAINT invoice_lines_order_line_id_fkey
    FOREIGN KEY (order_line_id) REFERENCES order_lines (id);

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_year_number;
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_cancelled_was_issued;
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_issued_complete;
ALTER TABLE invoices DROP COLUMN IF EXISTS document_order_year;
ALTER TABLE invoices DROP COLUMN IF EXISTS document_order_number;
ALTER TABLE invoices DROP COLUMN IF EXISTS document_customer_name;
ALTER TABLE invoices DROP COLUMN IF EXISTS document;
ALTER TABLE invoices DROP COLUMN IF EXISTS cancel_reason;
ALTER TABLE invoices DROP COLUMN IF EXISTS cancelled_at;
ALTER TABLE invoices DROP COLUMN IF EXISTS issued_at;
ALTER TABLE invoices DROP COLUMN IF EXISTS year;
ALTER TABLE invoices DROP COLUMN IF EXISTS number;
