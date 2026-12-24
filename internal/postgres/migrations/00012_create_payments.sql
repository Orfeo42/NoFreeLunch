-- +goose Up
CREATE TABLE IF NOT EXISTS payments (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    invoice_id bigint NOT NULL REFERENCES invoices (id),
    paid_on date NOT NULL,
    amount_cents bigint NOT NULL CHECK (amount_cents > 0),
    method text NOT NULL CHECK (method IN ('bank_transfer', 'bank_receipt', 'card', 'cash', 'check', 'other')),
    note text NOT NULL DEFAULT '',
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    reversed_at timestamptz
);

CREATE INDEX IF NOT EXISTS payments_invoice
    ON payments (invoice_id, paid_on DESC, id DESC) INCLUDE (amount_cents, reversed_at);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION refuse_payment_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF OLD.reversed_at IS NULL AND NEW.reversed_at IS NOT NULL
            AND to_jsonb(NEW) - 'reversed_at' = to_jsonb(OLD) - 'reversed_at' THEN
            RETURN NEW;
        END IF;
    END IF;
    RAISE EXCEPTION 'payments can only be reversed once, not changed or deleted' USING ERRCODE = 'restrict_violation';
END
$$;
-- +goose StatementEnd

CREATE OR REPLACE TRIGGER payments_are_final
    BEFORE UPDATE OR DELETE ON payments
    FOR EACH ROW EXECUTE FUNCTION refuse_payment_change();

CREATE OR REPLACE VIEW invoice_balances AS
    SELECT i.id AS invoice_id, p.paid_cents, i.gross_cents - p.paid_cents AS owed_cents
    FROM invoices AS i
    CROSS JOIN LATERAL (
        SELECT CAST(coalesce(sum(amount_cents), 0) AS bigint) AS paid_cents
        FROM payments
        WHERE invoice_id = i.id AND reversed_at IS NULL
    ) AS p
    WHERE i.issued_at IS NOT NULL AND i.cancelled_at IS NULL;

-- +goose Down
DROP VIEW IF EXISTS invoice_balances;
DROP TABLE IF EXISTS payments;
DROP FUNCTION IF EXISTS refuse_payment_change();
