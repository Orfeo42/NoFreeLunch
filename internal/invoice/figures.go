package invoice

import (
	"context"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	selectMonthlySums = `SELECT to_char(first_day, 'YYYY-MM-DD') AS first_day,
			CAST(sum(invoiced_cents) AS bigint) AS invoiced_cents,
			CAST(sum(owed_cents) AS bigint) AS owed_cents,
			CAST(sum(collected_cents) AS bigint) AS collected_cents
		FROM (
			SELECT date_trunc('month', CAST(i.invoice_date AS timestamp)) AS first_day,
				sum(i.gross_cents) AS invoiced_cents, coalesce(sum(b.owed_cents) FILTER (WHERE i.kind = 'invoice'), 0) AS owed_cents,
				0 AS collected_cents
			FROM invoices AS i
			JOIN invoice_balances AS b ON b.invoice_id = i.id
			WHERE i.invoice_date BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
			GROUP BY 1
			UNION ALL
			SELECT date_trunc('month', CAST(paid_on AS timestamp)), 0, 0, sum(amount_cents)
			FROM payments
			WHERE reversed_at IS NULL AND paid_on BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
			GROUP BY 1
			UNION ALL
			SELECT date_trunc('month', CAST(used_on AS timestamp)), 0, 0, -sum(amount_cents)
			FROM credit_uses
			WHERE invoice_id IS NULL AND reversed_at IS NULL
				AND used_on BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
			GROUP BY 1
		) AS sums
		GROUP BY first_day
		ORDER BY first_day`
	selectIssued = `SELECT EXISTS (SELECT 1 FROM invoices WHERE issued_at IS NOT NULL AND cancelled_at IS NULL)`
)

type MonthlySum struct {
	FirstDay       string       `db:"first_day"`
	InvoicedCents  amount.Money `db:"invoiced_cents"`
	OwedCents      amount.Money `db:"owed_cents"`
	CollectedCents amount.Money `db:"collected_cents"`
}

type period struct {
	From string `db:"from_date"`
	To   string `db:"to_date"`
}

func (s *Service) MonthlySums(ctx context.Context, from, to string) ([]MonthlySum, error) {
	query, args, err := s.db.BindNamed(selectMonthlySums, period{From: from, To: to})
	if err != nil {
		return nil, apperr.Wrap(err, "bind monthly invoice sums")
	}
	var sums []MonthlySum
	if err := s.db.SelectContext(ctx, &sums, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read monthly invoice sums")
	}
	return sums, nil
}

func (s *Service) HasIssued(ctx context.Context) (bool, error) {
	var found bool
	if err := s.db.GetContext(ctx, &found, selectIssued); err != nil {
		return false, apperr.Wrap(err, "look up issued invoices")
	}
	return found, nil
}
