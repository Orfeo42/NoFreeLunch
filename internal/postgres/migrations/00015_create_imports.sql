-- +goose Up
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS number_mark text NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS imported_at timestamptz;
ALTER TABLE invoices ALTER COLUMN due_date DROP NOT NULL;
ALTER TABLE cash_receipts ADD COLUMN IF NOT EXISTS imported_at timestamptz;

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_due_date_unless_imported;

ALTER TABLE invoices ADD CONSTRAINT invoices_due_date_unless_imported
    CHECK (due_date IS NOT NULL OR imported_at IS NOT NULL);

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_year_number;

ALTER TABLE invoices ADD CONSTRAINT invoices_year_number UNIQUE (year, number, number_mark);

CREATE TABLE IF NOT EXISTS imports (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    imported_at timestamptz NOT NULL DEFAULT now(),
    file_sha256 text NOT NULL,
    customers bigint NOT NULL,
    invoices bigint NOT NULL,
    credit_notes bigint NOT NULL,
    cash_receipts bigint NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS imports_once ON imports ((true));

-- +goose Down
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS number_mark text NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS imported_at timestamptz;
ALTER TABLE cash_receipts ADD COLUMN IF NOT EXISTS imported_at timestamptz;

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM invoices WHERE imported_at IS NULL AND number_mark <> '') THEN
        RAISE EXCEPTION 'cannot downgrade: documents issued with a number mark would lose it'
            USING ERRCODE = 'restrict_violation';
    END IF;
END
$$;
-- +goose StatementEnd

DROP TABLE IF EXISTS imports;

ALTER TABLE credit_uses DISABLE TRIGGER credit_uses_are_final;
ALTER TABLE payments DISABLE TRIGGER payments_are_final;
ALTER TABLE invoices DISABLE TRIGGER issued_invoices_are_final;
ALTER TABLE cash_receipts DISABLE TRIGGER cash_receipts_are_final;

DELETE FROM credit_uses WHERE credit_note_id IN (SELECT id FROM invoices WHERE imported_at IS NOT NULL)
    OR invoice_id IN (SELECT id FROM invoices WHERE imported_at IS NOT NULL);

DELETE FROM payments WHERE invoice_id IN (SELECT id FROM invoices WHERE imported_at IS NOT NULL);

DELETE FROM invoices WHERE imported_at IS NOT NULL;

DELETE FROM cash_receipts WHERE imported_at IS NOT NULL;

ALTER TABLE cash_receipts ENABLE TRIGGER cash_receipts_are_final;
ALTER TABLE invoices ENABLE TRIGGER issued_invoices_are_final;
ALTER TABLE payments ENABLE TRIGGER payments_are_final;
ALTER TABLE credit_uses ENABLE TRIGGER credit_uses_are_final;

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_year_number;

ALTER TABLE invoices ADD CONSTRAINT invoices_year_number UNIQUE (year, number);

ALTER TABLE invoices DROP CONSTRAINT IF EXISTS invoices_due_date_unless_imported;
ALTER TABLE invoices ALTER COLUMN due_date SET NOT NULL;
ALTER TABLE invoices DROP COLUMN IF EXISTS imported_at;
ALTER TABLE invoices DROP COLUMN IF EXISTS number_mark;
ALTER TABLE cash_receipts DROP COLUMN IF EXISTS imported_at;
