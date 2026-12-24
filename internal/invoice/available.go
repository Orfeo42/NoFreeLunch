package invoice

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
)

type InvoiceableLine struct {
	OrderLineID       int64           `json:"order_line_id"`
	AvailableQuantity amount.Quantity `json:"available_quantity"`
}

func (s *Service) InvoiceableLines(ctx context.Context, orderID, invoiceID int64) ([]InvoiceableLine, error) {
	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, apperr.Wrap(err, "begin invoice transaction")
	}
	lines, err := invoiceableLines(ctx, tx, orderID, invoiceID)
	if err := errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back invoice transaction")); err != nil {
		return nil, err
	}
	return lines, nil
}

func invoiceableLines(ctx context.Context, tx *sqlx.Tx, orderID, invoiceID int64) ([]InvoiceableLine, error) {
	source, err := order.ReadForInvoicing(ctx, tx, orderID)
	if err != nil {
		return nil, err
	}
	if !source.Found {
		return nil, apperr.New(apperr.ErrNotFound, "no such order")
	}
	var current stored
	if invoiceID != 0 {
		owner, err := readInvoiceOrder(ctx, tx, invoiceID)
		if err != nil {
			return nil, err
		}
		if owner == nil || *owner != orderID {
			return nil, apperr.New(apperr.ErrNotFound, "no such draft of the order")
		}
		current, err = readStoredLines(ctx, tx, stored{header: header{ID: invoiceID}})
		if err != nil {
			return nil, err
		}
	}
	lines := make([]InvoiceableLine, 0, len(source.Lines))
	for _, line := range source.Lines {
		lines = append(lines, InvoiceableLine{
			OrderLineID:       line.ID,
			AvailableQuantity: available(line, source.Open, current.held[line.ID]),
		})
	}
	return lines, nil
}

func available(line order.LineProgress, open bool, held amount.Quantity) amount.Quantity {
	if !open {
		return held
	}
	return line.Quantity - line.Invoiced + held
}
