package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
)

const (
	numberConstraint = "invoices_year_number"
	italy            = "IT"
)

const (
	issueInvoice = `UPDATE invoices SET number = :number, year = :year, issued_at = now(), document = :document,
			gross_cents = :gross_cents,
			version = version + 1, updated_at = now()
		WHERE id = :id`
	cancelInvoice = `UPDATE invoices SET cancelled_at = now(), cancel_reason = :cancel_reason,
			version = version + 1, updated_at = now()
		WHERE id = :id`
	selectNextNumber = `SELECT coalesce(max(number), 0) + 1 FROM invoices WHERE year = :year AND number_mark = ''`
)

type NextNumber struct {
	Year   int64 `json:"year" db:"year"`
	Number int64 `json:"number" db:"-"`
}

type issuance struct {
	ID         int64        `db:"id"`
	Number     int64        `db:"number"`
	Year       int          `db:"year"`
	Document   []byte       `db:"document"`
	GrossCents amount.Money `db:"gross_cents"`
}

type cancellation struct {
	ID     int64  `db:"id"`
	Reason string `db:"cancel_reason"`
}

type requiredValue struct {
	location string
	value    string
}

func (s *Service) Issue(ctx context.Context, id, number, version int64) (Invoice, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "begin invoice transaction")
	}
	if err := s.issue(ctx, tx, id, number, version); err != nil {
		return Invoice{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back invoice transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, apperr.Wrap(err, "commit invoice transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Cancel(ctx context.Context, id int64, reason string, version int64) (Invoice, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "begin invoice transaction")
	}
	if err := s.cancel(ctx, tx, cancellation{ID: id, Reason: strings.TrimSpace(reason)}, version); err != nil {
		return Invoice{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back invoice transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, apperr.Wrap(err, "commit invoice transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) NextNumber(ctx context.Context, year int64) (NextNumber, error) {
	next := NextNumber{Year: year}
	query, args, err := s.db.BindNamed(selectNextNumber, next)
	if err != nil {
		return NextNumber{}, apperr.Wrap(err, "bind next invoice number")
	}
	if err := s.db.GetContext(ctx, &next.Number, query, args...); err != nil {
		return NextNumber{}, apperr.Wrap(err, "read next invoice number")
	}
	return next, nil
}

func (s *Service) issue(ctx context.Context, tx *sqlx.Tx, id, number, version int64) error {
	from, err := lockSourcesOf(ctx, tx, id)
	if err != nil {
		return err
	}
	current, err := lockStored(ctx, tx, id, version)
	if err != nil {
		return err
	}
	date, err := time.Parse(time.DateOnly, current.header.Date)
	if err != nil {
		return apperr.Wrap(err, "parse invoice date")
	}
	shown, err := s.checkComplete(ctx, tx, current.header, from.credit)
	if err != nil {
		return err
	}
	lines, totals, err := readLines(ctx, tx, id)
	if err != nil {
		return err
	}
	if from.credit.Found {
		totals = from.credit.limitVAT(totals)
	}
	shown.Lines, shown.Totals = lines, &totals
	if fields := checkLimits(shown, from.credit); len(fields) > 0 {
		return apperr.NewValidation("credit above the invoice", fields)
	}
	today, err := s.today()
	if err != nil {
		return err
	}
	issued := issuance{ID: id, Number: number, Year: date.Year()}
	if err := storeIssued(ctx, tx, recordKey{ID: id, Today: today}, issued, shown); err != nil {
		return err
	}
	return s.applyIssued(ctx, tx, current.header, date, shown, from.credit)
}

func (s *Service) applyIssued(ctx context.Context, tx *sqlx.Tx, issued header, date time.Time, shown document,
	credit creditSource,
) error {
	var moved []stock.SaleLine
	for index, line := range shown.Lines {
		if line.ProductID == nil || (issued.Kind == KindCreditNote && !line.Returned) {
			continue
		}
		moved = append(moved, stock.SaleLine{
			ProductID: *line.ProductID,
			Quantity:  line.Quantity,
			Location:  "lines[" + strconv.Itoa(index) + "].quantity",
		})
	}
	if issued.Kind == KindInvoice {
		return s.stocks.RecordSale(ctx, tx, issued.ID, date, moved)
	}
	if err := s.stocks.RecordReturn(ctx, tx, issued.ID, date, moved); err != nil {
		return err
	}
	return useOnCreditedInvoice(ctx, tx, issued, credit, shown.Totals.GrossCents)
}

func (s *Service) checkComplete(ctx context.Context, tx *sqlx.Tx, draft header,
	credit creditSource,
) (document, error) {
	seller, err := company.Read(ctx, tx)
	if err != nil {
		return document{}, err
	}
	buyer, err := customer.Read(ctx, tx, draft.CustomerID)
	if err != nil {
		return document{}, err
	}
	today, err := s.stocks.Today()
	if err != nil {
		return document{}, err
	}
	var fields []apperr.FieldError
	if draft.Date > today.Format(time.DateOnly) {
		fields = append(fields, apperr.FieldError{Location: "invoice.date", Code: apperr.FieldOutOfRange})
	}
	if draft.CreditedInvoiceID != nil && !credit.Found {
		fields = append(fields,
			apperr.FieldError{Location: "invoice.credited_invoice_id", Code: apperr.FieldInvalid})
	}
	fields = append(fields, checkParties(seller, buyer)...)
	if len(fields) > 0 {
		return document{}, apperr.NewValidation("invoice not complete", fields)
	}
	return document{
		Company:       &InvoiceCompany{Profile: seller.Profile, LogoVersion: seller.LogoVersion},
		LogoMediaType: seller.LogoMediaType,
		Customer: InvoiceCustomer{
			Kind:      buyer.Kind,
			Name:      buyer.Name,
			VATNumber: buyer.VATNumber,
			TaxCode:   buyer.TaxCode,
			Address:   buyer.Address,
			Email:     buyer.Email,
			Phone:     buyer.Phone,
		},
	}, nil
}

func checkParties(seller company.Company, buyer customer.Customer) []apperr.FieldError {
	required := []requiredValue{
		{location: "customer.address.street", value: buyer.Address.Street},
		{location: "customer.address.city", value: buyer.Address.City},
		{location: "customer.address.country", value: buyer.Address.Country},
	}
	if buyer.Address.Country == italy {
		location := "customer.vat_number"
		if buyer.Kind == customer.KindPerson {
			location = "customer.tax_code"
		}
		required = append(required,
			requiredValue{location: "customer.address.postal_code", value: buyer.Address.PostalCode},
			requiredValue{location: location, value: buyer.VATNumber + buyer.TaxCode})
	}
	fields := seller.MissingForInvoice()
	for _, needed := range required {
		if needed.value == "" {
			fields = append(fields, apperr.FieldError{Location: needed.location, Code: apperr.FieldRequired})
		}
	}
	return fields
}

func storeIssued(ctx context.Context, tx *sqlx.Tx, key recordKey, issued issuance, shown document) error {
	found, err := readRecord(ctx, tx, key)
	if err != nil {
		return err
	}
	shown.OrderNumber, shown.OrderYear = found.OrderNumber, found.OrderYear
	shown.CreditedInvoice = found.CreditedInvoice
	issued.Document, err = json.Marshal(shown)
	if err != nil {
		return apperr.Wrap(err, "encode invoice document")
	}
	issued.GrossCents = shown.Totals.GrossCents
	if found.Kind == KindCreditNote {
		issued.GrossCents = -shown.Totals.GrossCents
	}
	_, err = tx.NamedExecContext(ctx, issueInvoice, issued)
	if postgres.IsUniqueViolation(err, numberConstraint) {
		return apperr.NewValidation("invoice number taken",
			[]apperr.FieldError{{Location: "body.number", Code: apperr.FieldAlreadyUsed}})
	}
	return apperr.Wrap(err, "store issued invoice")
}

func (s *Service) cancel(ctx context.Context, tx *sqlx.Tx, asked cancellation, version int64) error {
	if _, err := lockSourcesOf(ctx, tx, asked.ID); err != nil {
		return err
	}
	current, err := lockHeader(ctx, tx, asked.ID)
	if err != nil {
		return err
	}
	if current.Version != version {
		return apperr.New(apperr.ErrOutdated, "invoice changed since it was loaded")
	}
	if current.Status != StatusIssued {
		return apperr.New(apperr.ErrInvoiceNotIssued, "invoice is not issued")
	}
	if asked.Reason == "" {
		return apperr.NewValidation("invalid cancellation",
			[]apperr.FieldError{{Location: "body.reason", Code: apperr.FieldRequired}})
	}
	if current.Kind == KindCreditNote {
		return s.cancelCreditNote(ctx, tx, current.header, asked)
	}
	return s.cancelInvoiceRow(ctx, tx, asked)
}

func (s *Service) cancelInvoiceRow(ctx context.Context, tx *sqlx.Tx, asked cancellation) error {
	if err := checkUncredited(ctx, tx, asked.ID); err != nil {
		return err
	}
	open, err := readBalance(ctx, tx, asked.ID)
	if err != nil {
		return err
	}
	if open.PaidCents > 0 || open.CreditedCents > 0 {
		return apperr.New(apperr.ErrInvoiceHasPayments, "invoice has payments")
	}
	if _, err := tx.NamedExecContext(ctx, cancelInvoice, asked); err != nil {
		return apperr.Wrap(err, "store cancelled invoice")
	}
	return s.stocks.ReverseSale(ctx, tx, asked.ID)
}
