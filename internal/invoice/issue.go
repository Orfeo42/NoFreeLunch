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
	lockSoldProducts = `SELECT id, track_stock FROM products
		WHERE id IN (SELECT product_id FROM invoice_lines WHERE invoice_id = :id)
		ORDER BY id FOR UPDATE`
	issueInvoice = `UPDATE invoices SET number = :number, year = :year, issued_at = now(), document = :document,
			gross_cents = :gross_cents,
			version = version + 1, updated_at = now()
		WHERE id = :id`
	cancelInvoice = `UPDATE invoices SET cancelled_at = now(), cancel_reason = :cancel_reason,
			version = version + 1, updated_at = now()
		WHERE id = :id`
	selectSales = `SELECT product_id, quantity FROM stock_movements
		WHERE invoice_id = :id AND kind = 'sale'
		ORDER BY id`
	selectNextNumber = `SELECT coalesce(max(number), 0) + 1 FROM invoices WHERE year = :year`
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

type soldProduct struct {
	ID         int64 `db:"id"`
	TrackStock bool  `db:"track_stock"`
}

type sale struct {
	ProductID int64           `db:"product_id"`
	Quantity  amount.Quantity `db:"quantity"`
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
	if _, err := lockSourceOf(ctx, tx, id); err != nil {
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
	shown, err := s.checkComplete(ctx, tx, current.header)
	if err != nil {
		return err
	}
	tracked, err := lockSold(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := storeIssued(ctx, tx, issuance{ID: id, Number: number, Year: date.Year()}, shown); err != nil {
		return err
	}
	return s.takeStock(ctx, tx, id, date, tracked)
}

func (s *Service) checkComplete(ctx context.Context, tx *sqlx.Tx, draft header) (document, error) {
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
	fields = append(fields, checkParties(seller, buyer)...)
	if len(fields) > 0 {
		return document{}, apperr.NewValidation("invoice not complete", fields)
	}
	return document{
		Company:       InvoiceCompany{Profile: seller.Profile, LogoVersion: seller.LogoVersion},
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
	country := seller.Address.Country
	if seller.Version == 0 {
		country = ""
	}
	required := []requiredValue{
		{location: "company.name", value: seller.Name},
		{location: "company.vat_number", value: seller.VATNumber},
		{location: "company.address.street", value: seller.Address.Street},
		{location: "company.address.postal_code", value: seller.Address.PostalCode},
		{location: "company.address.city", value: seller.Address.City},
		{location: "company.address.country", value: country},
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
	var fields []apperr.FieldError
	for _, needed := range required {
		if needed.value == "" {
			fields = append(fields, apperr.FieldError{Location: needed.location, Code: apperr.FieldRequired})
		}
	}
	return fields
}

func lockSold(ctx context.Context, tx *sqlx.Tx, id int64) (map[int64]bool, error) {
	query, args, err := tx.BindNamed(lockSoldProducts, header{ID: id})
	if err != nil {
		return nil, apperr.Wrap(err, "bind sold product lock")
	}
	var products []soldProduct
	if err := tx.SelectContext(ctx, &products, query, args...); err != nil {
		return nil, apperr.Wrap(err, "lock sold products")
	}
	tracked := make(map[int64]bool, len(products))
	for _, product := range products {
		tracked[product.ID] = product.TrackStock
	}
	return tracked, nil
}

func storeIssued(ctx context.Context, tx *sqlx.Tx, issued issuance, shown document) error {
	found, err := readRecord(ctx, tx, issued.ID)
	if err != nil {
		return err
	}
	shown.OrderNumber, shown.OrderYear = found.OrderNumber, found.OrderYear
	shown.Lines, shown.Totals, err = readLines(ctx, tx, issued.ID)
	if err != nil {
		return err
	}
	issued.Document, err = json.Marshal(shown)
	if err != nil {
		return apperr.Wrap(err, "encode invoice document")
	}
	issued.GrossCents = shown.Totals.GrossCents
	_, err = tx.NamedExecContext(ctx, issueInvoice, issued)
	if postgres.IsUniqueViolation(err, numberConstraint) {
		return apperr.NewValidation("invoice number taken",
			[]apperr.FieldError{{Location: "body.number", Code: apperr.FieldAlreadyUsed}})
	}
	return apperr.Wrap(err, "store issued invoice")
}

func (s *Service) takeStock(ctx context.Context, tx *sqlx.Tx, id int64, date time.Time,
	tracked map[int64]bool,
) error {
	lines, _, err := readLines(ctx, tx, id)
	if err != nil {
		return err
	}
	var entries []stock.Entry
	for index, line := range lines {
		if line.ProductID == nil || !tracked[*line.ProductID] {
			continue
		}
		entries = append(entries, stock.Entry{
			ProductID: *line.ProductID,
			Kind:      stock.KindSale,
			Date:      date,
			Quantity:  -line.Quantity,
			InvoiceID: &id,
			Location:  "lines[" + strconv.Itoa(index) + "].quantity",
		})
	}
	return s.stocks.Record(ctx, tx, entries)
}

func (s *Service) cancel(ctx context.Context, tx *sqlx.Tx, asked cancellation, version int64) error {
	if _, err := lockSourceOf(ctx, tx, asked.ID); err != nil {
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
	if _, err := tx.NamedExecContext(ctx, cancelInvoice, asked); err != nil {
		return apperr.Wrap(err, "store cancelled invoice")
	}
	return s.returnStock(ctx, tx, asked.ID)
}

func (s *Service) returnStock(ctx context.Context, tx *sqlx.Tx, id int64) error {
	query, args, err := tx.BindNamed(selectSales, header{ID: id})
	if err != nil {
		return apperr.Wrap(err, "bind invoice sales")
	}
	var sales []sale
	if err := tx.SelectContext(ctx, &sales, query, args...); err != nil {
		return apperr.Wrap(err, "read invoice sales")
	}
	today, err := s.stocks.Today()
	if err != nil {
		return err
	}
	entries := make([]stock.Entry, 0, len(sales))
	for _, sold := range sales {
		entries = append(entries, stock.Entry{
			ProductID: sold.ProductID,
			Kind:      stock.KindSaleCancelled,
			Date:      today,
			Quantity:  -sold.Quantity,
			InvoiceID: &id,
		})
	}
	return s.stocks.Record(ctx, tx, entries)
}
