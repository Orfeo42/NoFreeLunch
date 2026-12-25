package cashreceipt

import (
	"context"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
)

const (
	insertImportedReceipts = `INSERT INTO cash_receipts (receipt_date, gross_cents, method, note, imported_at)
		SELECT CAST(r.receipt_date AS date), r.gross_cents, r.method, r.note, transaction_timestamp()
		FROM unnest(CAST(:dates AS text[]), CAST(:gross_cents AS bigint[]), CAST(:methods AS text[]),
			CAST(:notes AS text[])) AS r(receipt_date, gross_cents, method, note)
		RETURNING id`
	selectImportedReceiptSums = `SELECT CAST(extract(year FROM receipt_date) AS integer) AS year, count(*) AS receipts,
			CAST(sum(gross_cents) AS bigint) AS gross_cents
		FROM cash_receipts
		WHERE id = ANY(:ids)
		GROUP BY 1
		ORDER BY 1`
	analyzeReceipts = `ANALYZE cash_receipts`
)

type Imported struct {
	Date       string
	GrossCents amount.Money
	Method     invoice.PaymentMethod
	Note       string
}

type ImportedSum struct {
	Year       int          `db:"year"`
	Receipts   int          `db:"receipts"`
	GrossCents amount.Money `db:"gross_cents"`
}

type receiptRows struct {
	Dates      []string `db:"dates"`
	GrossCents []int64  `db:"gross_cents"`
	Methods    []string `db:"methods"`
	Notes      []string `db:"notes"`
}

type importedIDs struct {
	IDs []int64 `db:"ids"`
}

func InsertImported(ctx context.Context, tx *sqlx.Tx, receipts []Imported) ([]int64, error) {
	var columns receiptRows
	for _, receipt := range receipts {
		columns.Dates = append(columns.Dates, receipt.Date)
		columns.GrossCents = append(columns.GrossCents, int64(receipt.GrossCents))
		columns.Methods = append(columns.Methods, string(receipt.Method))
		columns.Notes = append(columns.Notes, receipt.Note)
	}
	query, args, err := tx.BindNamed(insertImportedReceipts, columns)
	if err != nil {
		return nil, apperr.Wrap(err, "bind imported cash receipts")
	}
	var ids []int64
	if err := tx.SelectContext(ctx, &ids, query, args...); err != nil {
		return nil, apperr.Wrap(err, "store imported cash receipts")
	}
	if _, err := tx.ExecContext(ctx, analyzeReceipts); err != nil {
		return nil, apperr.Wrap(err, "collect cash receipt statistics")
	}
	return ids, nil
}

func ImportedSums(ctx context.Context, tx *sqlx.Tx, ids []int64) ([]ImportedSum, error) {
	query, args, err := tx.BindNamed(selectImportedReceiptSums, importedIDs{IDs: ids})
	if err != nil {
		return nil, apperr.Wrap(err, "bind imported cash receipt sums")
	}
	var sums []ImportedSum
	if err := tx.SelectContext(ctx, &sums, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read imported cash receipt sums")
	}
	return sums, nil
}
