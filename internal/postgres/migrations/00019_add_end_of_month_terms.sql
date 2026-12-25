-- +goose Up
ALTER TABLE payment_terms ADD COLUMN IF NOT EXISTS end_of_month boolean NOT NULL DEFAULT false;

ALTER TABLE payment_terms DROP CONSTRAINT IF EXISTS payment_terms_end_of_month_in_months;

ALTER TABLE payment_terms ADD CONSTRAINT payment_terms_end_of_month_in_months
    CHECK (NOT end_of_month OR days % 30 = 0);

INSERT INTO payment_terms (description, days, end_of_month)
VALUES ('30 giorni fine mese', 30, true),
    ('60 giorni fine mese', 60, true),
    ('90 giorni fine mese', 90, true)
ON CONFLICT DO NOTHING;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'payment_terms' AND column_name = 'end_of_month')
    THEN
        IF EXISTS (SELECT 1 FROM payment_terms WHERE end_of_month AND is_default) THEN
            RAISE EXCEPTION 'cannot downgrade: the default payment term is an end of month term'
                USING ERRCODE = 'restrict_violation';
        END IF;
        IF EXISTS (SELECT 1 FROM customers AS c JOIN payment_terms AS t ON t.id = c.payment_term_id
            WHERE t.end_of_month)
        THEN
            RAISE EXCEPTION 'cannot downgrade: customers use an end of month payment term'
                USING ERRCODE = 'restrict_violation';
        END IF;
        DELETE FROM payment_terms WHERE end_of_month;
    END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE IF EXISTS payment_terms DROP CONSTRAINT IF EXISTS payment_terms_end_of_month_in_months;
ALTER TABLE IF EXISTS payment_terms DROP COLUMN IF EXISTS end_of_month;
