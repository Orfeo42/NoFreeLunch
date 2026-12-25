package invoice

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
)

const (
	statusColumn = `CASE WHEN i.cancelled_at IS NOT NULL THEN 'cancelled'
			WHEN i.issued_at IS NOT NULL THEN 'issued' ELSE 'draft' END`
	customerName = `coalesce(i.document_customer_name, c.name)`
	orderNumber  = `coalesce(i.document_order_number, o.number)`
	orderYear    = `coalesce(i.document_order_year, o.year)`

	paymentStatusColumn = `CASE WHEN b.invoice_id IS NULL THEN NULL WHEN b.owed_cents = 0 THEN 'paid'
			WHEN i.kind = 'credit_note' THEN 'credit_left'
			WHEN i.due_date < CAST(:today AS date) THEN 'overdue' WHEN b.owed_cents < i.gross_cents THEN 'partly_paid'
			ELSE 'unpaid' END`

	invoiceColumns = `i.id, i.kind, i.order_id, ` + orderNumber + ` AS order_number, ` + orderYear + ` AS order_year,
			i.customer_id, ` + customerName + ` AS customer_name,
			to_char(i.invoice_date, 'YYYY-MM-DD') AS invoice_date,
			to_char(i.due_date, 'YYYY-MM-DD') AS due_date, i.number_mark, i.imported_at IS NOT NULL AS imported,
			` + statusColumn + ` AS status, i.number, i.year, coalesce(b.owed_cents, 0) AS owed_cents,
			` + paymentStatusColumn + ` AS payment_status`
	invoiceTables = ` FROM invoices AS i
		JOIN customers AS c ON c.id = i.customer_id
		LEFT JOIN orders AS o ON o.id = i.order_id
		LEFT JOIN invoice_balances AS b ON b.invoice_id = i.id`
	selectInvoice = "SELECT " + invoiceColumns + `, i.gross_cents, i.notes, i.version, i.issued_at, i.cancelled_at,
			i.cancel_reason, i.document, coalesce(b.paid_cents, 0) AS paid_cents,
			coalesce(b.credited_cents, 0) AS credited_cents, i.credited_invoice_id, cr.number AS credited_number,
			cr.year AS credited_year, cr.number_mark AS credited_number_mark,
			cr.cancelled_at IS NOT NULL AS credited_cancelled,
			to_char(cr.invoice_date, 'YYYY-MM-DD') AS credited_date` + invoiceTables + `
		LEFT JOIN invoices AS cr ON cr.id = i.credited_invoice_id
		WHERE i.id = :id`
	selectLines = `SELECT l.id, l.order_line_id, l.product_id, coalesce(p.code, '') AS product_code,
			l.description, l.quantity, l.unit, l.net_unit_price,
			r.id AS "vat_rate.id", r.percentage AS "vat_rate.percentage", r.description AS "vat_rate.description",
			r.exemption_reason AS "vat_rate.exemption_reason", r.archived_at IS NOT NULL AS "vat_rate.archived",
			r.version AS "vat_rate.version", l.credited_line_id, l.returned
		FROM invoice_lines AS l
		JOIN vat_rates AS r ON r.id = l.vat_rate_id
		LEFT JOIN products AS p ON p.id = l.product_id
		WHERE l.invoice_id = :id
		ORDER BY l.position`

	listedInvoices = invoiceTables + `
		WHERE (CAST(:customer_id AS bigint) = 0 OR i.customer_id = :customer_id)
			AND (CAST(:order_id AS bigint) = 0 OR i.order_id = :order_id)
			AND (:kind IN ('', 'all') OR i.kind = :kind)
			AND (:status = 'all' OR :status = ` + statusColumn + `)
			AND (:payment_status = 'all' OR (:payment_status = 'owed' AND b.owed_cents > 0)
				OR :payment_status = ` + paymentStatusColumn + `)
			AND i.invoice_date BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
			AND (:search = '' OR
				contains_all_words(concat_ws(' ', ` + customerName + `, i.notes,
					` + orderNumber + ` || '/' || ` + orderYear + `, i.number || coalesce('/' || NULLIF(i.number_mark, ''), '') || '/' || i.year), :search))`
	countInvoices = `SELECT count(*) AS total,
			CAST(coalesce(sum(i.gross_cents) FILTER (WHERE ` + statusColumn + ` = 'issued'), 0) AS bigint)
				AS gross_cents,
			CAST(coalesce(sum(b.owed_cents) FILTER (WHERE i.kind = 'invoice'), 0) AS bigint) AS owed_cents` + listedInvoices
	selectInvoices = "SELECT " + invoiceColumns + ", i.gross_cents" + listedInvoices + `
		ORDER BY
			CASE WHEN :sort = 'date' AND :direction = 'asc' THEN i.invoice_date END ASC,
			CASE WHEN :sort = 'date' AND :direction = 'desc' THEN i.invoice_date END DESC,
			CASE WHEN :sort = 'due_date' AND :direction = 'asc' THEN i.due_date END ASC NULLS LAST,
			CASE WHEN :sort = 'due_date' AND :direction = 'desc' THEN i.due_date END DESC NULLS LAST,
			CASE WHEN :sort = 'customer' AND :direction = 'asc' THEN ` + customerName + ` END COLLATE italian ASC,
			CASE WHEN :sort = 'customer' AND :direction = 'desc' THEN ` + customerName + ` END COLLATE italian DESC,
			CASE WHEN :sort = 'gross' AND :direction = 'asc' THEN i.gross_cents END ASC,
			CASE WHEN :sort = 'gross' AND :direction = 'desc' THEN i.gross_cents END DESC,
			CASE WHEN :sort = 'number' AND :direction = 'asc' THEN i.year END ASC NULLS LAST,
			CASE WHEN :sort = 'number' AND :direction = 'desc' THEN i.year END DESC NULLS LAST,
			CASE WHEN :sort = 'number' AND :direction = 'asc' THEN i.number END ASC NULLS LAST,
			CASE WHEN :sort = 'number' AND :direction = 'desc' THEN i.number END DESC NULLS LAST,
			CASE WHEN :direction = 'asc' THEN i.id END ASC,
			CASE WHEN :direction = 'desc' THEN i.id END DESC
		LIMIT :limit OFFSET :offset`
)

type Status string

const (
	StatusAll       Status = "all"
	StatusCancelled Status = "cancelled"
	StatusDraft     Status = "draft"
	StatusIssued    Status = "issued"
)

type Kind string

const (
	KindAll        Kind = "all"
	KindCreditNote Kind = "credit_note"
	KindInvoice    Kind = "invoice"
)

type CancelBlock string

const (
	CancelBlockCreditNotes CancelBlock = "credit_notes"
	CancelBlockCreditUsed  CancelBlock = "credit_used"
	CancelBlockCredits     CancelBlock = "credits"
	CancelBlockPayments    CancelBlock = "payments"
)

func (CancelBlock) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{
		Type:     huma.TypeString,
		Nullable: true,
		Enum: []any{
			string(CancelBlockCreditNotes), string(CancelBlockCreditUsed), string(CancelBlockCredits),
			string(CancelBlockPayments), nil,
		},
	}
}

type Sort string

const (
	SortCustomer Sort = "customer"
	SortDate     Sort = "date"
	SortDueDate  Sort = "due_date"
	SortGross    Sort = "gross"
	SortNumber   Sort = "number"
)

type Invoice struct {
	ID           int64                   `json:"id" db:"id"`
	OrderID      *int64                  `json:"order_id" db:"order_id"`
	OrderNumber  *int64                  `json:"order_number" db:"order_number"`
	OrderYear    *int64                  `json:"order_year" db:"order_year"`
	CustomerID   int64                   `json:"customer_id" db:"customer_id"`
	CustomerName string                  `json:"customer_name" db:"customer_name"`
	Date         string                  `json:"date" db:"invoice_date" format:"date"`
	DueDate      *string                 `json:"due_date" db:"due_date" format:"date"`
	Status       Status                  `json:"status" db:"status" enum:"cancelled,draft,issued"`
	Notes        string                  `json:"notes" db:"notes"`
	Lines        []InvoiceLine           `json:"lines" db:"-" nullable:"false"`
	Totals       *pricing.DocumentTotals `json:"totals" db:"-"`
	GrossCents   amount.Money            `json:"gross_cents" db:"gross_cents"`
	Version      int64                   `json:"version" db:"version"`
	Number       *int64                  `json:"number" db:"number"`
	Year         *int64                  `json:"year" db:"year"`
	IssuedAt     *time.Time              `json:"issued_at" db:"issued_at"`
	CancelledAt  *time.Time              `json:"cancelled_at" db:"cancelled_at"`
	CancelReason string                  `json:"cancel_reason" db:"cancel_reason"`
	Company      *InvoiceCompany         `json:"company" db:"-"`
	Customer     *InvoiceCustomer        `json:"customer" db:"-"`
	PaidCents    amount.Money            `json:"paid_cents" db:"paid_cents"`
	OwedCents    amount.Money            `json:"owed_cents" db:"owed_cents"`

	PaymentStatus *PaymentStatus `json:"payment_status" db:"payment_status"`
	Payments      []Payment      `json:"payments" db:"-" nullable:"false"`

	Kind            Kind                `json:"kind" db:"kind" enum:"invoice,credit_note"`
	CreditedInvoice *CreditedInvoice    `json:"credited_invoice" db:"-"`
	CreditNotes     []CreditNoteSummary `json:"credit_notes" db:"-" nullable:"false"`
	CreditedCents   amount.Money        `json:"credited_cents" db:"credited_cents" minimum:"0"`
	CreditUses      []CreditUse         `json:"credit_uses" db:"-" nullable:"false"`

	CancelBlock *CancelBlock `json:"cancel_block" db:"-"`
	Actions     []Action     `json:"actions" db:"-" nullable:"false" enum:"cancel,create_credit_note,delete,edit,issue,record_payment,use_credit"`

	NumberMark string `json:"number_mark" db:"number_mark"`
	Imported   bool   `json:"imported" db:"imported"`
}

type InvoiceCompany struct {
	company.Profile

	LogoVersion string `json:"logo_version"`
}

type InvoiceCustomer struct {
	Kind      customer.Kind `json:"kind" enum:"business,person"`
	Name      string        `json:"name"`
	VATNumber string        `json:"vat_number"`
	TaxCode   string        `json:"tax_code"`
	Address   check.Address `json:"address"`
	Email     string        `json:"email"`
	Phone     string        `json:"phone"`
}

type document struct {
	Company       *InvoiceCompany         `json:"company"`
	LogoMediaType string                  `json:"logo_media_type"`
	Customer      InvoiceCustomer         `json:"customer"`
	OrderNumber   *int64                  `json:"order_number"`
	OrderYear     *int64                  `json:"order_year"`
	Lines         []InvoiceLine           `json:"lines"`
	Totals        *pricing.DocumentTotals `json:"totals"`

	CreditedInvoice *CreditedInvoice `json:"credited_invoice"`
}

type record struct {
	Invoice

	Document []byte `db:"document"`

	CreditedInvoiceID *int64  `db:"credited_invoice_id"`
	CreditedNumber    *int64  `db:"credited_number"`
	CreditedYear      *int64  `db:"credited_year"`
	CreditedDate      *string `db:"credited_date"`

	CreditedNumberMark *string `db:"credited_number_mark"`
	CreditedCancelled  bool    `db:"credited_cancelled"`
}

type InvoiceLine struct {
	documentline.Line

	OrderLineID    *int64 `json:"order_line_id" db:"order_line_id"`
	CreditedLineID *int64 `json:"credited_line_id" db:"credited_line_id"`
	Returned       bool   `json:"returned" db:"returned"`
}

type Summary struct {
	ID           int64        `json:"id" db:"id"`
	OrderID      *int64       `json:"order_id" db:"order_id"`
	OrderNumber  *int64       `json:"order_number" db:"order_number"`
	OrderYear    *int64       `json:"order_year" db:"order_year"`
	CustomerID   int64        `json:"customer_id" db:"customer_id"`
	CustomerName string       `json:"customer_name" db:"customer_name"`
	Date         string       `json:"date" db:"invoice_date" format:"date"`
	DueDate      *string      `json:"due_date" db:"due_date" format:"date"`
	Status       Status       `json:"status" db:"status" enum:"cancelled,draft,issued"`
	GrossCents   amount.Money `json:"gross_cents" db:"gross_cents"`
	Number       *int64       `json:"number" db:"number"`
	Year         *int64       `json:"year" db:"year"`
	OwedCents    amount.Money `json:"owed_cents" db:"owed_cents"`

	PaymentStatus *PaymentStatus `json:"payment_status" db:"payment_status"`

	Kind Kind `json:"kind" db:"kind" enum:"invoice,credit_note"`

	NumberMark string `json:"number_mark" db:"number_mark"`
	Imported   bool   `json:"imported" db:"imported"`
}

type Filter struct {
	Search     string
	CustomerID int64
	OrderID    int64
	Status     Status
	From       string
	To         string
	Sort       Sort
	Direction  httpapi.Direction
	Paging     httpapi.Paging

	PaymentStatus PaymentStatus
	Kind          Kind
}

type Page struct {
	Items      []Summary    `db:"-"`
	Total      int64        `db:"total"`
	GrossCents amount.Money `db:"gross_cents"`
	OwedCents  amount.Money `db:"owed_cents"`
}

type listQuery struct {
	Search     string            `db:"search"`
	CustomerID int64             `db:"customer_id"`
	OrderID    int64             `db:"order_id"`
	Status     Status            `db:"status"`
	From       string            `db:"from_date"`
	To         string            `db:"to_date"`
	Sort       Sort              `db:"sort"`
	Direction  httpapi.Direction `db:"direction"`
	Limit      int               `db:"limit"`
	Offset     int               `db:"offset"`

	PaymentStatus PaymentStatus `db:"payment_status"`
	Today         string        `db:"today"`
	Kind          Kind          `db:"kind"`
}

type recordKey struct {
	ID    int64  `db:"id"`
	Today string `db:"today"`
}

func (s *Service) List(ctx context.Context, filter Filter) (Page, error) {
	today, err := s.today()
	if err != nil {
		return Page{}, err
	}
	from, to := documentline.DateRange(filter.From, filter.To)
	bound := listQuery{
		Search:     filter.Search,
		CustomerID: filter.CustomerID,
		OrderID:    filter.OrderID,
		Status:     filter.Status,
		From:       from,
		To:         to,
		Sort:       filter.Sort,
		Direction:  filter.Direction,
		Limit:      filter.Paging.Limit(),
		Offset:     filter.Paging.Offset(),

		PaymentStatus: filter.PaymentStatus,
		Today:         today,
		Kind:          filter.Kind,
	}
	query, args, err := s.db.BindNamed(countInvoices, bound)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind invoice count")
	}
	page := Page{Items: []Summary{}}
	planned := append([]any{pgx.QueryExecModeCacheDescribe}, args...)
	if err := s.db.GetContext(ctx, &page, query, planned...); err != nil {
		return Page{}, apperr.Wrap(err, "count invoices")
	}
	query, args, err = s.db.BindNamed(selectInvoices, bound)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind invoices")
	}
	planned = append([]any{pgx.QueryExecModeCacheDescribe}, args...)
	if err := s.db.SelectContext(ctx, &page.Items, query, planned...); err != nil {
		return Page{}, apperr.Wrap(err, "read invoices")
	}
	return page, nil
}

func (s *Service) Get(ctx context.Context, id int64) (Invoice, error) {
	today, err := s.today()
	if err != nil {
		return Invoice{}, err
	}
	found, err := readRecord(ctx, s.db, recordKey{ID: id, Today: today})
	if err != nil {
		return Invoice{}, err
	}
	found.Payments, err = readPayments(ctx, s.db, id)
	if err != nil {
		return Invoice{}, err
	}
	found.CreditNotes, err = readCreditNotes(ctx, s.db, id)
	if err != nil {
		return Invoice{}, err
	}
	found.CreditUses, err = readCreditUses(ctx, s.db, id)
	if err != nil {
		return Invoice{}, err
	}
	var shown Invoice
	if found.IssuedAt != nil {
		shown, err = fromDocument(found)
	} else {
		shown, err = s.fromDraft(ctx, found)
	}
	if err != nil {
		return Invoice{}, err
	}
	shown.CancelBlock = cancelBlock(shown)
	creditable, err := s.canCredit(ctx, shown)
	if err != nil {
		return Invoice{}, err
	}
	shown.Actions = actions(shown, creditable, found.CreditedCancelled)
	return shown, nil
}

func (s *Service) canCredit(ctx context.Context, shown Invoice) (bool, error) {
	if shown.Status != StatusIssued || shown.Kind != KindInvoice {
		return false, nil
	}
	_, source, err := s.viewCredited(ctx, shown.ID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(source.lines, func(line creditedLine) bool {
		return line.proposal() != nil
	}), nil
}

func (s *Service) fromDraft(ctx context.Context, found record) (Invoice, error) {
	lines, totals, err := readLines(ctx, s.db, found.ID)
	if err != nil {
		return Invoice{}, err
	}
	if found.CreditedInvoiceID != nil {
		credited, source, err := s.viewCredited(ctx, *found.CreditedInvoiceID)
		if err != nil {
			return Invoice{}, err
		}
		if credited.Status == StatusIssued {
			totals = source.limitVAT(totals)
		}
	}
	found.Lines, found.Totals, found.GrossCents = lines, &totals, totals.GrossCents
	if found.Kind == KindCreditNote {
		found.GrossCents = -totals.GrossCents
	}
	return found.Invoice, nil
}

func usedElsewhere(note Invoice) bool {
	var credited int64
	if note.CreditedInvoice != nil {
		credited = note.CreditedInvoice.ID
	}
	return slices.ContainsFunc(note.CreditUses, func(use CreditUse) bool {
		return use.ReversedAt == nil && (use.InvoiceID == nil || *use.InvoiceID != credited)
	})
}

func cancelBlock(shown Invoice) *CancelBlock {
	if shown.Status != StatusIssued {
		return nil
	}
	if shown.Kind == KindCreditNote {
		if usedElsewhere(shown) {
			return new(CancelBlockCreditUsed)
		}
		return nil
	}
	credited := slices.ContainsFunc(shown.CreditNotes, func(note CreditNoteSummary) bool {
		return note.Status == StatusIssued
	})
	switch {
	case credited:
		return new(CancelBlockCreditNotes)
	case shown.CreditedCents > 0:
		return new(CancelBlockCredits)
	case shown.PaidCents > 0:
		return new(CancelBlockPayments)
	}
	return nil
}

func fromDocument(found record) (Invoice, error) {
	var shown document
	if err := json.Unmarshal(found.Document, &shown); err != nil {
		return Invoice{}, apperr.Wrap(err, "decode invoice document")
	}
	issued := found.Invoice
	*issued.IssuedAt = issued.IssuedAt.UTC()
	if issued.CancelledAt != nil {
		*issued.CancelledAt = issued.CancelledAt.UTC()
	}
	issued.Company, issued.Customer = shown.Company, &shown.Customer
	issued.CustomerName = shown.Customer.Name
	issued.OrderNumber, issued.OrderYear = shown.OrderNumber, shown.OrderYear
	issued.Lines, issued.Totals = shown.Lines, shown.Totals
	issued.CreditedInvoice = shown.CreditedInvoice
	return issued, nil
}

func readRecord(ctx context.Context, queryer sqlx.QueryerContext, key recordKey) (record, error) {
	query, args, err := sqlx.BindNamed(sqlx.DOLLAR, selectInvoice, key)
	if err != nil {
		return record{}, apperr.Wrap(err, "bind invoice")
	}
	var found record
	err = sqlx.GetContext(ctx, queryer, &found, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return record{}, apperr.New(apperr.ErrNotFound, "no such invoice")
	}
	if err != nil {
		return record{}, apperr.Wrap(err, "read invoice")
	}
	if found.CreditedInvoiceID != nil {
		found.CreditedInvoice = &CreditedInvoice{
			ID:     *found.CreditedInvoiceID,
			Number: *found.CreditedNumber,
			Year:   *found.CreditedYear,
			Date:   *found.CreditedDate,

			NumberMark: *found.CreditedNumberMark,
		}
	}
	return found, nil
}

func readLines(ctx context.Context, queryer sqlx.QueryerContext, id int64) ([]InvoiceLine, pricing.DocumentTotals, error) {
	query, args, err := sqlx.BindNamed(sqlx.DOLLAR, selectLines, header{ID: id})
	if err != nil {
		return nil, pricing.DocumentTotals{}, apperr.Wrap(err, "bind invoice lines")
	}
	found := []InvoiceLine{}
	if err := sqlx.SelectContext(ctx, queryer, &found, query, args...); err != nil {
		return nil, pricing.DocumentTotals{}, apperr.Wrap(err, "read invoice lines")
	}
	lines := make([]*documentline.Line, 0, len(found))
	for index := range found {
		lines = append(lines, &found[index].Line)
	}
	totals, err := documentline.Totals(lines)
	if err != nil {
		return nil, pricing.DocumentTotals{}, err
	}
	return found, totals, nil
}
