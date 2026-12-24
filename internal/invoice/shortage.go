package invoice

import (
	"context"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const selectShortages = `SELECT * FROM (
		SELECT p.id, p.code, p.name, p.unit, CAST(sum(l.quantity) AS bigint) AS needed,
			CAST(coalesce((SELECT sum(m.quantity) FROM stock_movements AS m WHERE m.product_id = p.id), 0)
				AS bigint) AS on_hand
		FROM invoice_lines AS l
		JOIN invoices AS i ON i.id = l.invoice_id AND i.issued_at IS NULL
		JOIN products AS p ON p.id = l.product_id AND p.track_stock
		WHERE l.invoice_id = :id
		GROUP BY p.id
	) AS sold
	WHERE on_hand < needed
	ORDER BY code COLLATE italian, id`

type StockShortage struct {
	ProductID int64           `json:"product_id" db:"id"`
	Code      string          `json:"code" db:"code"`
	Name      string          `json:"name" db:"name"`
	Unit      string          `json:"unit" db:"unit"`
	Needed    amount.Quantity `json:"needed" db:"needed"`
	OnHand    amount.Quantity `json:"on_hand" db:"on_hand"`
}

func (s *Service) Shortages(ctx context.Context, id int64) ([]StockShortage, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	query, args, err := s.db.BindNamed(selectShortages, header{ID: id})
	if err != nil {
		return nil, apperr.Wrap(err, "bind invoice stock shortages")
	}
	found := []StockShortage{}
	if err := s.db.SelectContext(ctx, &found, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read invoice stock shortages")
	}
	return found, nil
}
