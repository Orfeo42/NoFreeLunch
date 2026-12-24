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
	wholeQuantity amount.Quantity = 1000

	selectLinesToReturn = `SELECT l.id, l.product_id, l.vat_rate_id, l.quantity, l.net_unit_price,
			r.returned_quantity, r.credited_net_cents, r.credited
		FROM invoice_lines AS l
		CROSS JOIN LATERAL (
			SELECT CAST(coalesce(sum(c.quantity) FILTER (WHERE c.returned), 0) AS bigint) AS returned_quantity,
				CAST(coalesce(sum(round(CAST(c.quantity AS numeric) * c.net_unit_price / 100000)), 0) AS bigint)
					AS credited_net_cents,
				count(*) > 0 AS credited
			FROM invoice_lines AS c
			JOIN invoices AS n ON n.id = c.invoice_id
			WHERE c.credited_line_id = l.id AND n.issued_at IS NOT NULL AND n.cancelled_at IS NULL
		) AS r
		WHERE l.invoice_id = :id
		ORDER BY l.position`
	selectLeftByRate = `SELECT CAST(t.value ->> 'vat_rate_id' AS bigint) AS vat_rate_id,
			CAST(sum(CASE WHEN i.kind = 'invoice' THEN 1 ELSE -1 END
				* CAST(t.value ->> 'taxable_cents' AS bigint)) AS bigint) AS net_cents,
			CAST(sum(CASE WHEN i.kind = 'invoice' THEN 1 ELSE -1 END
				* CAST(t.value ->> 'vat_cents' AS bigint)) AS bigint) AS vat_cents
		FROM invoices AS i
		CROSS JOIN LATERAL jsonb_array_elements(i.document -> 'totals' -> 'vat_summary') AS t(value)
		WHERE (i.id = :id OR i.credited_invoice_id = :id) AND i.issued_at IS NOT NULL AND i.cancelled_at IS NULL
		GROUP BY 1`
	selectIssuedNoteExists = `SELECT EXISTS (SELECT 1 FROM invoices
		WHERE credited_invoice_id = :id AND issued_at IS NOT NULL AND cancelled_at IS NULL)`
	selectCreditNotes = `SELECT i.id, i.number, i.year, i.number_mark, to_char(i.invoice_date, 'YYYY-MM-DD') AS invoice_date,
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

	NumberMark string `json:"number_mark"`
}

type CreditNoteSummary struct {
	ID         int64        `json:"id" db:"id"`
	Number     *int64       `json:"number" db:"number"`
	Year       *int64       `json:"year" db:"year"`
	Date       string       `json:"date" db:"invoice_date" format:"date"`
	Status     Status       `json:"status" db:"status" enum:"cancelled,draft,issued"`
	GrossCents amount.Money `json:"gross_cents" db:"gross_cents"`

	NumberMark string `json:"number_mark" db:"number_mark"`
}

type Creditable struct {
	RemainingCents amount.Money     `json:"remaining_cents"`
	Lines          []CreditableLine `json:"lines" nullable:"false"`
}

type CreditableLine struct {
	InvoiceLineID      int64           `json:"invoice_line_id"`
	ReturnableQuantity amount.Quantity `json:"returnable_quantity"`
	RemainingNetCents  amount.Money    `json:"remaining_net_cents"`
	Proposal           *Proposal       `json:"proposal"`
}

type Proposal struct {
	Quantity     amount.Quantity  `json:"quantity"`
	NetUnitPrice amount.UnitPrice `json:"net_unit_price"`
}

type creditedLine struct {
	documentline.Key

	Quantity     amount.Quantity  `db:"quantity"`
	NetUnitPrice amount.UnitPrice `db:"net_unit_price"`
	Returned     amount.Quantity  `db:"returned_quantity"`
	CreditedNet  amount.Money     `db:"credited_net_cents"`
	Credited     bool             `db:"credited"`
}

type rateLeft struct {
	VatRateID int64        `db:"vat_rate_id"`
	NetCents  amount.Money `db:"net_cents"`
	VATCents  amount.Money `db:"vat_cents"`
}

type noteLine struct {
	CreditedLineID *int64
	Quantity       amount.Quantity
	NetUnitPrice   amount.UnitPrice
	Returned       bool
}

type takenByNote struct {
	quantity amount.Quantity
	returned amount.Quantity
	net      amount.Money
}

type creditSource struct {
	Found          bool
	ID             int64
	CustomerID     int64
	Date           string
	RemainingCents amount.Money
	Imported       bool
	lines          []creditedLine
	byID           map[int64]creditedLine
	rates          map[int64]rateLeft
}

func (s *Service) Creditable(ctx context.Context, id int64) (Creditable, error) {
	current, source, err := s.viewCredited(ctx, id)
	if err != nil {
		return Creditable{}, err
	}
	if current.Kind != KindInvoice {
		return Creditable{}, apperr.New(apperr.ErrNotAnInvoice, "credit of a credit note")
	}
	if current.Status == StatusDraft {
		return Creditable{}, apperr.New(apperr.ErrInvoiceNotIssued, "invoice is not issued")
	}
	cancelled := current.Status == StatusCancelled
	found := Creditable{Lines: make([]CreditableLine, 0, len(source.lines))}
	if !cancelled {
		found.RemainingCents = source.RemainingCents
	}
	for _, line := range source.lines {
		left := CreditableLine{InvoiceLineID: line.ID}
		if !cancelled {
			net, err := amount.LineTotal(line.Quantity, line.NetUnitPrice)
			if err != nil {
				return Creditable{}, err
			}
			left.ReturnableQuantity, left.RemainingNetCents = line.Quantity-line.Returned, net-line.CreditedNet
			left.Proposal = line.proposal()
		}
		found.Lines = append(found.Lines, left)
	}
	return found, nil
}

func (s *Service) viewCredited(ctx context.Context, id int64) (lockedHeader, creditSource, error) {
	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return lockedHeader{}, creditSource{}, apperr.Wrap(err, "begin invoice transaction")
	}
	current, source, err := readCredited(ctx, tx, id)
	if err := errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back invoice transaction")); err != nil {
		return lockedHeader{}, creditSource{}, err
	}
	return current, source, nil
}

func readCredited(ctx context.Context, tx *sqlx.Tx, id int64) (lockedHeader, creditSource, error) {
	current, err := readHeader(ctx, tx, selectHeader, id)
	if err != nil || current.Kind != KindInvoice || current.Status == StatusDraft {
		return current, creditSource{}, err
	}
	source, err := readCreditSource(ctx, tx, current.header)
	return current, source, err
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
	source, err := readCreditSource(ctx, tx, locked.header)
	source.Imported = locked.Imported
	return source, err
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
	query, args, err = tx.BindNamed(selectLeftByRate, credited)
	if err != nil {
		return creditSource{}, apperr.Wrap(err, "bind credited amounts")
	}
	var rates []rateLeft
	if err := tx.SelectContext(ctx, &rates, query, args...); err != nil {
		return creditSource{}, apperr.Wrap(err, "sum credited amounts")
	}
	source.rates = make(map[int64]rateLeft, len(rates))
	for _, rate := range rates {
		source.rates[rate.VatRateID] = rate
		source.RemainingCents += rate.NetCents + rate.VATCents
	}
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
	lines := make([]noteLine, 0, len(records))
	for index, record := range records {
		lines = append(lines, noteLine{
			CreditedLineID: record.CreditedLineID,
			Quantity:       record.Quantity,
			NetUnitPrice:   record.NetUnitPrice,
			Returned:       record.Returned,
		})
		location := pricing.LineLocation(index)
		switch {
		case unlinkable && record.CreditedLineID != nil:
			fields = append(fields,
				apperr.FieldError{Location: location + ".credited_line_id", Code: apperr.FieldInvalid})
		case unlinkable || !source.Found:
		default:
			fields = append(fields, checkCreditedLink(location, record, source, known)...)
		}
	}
	return append(fields, source.checkRoom("body.", lines)...)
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

func checkCreditedLink(location string, record documentline.Record, source creditSource,
	known []apperr.FieldError,
) []apperr.FieldError {
	if record.CreditedLineID == nil {
		return []apperr.FieldError{{Location: location + ".credited_line_id", Code: apperr.FieldRequired}}
	}
	line, credited := source.byID[*record.CreditedLineID]
	if !credited {
		return []apperr.FieldError{{Location: location + ".credited_line_id", Code: apperr.FieldInvalid}}
	}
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
	if _, price := line.ceiling(); record.NetUnitPrice > price {
		fields = append(fields,
			apperr.FieldError{Location: location + ".net_unit_price", Code: apperr.FieldOutOfRange})
	}
	return fields
}

func (c creditSource) checkRoom(prefix string, lines []noteLine) []apperr.FieldError {
	var fields []apperr.FieldError
	taken := make(map[int64]takenByNote, len(lines))
	for index, line := range lines {
		if line.CreditedLineID == nil {
			continue
		}
		credited, found := c.byID[*line.CreditedLineID]
		if !found {
			continue
		}
		suffix, after := credited.take(taken[credited.ID], line)
		taken[credited.ID] = after
		if suffix != "" {
			location := prefix + "lines[" + strconv.Itoa(index) + "]" + suffix
			fields = append(fields, apperr.FieldError{Location: location, Code: apperr.FieldMoreThanRemaining})
		}
	}
	return fields
}

func (l creditedLine) proposal() *Proposal {
	full, err := amount.LineTotal(l.Quantity, l.NetUnitPrice)
	if err != nil {
		return nil
	}
	left := full - l.CreditedNet
	pieces := l.Quantity
	if l.ProductID != nil {
		pieces -= l.Returned
	}
	if l.exhausted(left, pieces) {
		return nil
	}
	if full <= left && l.Quantity <= pieces {
		return &Proposal{Quantity: l.Quantity, NetUnitPrice: l.NetUnitPrice}
	}
	return l.partProposal(left, pieces)
}

func (l creditedLine) exhausted(left amount.Money, pieces amount.Quantity) bool {
	if left != 0 {
		return false
	}
	if l.ProductID != nil {
		return pieces == 0
	}
	return l.NetUnitPrice != 0 || l.Credited
}

func (l creditedLine) partProposal(left amount.Money, pieces amount.Quantity) *Proposal {
	switch {
	case left == 0:
		return &Proposal{Quantity: pieces}
	case pieces == 0:
		return &Proposal{Quantity: wholeQuantity, NetUnitPrice: amount.HighestUnitPrice(left, wholeQuantity)}
	}
	quantity, exact := amount.ExactQuantity(left, l.NetUnitPrice)
	counts := quantity%wholeQuantity == 0 || l.Quantity%wholeQuantity != 0
	if exact && counts && quantity <= pieces {
		return &Proposal{Quantity: quantity, NetUnitPrice: l.NetUnitPrice}
	}
	return &Proposal{Quantity: pieces, NetUnitPrice: amount.HighestUnitPrice(left, pieces)}
}

func (l creditedLine) ceiling() (amount.Quantity, amount.UnitPrice) {
	proposed := l.proposal()
	if proposed == nil {
		return l.Quantity, l.NetUnitPrice
	}
	return max(l.Quantity, proposed.Quantity), max(l.NetUnitPrice, proposed.NetUnitPrice)
}

func (l creditedLine) take(before takenByNote, line noteLine) (string, takenByNote) {
	full, fullErr := amount.LineTotal(l.Quantity, l.NetUnitPrice)
	net, netErr := amount.LineTotal(line.Quantity, line.NetUnitPrice)
	if errors.Join(fullErr, netErr) != nil {
		return "", before
	}
	room := full - l.CreditedNet - before.net
	most, _ := l.ceiling()
	limit := most - before.quantity
	after := takenByNote{quantity: before.quantity + line.Quantity, returned: before.returned, net: before.net + net}
	if line.Returned {
		limit = min(limit, l.Quantity-l.Returned-before.returned)
		after.returned += line.Quantity
	}
	if line.Quantity > limit || net > room {
		return ".quantity", after
	}
	return "", after
}

func (c creditSource) limitVAT(totals pricing.DocumentTotals) pricing.DocumentTotals {
	totals.VatSummary = slices.Clone(totals.VatSummary)
	totals.VATCents = 0
	for index := range totals.VatSummary {
		rate := &totals.VatSummary[index]
		left := c.rates[rate.VatRateID]
		if rate.TaxableCents == left.NetCents {
			rate.VATCents = left.VATCents
		} else {
			rate.VATCents = min(rate.VATCents, left.VATCents)
		}
		totals.VATCents += rate.VATCents
	}
	totals.GrossCents = totals.NetCents + totals.VATCents
	return totals
}

func checkLimits(shown document, source creditSource) []apperr.FieldError {
	if !source.Found {
		return nil
	}
	lines := make([]noteLine, 0, len(shown.Lines))
	for _, line := range shown.Lines {
		lines = append(lines, noteLine{
			CreditedLineID: line.CreditedLineID,
			Quantity:       line.Quantity,
			NetUnitPrice:   line.NetUnitPrice,
			Returned:       line.Returned,
		})
	}
	return source.checkRoom("", lines)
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
