-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION refuse_final_record_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF to_jsonb(OLD) ->> TG_ARGV[1] IS NULL AND to_jsonb(NEW) ->> TG_ARGV[1] IS NOT NULL
            AND to_jsonb(NEW) - TG_ARGV[1:TG_NARGS - 1] = to_jsonb(OLD) - TG_ARGV[1:TG_NARGS - 1] THEN
            RETURN NEW;
        END IF;
    END IF;
    RAISE EXCEPTION '% can only be %, not changed or deleted', TG_TABLE_NAME, TG_ARGV[0]
        USING ERRCODE = 'restrict_violation';
END
$$;
-- +goose StatementEnd

CREATE OR REPLACE TRIGGER payments_are_final
    BEFORE UPDATE OR DELETE ON payments
    FOR EACH ROW EXECUTE FUNCTION refuse_final_record_change('reversed once', 'reversed_at');

DROP FUNCTION IF EXISTS refuse_payment_change();

CREATE TABLE IF NOT EXISTS cash_receipts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    receipt_date date NOT NULL,
    gross_cents bigint NOT NULL CHECK (gross_cents BETWEEN 1 AND 99999999999),
    vat_rate_id bigint REFERENCES vat_rates (id),
    vat_percentage bigint,
    vat_cents bigint,
    net_cents bigint,
    method text NOT NULL CHECK (method IN ('bank_transfer', 'bank_receipt', 'card', 'cash', 'check', 'other')),
    note text NOT NULL DEFAULT '',
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    cancelled_at timestamptz,
    cancel_reason text NOT NULL DEFAULT '',
    CONSTRAINT cash_receipts_vat_complete
        CHECK (num_nonnulls(vat_rate_id, vat_percentage, vat_cents, net_cents) IN (0, 4)),
    CONSTRAINT cash_receipts_vat_adds_up CHECK (net_cents + vat_cents = gross_cents),
    CONSTRAINT cash_receipts_cancelled_with_reason CHECK ((cancelled_at IS NULL) = (cancel_reason = ''))
);

CREATE INDEX IF NOT EXISTS cash_receipts_date ON cash_receipts (receipt_date DESC, id DESC);

CREATE INDEX IF NOT EXISTS cash_receipts_vat_rate ON cash_receipts (vat_rate_id);

CREATE OR REPLACE TRIGGER cash_receipts_are_final
    BEFORE UPDATE OR DELETE ON cash_receipts
    FOR EACH ROW EXECUTE FUNCTION refuse_final_record_change('cancelled once', 'cancelled_at', 'cancel_reason');

-- +goose Down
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

DROP TABLE IF EXISTS cash_receipts;
DROP FUNCTION IF EXISTS refuse_final_record_change();
