package invoice

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
)

const (
	selectLinesToReturn = `SELECT l.id, l.product_id, l.vat_rate_id, l.quantity, l.net_unit_price,
			CAST(coalesce((
				SELECT sum(c.quantity) FROM invoice_lines AS c
				JOIN invoices AS n ON n.id = c.invoice_id
				WHERE c.credited_line_id = l.id AND c.returned AND n.issued_at IS NOT NULL AND n.cancelled_at IS NULL
			), 0) AS bigint) AS returned_quantity
		FROM invoice_lines AS l
		WHERE l.invoice_id = :id
		ORDER BY l.position`
	selectUsedGross = `SELECT CAST(coalesce(-sum(gross_cents), 0) AS bigint) FROM invoices
		WHERE credited_invoice_id = :id AND issued_at IS NOT NULL AND cancelled_at IS NULL`
	selectIssuedNoteExists = `SELECT EXISTS (SELECT 1 FROM invoices
		WHERE credited_invoice_id = :id AND issued_at IS NOT NULL AND cancelled_at IS NULL)`
	selectCreditNotes = `SELECT i.id, i.number, i.year, to_char(i.invoice_date, 'YYYY-MM-DD') AS invoice_date,
			` + statusColumn + ` AS status, i.gross_cents
		FROM invoices AS i
		WHERE i.credited_invoice_id = :id
		ORDER BY i.invoice_date, i.id`
)

type CreditedInvoice struct {
	ID     int64  `json:"id"`
	Number int64  `json:"number"`
	Year   int64  `json:"year"`
	Date   string `json:"date" format:"date"`
}

type CreditNoteSummary struct {
	ID         int64        `json:"id" db:"id"`
	Number     *int64       `json:"number" db:"number"`
	Year       *int64       `json:"year" db:"year"`
	Date       string       `json:"date" db:"invoice_date" format:"date"`
	Status     Status       `json:"status" db:"status" enum:"cancelled,draft,issued"`
	GrossCents amount.Money `json:"gross_cents" db:"gross_cents"`
}

type Creditable struct {
	RemainingCents amount.Money     `json:"remaining_cents"`
	Lines          []CreditableLine `json:"lines" nullable:"false"`
}

type CreditableLine struct {
	InvoiceLineID      int64           `json:"invoice_line_id"`
	ReturnableQuantity amount.Quantity `json:"returnable_quantity"`
}

type creditedLine struct {
	documentline.Key

	Quantity     amount.Quantity  `db:"quantity"`
	NetUnitPrice amount.UnitPrice `db:"net_unit_price"`
	Returned     amount.Quantity  `db:"returned_quantity"`
}

type creditSource struct {
	Found          bool
	ID             int64
	CustomerID     int64
	Date           string
	RemainingCents amount.Money
	lines          []creditedLine
	byID           map[int64]creditedLine
}

func (s *Service) Creditable(ctx context.Context, id int64) (Creditable, error) {
	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return Creditable{}, apperr.Wrap(err, "begin invoice transaction")
	}
	found, err := creditable(ctx, tx, id)
	if err := errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back invoice transaction")); err != nil {
		return Creditable{}, err
	}
	return found, nil
}

func creditable(ctx context.Context, tx *sqlx.Tx, id int64) (Creditable, error) {
	current, err := readHeader(ctx, tx, selectHeader, id)
	if err != nil {
		return Creditable{}, err
	}
	if current.Kind != KindInvoice {
		return Creditable{}, apperr.New(apperr.ErrNotAnInvoice, "credit of a credit note")
	}
	if current.Status != StatusIssued {
		return Creditable{}, apperr.New(apperr.ErrInvoiceNotIssued, "invoice is not issued")
	}
	source, err := readCreditSource(ctx, tx, current.header)
	if err != nil {
		return Creditable{}, err
	}
	found := Creditable{RemainingCents: source.RemainingCents, Lines: make([]CreditableLine, 0, len(source.lines))}
	for _, line := range source.lines {
		found.Lines = append(found.Lines,
			CreditableLine{InvoiceLineID: line.ID, ReturnableQuantity: line.Quantity - line.Returned})
	}
	return found, nil
}

func lockCreditSource(ctx context.Context, tx *sqlx.Tx, id *int64) (creditSource, error) {
	if id == nil {
		return creditSource{}, nil
	}
	locked, err := readHeader(ctx, tx, lockCreditedInvoice, *id)
	if errors.Is(err, apperr.ErrNotFound) {
		return creditSource{}, nil
	}
	if err != nil {
		return creditSource{}, err
	}
	if locked.Status != StatusIssued {
		return creditSource{}, nil
	}
	return readCreditSource(ctx, tx, locked.header)
}

func readCreditSource(ctx context.Context, tx *sqlx.Tx, credited header) (creditSource, error) {
	source := creditSource{Found: true, ID: credited.ID, CustomerID: credited.CustomerID, Date: credited.Date}
	query, args, err := tx.BindNamed(selectLinesToReturn, credited)
	if err != nil {
		return creditSource{}, apperr.Wrap(err, "bind credited lines")
	}
	if err := tx.SelectContext(ctx, &source.lines, query, args...); err != nil {
		return creditSource{}, apperr.Wrap(err, "read credited lines")
	}
	query, args, err = tx.BindNamed(selectUsedGross, credited)
	if err != nil {
		return creditSource{}, apperr.Wrap(err, "bind credited amount")
	}
	var used amount.Money
	if err := tx.GetContext(ctx, &used, query, args...); err != nil {
		return creditSource{}, apperr.Wrap(err, "sum credited amount")
	}
	source.RemainingCents = credited.GrossCents - used
	source.byID = make(map[int64]creditedLine, len(source.lines))
	for _, line := range source.lines {
		source.byID[line.ID] = line
	}
	return source, nil
}

func checkCredited(next header, source creditSource) []apperr.FieldError {
	if next.CreditedInvoiceID == nil {
		return nil
	}
	if next.Kind != KindCreditNote || !source.Found {
		return []apperr.FieldError{{Location: creditedLocation, Code: apperr.FieldInvalid}}
	}
	_, err := time.Parse(time.DateOnly, next.Date)
	if err == nil && next.Date >= documentline.FirstDate && next.Date < source.Date {
		return []apperr.FieldError{{Location: dateLocation, Code: apperr.FieldOutOfRange}}
	}
	return nil
}

func checkCreditLines(draft Draft, records []documentline.Record, source creditSource,
	known []apperr.FieldError,
) []apperr.FieldError {
	var fields []apperr.FieldError
	unlinkable := draft.Kind != KindCreditNote || draft.CreditedInvoiceID == nil
	linked := make(map[int64]bool, len(records))
	for index, record := range records {
		location := pricing.LineLocation(index)
		switch {
		case unlinkable && record.CreditedLineID != nil:
			fields = append(fields,
				apperr.FieldError{Location: location + ".credited_line_id", Code: apperr.FieldInvalid})
		case unlinkable || !source.Found:
		default:
			fields = append(fields, checkCreditedLink(location, record, source, linked, known)...)
		}
	}
	return fields
}

func checkReturned(kind Kind, records []documentline.Record) []apperr.FieldError {
	var fields []apperr.FieldError
	for index, record := range records {
		if record.Returned && (kind != KindCreditNote || record.ProductID == nil) {
			location := pricing.LineLocation(index) + ".returned"
			fields = append(fields, apperr.FieldError{Location: location, Code: apperr.FieldInvalid})
		}
	}
	return fields
}

func checkCreditedLink(location string, record documentline.Record, source creditSource, linked map[int64]bool,
	known []apperr.FieldError,
) []apperr.FieldError {
	if record.CreditedLineID == nil {
		return []apperr.FieldError{{Location: location + ".credited_line_id", Code: apperr.FieldRequired}}
	}
	line, credited := source.byID[*record.CreditedLineID]
	if !credited || linked[line.ID] {
		return []apperr.FieldError{{Location: location + ".credited_line_id", Code: apperr.FieldInvalid}}
	}
	linked[line.ID] = true
	return checkCreditedLine(location, record, line, known)
}

func checkCreditedLine(location string, record documentline.Record, line creditedLine,
	known []apperr.FieldError,
) []apperr.FieldError {
	var fields []apperr.FieldError
	product := apperr.FieldError{Location: location + ".product_id", Code: apperr.FieldInvalid}
	if !line.HasProduct(record.ProductID) && !slices.Contains(known, product) {
		fields = append(fields, product)
	}
	rate := apperr.FieldError{Location: location + ".vat_rate_id", Code: apperr.FieldInvalid}
	if record.VatRateID != line.VatRateID && !slices.Contains(known, rate) {
		fields = append(fields, rate)
	}
	limit := line.Quantity
	if record.Returned {
		limit -= line.Returned
	}
	if record.Quantity > limit {
		fields = append(fields,
			apperr.FieldError{Location: location + ".quantity", Code: apperr.FieldMoreThanRemaining})
	}
	if record.NetUnitPrice > line.NetUnitPrice {
		fields = append(fields,
			apperr.FieldError{Location: location + ".net_unit_price", Code: apperr.FieldOutOfRange})
	}
	return fields
}

func checkLimits(shown document, source creditSource) []apperr.FieldError {
	if !source.Found {
		return nil
	}
	var fields []apperr.FieldError
	for index, line := range shown.Lines {
		if !line.Returned || line.CreditedLineID == nil {
			continue
		}
		credited := source.byID[*line.CreditedLineID]
		if line.Quantity > credited.Quantity-credited.Returned {
			location := "lines[" + strconv.Itoa(index) + "].quantity"
			fields = append(fields, apperr.FieldError{Location: location, Code: apperr.FieldMoreThanRemaining})
		}
	}
	if shown.Totals.GrossCents > source.RemainingCents {
		fields = append(fields, apperr.FieldError{Location: "lines", Code: apperr.FieldMoreThanRemaining})
	}
	return fields
}

func checkUncredited(ctx context.Context, tx *sqlx.Tx, id int64) error {
	query, args, err := tx.BindNamed(selectIssuedNoteExists, header{ID: id})
	if err != nil {
		return apperr.Wrap(err, "bind credit note lookup")
	}
	var credited bool
	if err := tx.GetContext(ctx, &credited, query, args...); err != nil {
		return apperr.Wrap(err, "look up credit notes")
	}
	if credited {
		return apperr.New(apperr.ErrInvoiceCredited, "invoice has a credit note")
	}
	return nil
}

func (s *Service) cancelCreditNote(ctx context.Context, tx *sqlx.Tx, current header, asked cancellation) error {
	if _, err := tx.NamedExecContext(ctx, reverseCreditedUses, current); err != nil {
		return apperr.Wrap(err, "reverse credit of the invoice")
	}
	open, err := readBalance(ctx, tx, asked.ID)
	if err != nil {
		return err
	}
	if open.CreditedCents > 0 {
		return apperr.New(apperr.ErrCreditUsed, "credit used elsewhere")
	}
	if _, err := tx.NamedExecContext(ctx, cancelInvoice, asked); err != nil {
		return apperr.Wrap(err, "store cancelled credit note")
	}
	return s.stocks.ReverseReturn(ctx, tx, asked.ID)
}

func readCreditNotes(ctx context.Context, queryer sqlx.QueryerContext, id int64) ([]CreditNoteSummary, error) {
	query, args, err := sqlx.BindNamed(sqlx.DOLLAR, selectCreditNotes, header{ID: id})
	if err != nil {
		return nil, apperr.Wrap(err, "bind credit notes")
	}
	found := []CreditNoteSummary{}
	if err := sqlx.SelectContext(ctx, queryer, &found, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read credit notes")
	}
	return found, nil
}
