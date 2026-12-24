-- +goose Up
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'invoice';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS credited_invoice_id bigint REFERENCES invoices (id);

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_kind_check;

ALTER TABLE invoices ADD CONSTRAINT invoices_kind_check CHECK (kind IN ('invoice', 'credit_note'));

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_only_credit_note_credits;

ALTER TABLE invoices ADD CONSTRAINT invoices_only_credit_note_credits
    CHECK (credited_invoice_id IS NULL OR kind = 'credit_note');

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_credit_note_without_order;

ALTER TABLE invoices ADD CONSTRAINT invoices_credit_note_without_order
    CHECK (kind <> 'credit_note' OR order_id IS NULL);

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_gross_sign;

ALTER TABLE invoices ADD CONSTRAINT invoices_gross_sign CHECK (
    (kind <> 'invoice' OR gross_cents >= 0) AND (kind <> 'credit_note' OR gross_cents <= 0)
);

CREATE INDEX IF NOT EXISTS invoices_credited_invoice ON invoices (credited_invoice_id)
    WHERE credited_invoice_id IS NOT NULL;

ALTER TABLE invoice_lines ADD COLUMN IF NOT EXISTS credited_line_id bigint REFERENCES invoice_lines (id);
ALTER TABLE invoice_lines ADD COLUMN IF NOT EXISTS returned boolean NOT NULL DEFAULT false;

CREATE INDEX IF NOT EXISTS invoice_lines_credited_line ON invoice_lines (credited_line_id)
    WHERE credited_line_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS credit_uses (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    credit_note_id bigint NOT NULL REFERENCES invoices (id),
    invoice_id bigint REFERENCES invoices (id),
    used_on date NOT NULL,
    amount_cents bigint NOT NULL CHECK (amount_cents > 0),
    method text CHECK (method IN ('bank_transfer', 'bank_receipt', 'card', 'cash', 'check', 'other')),
    note text NOT NULL DEFAULT '',
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    reversed_at timestamptz,
    CONSTRAINT credit_uses_method_only_when_paid_back CHECK ((invoice_id IS NULL) = (method IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS credit_uses_credit_note
    ON credit_uses (credit_note_id) INCLUDE (invoice_id, used_on, amount_cents, reversed_at);

CREATE INDEX IF NOT EXISTS credit_uses_invoice ON credit_uses (invoice_id) INCLUDE (amount_cents, reversed_at)
    WHERE invoice_id IS NOT NULL;

CREATE OR REPLACE TRIGGER credit_uses_are_final
    BEFORE UPDATE OR DELETE ON credit_uses
    FOR EACH ROW EXECUTE FUNCTION refuse_final_record_change('reversed once', 'reversed_at');

CREATE OR REPLACE VIEW invoice_balances AS
    SELECT i.id AS invoice_id, p.paid_cents,
        CASE WHEN i.kind = 'credit_note' THEN i.gross_cents + c.credited_cents
            ELSE i.gross_cents - p.paid_cents - c.credited_cents END AS owed_cents,
        c.credited_cents
    FROM invoices AS i
    CROSS JOIN LATERAL (
        SELECT CAST(coalesce(sum(amount_cents), 0) AS bigint) AS paid_cents
        FROM payments
        WHERE invoice_id = i.id AND reversed_at IS NULL
    ) AS p
    CROSS JOIN LATERAL (
        SELECT CAST(coalesce(
            CASE WHEN i.kind = 'credit_note' THEN (
                SELECT sum(amount_cents) FROM credit_uses WHERE credit_note_id = i.id AND reversed_at IS NULL
            ) ELSE (
                SELECT sum(amount_cents) FROM credit_uses WHERE invoice_id = i.id AND reversed_at IS NULL
            ) END, 0) AS bigint) AS credited_cents
    ) AS c
    WHERE i.issued_at IS NOT NULL AND i.cancelled_at IS NULL;

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_kind_check;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_kind_check
    CHECK (kind IN ('load', 'unload', 'correction', 'sale', 'sale_cancelled', 'return', 'return_cancelled'));

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_quantity_sign;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_quantity_sign CHECK (
    quantity <> 0
    AND (kind NOT IN ('load', 'sale_cancelled', 'return') OR quantity > 0)
    AND (kind NOT IN ('unload', 'sale', 'return_cancelled') OR quantity < 0)
);

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_invoice;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_invoice
    CHECK ((invoice_id IS NOT NULL) = (kind IN ('sale', 'sale_cancelled', 'return', 'return_cancelled')));

-- +goose Down
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'invoice';

DROP VIEW IF EXISTS invoice_balances;
DROP TABLE IF EXISTS credit_uses;

CREATE OR REPLACE VIEW invoice_balances AS
    SELECT i.id AS invoice_id, p.paid_cents, i.gross_cents - p.paid_cents AS owed_cents
    FROM invoices AS i
    CROSS JOIN LATERAL (
        SELECT CAST(coalesce(sum(amount_cents), 0) AS bigint) AS paid_cents
        FROM payments
        WHERE invoice_id = i.id AND reversed_at IS NULL
    ) AS p
    WHERE i.issued_at IS NOT NULL AND i.cancelled_at IS NULL;

ALTER TABLE stock_movements DISABLE TRIGGER stock_movements_are_final;

DELETE FROM stock_movements WHERE kind IN ('return', 'return_cancelled');

ALTER TABLE stock_movements ENABLE TRIGGER stock_movements_are_final;

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_invoice;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_invoice
    CHECK ((invoice_id IS NOT NULL) = (kind IN ('sale', 'sale_cancelled')));

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_quantity_sign;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_quantity_sign CHECK (
    quantity <> 0
    AND (kind NOT IN ('load', 'sale_cancelled') OR quantity > 0)
    AND (kind NOT IN ('unload', 'sale') OR quantity < 0)
);

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_kind_check;

ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_kind_check
    CHECK (kind IN ('load', 'unload', 'correction', 'sale', 'sale_cancelled'));

ALTER TABLE invoices DISABLE TRIGGER issued_invoices_are_final;
ALTER TABLE invoice_lines DISABLE TRIGGER issued_invoice_lines_are_final;

DELETE FROM invoices WHERE kind = 'credit_note';

ALTER TABLE invoice_lines ENABLE TRIGGER issued_invoice_lines_are_final;
ALTER TABLE invoices ENABLE TRIGGER issued_invoices_are_final;

ALTER TABLE invoice_lines DROP COLUMN IF EXISTS returned;
ALTER TABLE invoice_lines DROP COLUMN IF EXISTS credited_line_id;
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_gross_sign;
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_credit_note_without_order;
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_only_credit_note_credits;
ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_kind_check;
ALTER TABLE invoices DROP COLUMN IF EXISTS credited_invoice_id;
ALTER TABLE invoices DROP COLUMN IF EXISTS kind;
