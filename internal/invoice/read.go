package invoice

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
)

const (
	beforeEveryInvoice = "1999-12-31"
	afterEveryInvoice  = "9999-12-31"
)

const (
	invoiceColumns = `i.id, i.order_id, o.number AS order_number, o.year AS order_year, i.customer_id,
			c.name AS customer_name, to_char(i.invoice_date, 'YYYY-MM-DD') AS invoice_date,
			to_char(i.due_date, 'YYYY-MM-DD') AS due_date, 'draft' AS status`
	invoiceTables = ` FROM invoices AS i
		JOIN customers AS c ON c.id = i.customer_id
		LEFT JOIN orders AS o ON o.id = i.order_id`
	selectInvoice = "SELECT " + invoiceColumns + ", i.notes, i.version" + invoiceTables + `
		WHERE i.id = :id`
	selectLines = `SELECT l.id, l.order_line_id, l.product_id, coalesce(p.code, '') AS product_code,
			l.description, l.quantity, l.unit, l.net_unit_price,
			r.id AS "vat_rate.id", r.percentage AS "vat_rate.percentage", r.description AS "vat_rate.description",
			r.exemption_reason AS "vat_rate.exemption_reason", r.archived_at IS NOT NULL AS "vat_rate.archived",
			r.version AS "vat_rate.version"
		FROM invoice_lines AS l
		JOIN vat_rates AS r ON r.id = l.vat_rate_id
		LEFT JOIN products AS p ON p.id = l.product_id
		WHERE l.invoice_id = :id
		ORDER BY l.position`

	listedInvoices = invoiceTables + `
		WHERE (CAST(:customer_id AS bigint) = 0 OR i.customer_id = :customer_id)
			AND (CAST(:order_id AS bigint) = 0 OR i.order_id = :order_id)
			AND (:status = 'all' OR :status = 'draft')
			AND i.invoice_date BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
			AND (:search = '' OR
				contains_all_words(concat_ws(' ', c.name, i.notes, o.number || '/' || o.year), :search))`
	countInvoices  = "SELECT count(*)" + listedInvoices
	selectInvoices = "SELECT " + invoiceColumns + ", i.gross_cents" + listedInvoices + `
		ORDER BY
			CASE WHEN :sort = 'date' AND :direction = 'asc' THEN i.invoice_date END ASC,
			CASE WHEN :sort = 'date' AND :direction = 'desc' THEN i.invoice_date END DESC,
			CASE WHEN :sort = 'due_date' AND :direction = 'asc' THEN i.due_date END ASC,
			CASE WHEN :sort = 'due_date' AND :direction = 'desc' THEN i.due_date END DESC,
			CASE WHEN :sort = 'customer' AND :direction = 'asc' THEN c.name END COLLATE italian ASC,
			CASE WHEN :sort = 'customer' AND :direction = 'desc' THEN c.name END COLLATE italian DESC,
			CASE WHEN :sort = 'gross' AND :direction = 'asc' THEN i.gross_cents END ASC,
			CASE WHEN :sort = 'gross' AND :direction = 'desc' THEN i.gross_cents END DESC,
			CASE WHEN :direction = 'asc' THEN i.id END ASC,
			CASE WHEN :direction = 'desc' THEN i.id END DESC
		LIMIT :limit OFFSET :offset`
)

type Status string

const (
	StatusAll   Status = "all"
	StatusDraft Status = "draft"
)

type Sort string

const (
	SortCustomer Sort = "customer"
	SortDate     Sort = "date"
	SortDueDate  Sort = "due_date"
	SortGross    Sort = "gross"
)

type Invoice struct {
	ID           int64                  `json:"id" db:"id"`
	OrderID      *int64                 `json:"order_id" db:"order_id"`
	OrderNumber  *int64                 `json:"order_number" db:"order_number"`
	OrderYear    *int64                 `json:"order_year" db:"order_year"`
	CustomerID   int64                  `json:"customer_id" db:"customer_id"`
	CustomerName string                 `json:"customer_name" db:"customer_name"`
	Date         string                 `json:"date" db:"invoice_date" format:"date"`
	DueDate      string                 `json:"due_date" db:"due_date" format:"date"`
	Status       Status                 `json:"status" db:"status" enum:"draft"`
	Notes        string                 `json:"notes" db:"notes"`
	Lines        []InvoiceLine          `json:"lines" db:"-" nullable:"false"`
	Totals       pricing.DocumentTotals `json:"totals" db:"-"`
	Version      int64                  `json:"version" db:"version"`
}

type InvoiceLine struct {
	documentline.Line

	OrderLineID *int64 `json:"order_line_id" db:"order_line_id"`
}

type Summary struct {
	ID           int64        `json:"id" db:"id"`
	OrderID      *int64       `json:"order_id" db:"order_id"`
	OrderNumber  *int64       `json:"order_number" db:"order_number"`
	OrderYear    *int64       `json:"order_year" db:"order_year"`
	CustomerID   int64        `json:"customer_id" db:"customer_id"`
	CustomerName string       `json:"customer_name" db:"customer_name"`
	Date         string       `json:"date" db:"invoice_date" format:"date"`
	DueDate      string       `json:"due_date" db:"due_date" format:"date"`
	Status       Status       `json:"status" db:"status" enum:"draft"`
	GrossCents   amount.Money `json:"gross_cents" db:"gross_cents"`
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
}

type Page struct {
	Items []Summary
	Total int64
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
}

func (s *Service) List(ctx context.Context, filter Filter) (Page, error) {
	bound := listQuery{
		Search:     filter.Search,
		CustomerID: filter.CustomerID,
		OrderID:    filter.OrderID,
		Status:     filter.Status,
		From:       beforeEveryInvoice,
		To:         afterEveryInvoice,
		Sort:       filter.Sort,
		Direction:  filter.Direction,
		Limit:      filter.Paging.Limit(),
		Offset:     filter.Paging.Offset(),
	}
	if filter.From != "" {
		bound.From = max(filter.From, beforeEveryInvoice)
	}
	if filter.To != "" {
		bound.To = max(filter.To, beforeEveryInvoice)
	}
	query, args, err := s.db.BindNamed(countInvoices, bound)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind invoice count")
	}
	page := Page{Items: []Summary{}}
	if err := s.db.GetContext(ctx, &page.Total, query, args...); err != nil {
		return Page{}, apperr.Wrap(err, "count invoices")
	}
	query, args, err = s.db.BindNamed(selectInvoices, bound)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind invoices")
	}
	if err := s.db.SelectContext(ctx, &page.Items, query, args...); err != nil {
		return Page{}, apperr.Wrap(err, "read invoices")
	}
	return page, nil
}

func (s *Service) Get(ctx context.Context, id int64) (Invoice, error) {
	query, args, err := s.db.BindNamed(selectInvoice, header{ID: id})
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "bind invoice")
	}
	var found Invoice
	err = s.db.GetContext(ctx, &found, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return Invoice{}, apperr.New(apperr.ErrNotFound, "no such invoice")
	}
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "read invoice")
	}
	query, args, err = s.db.BindNamed(selectLines, header{ID: id})
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "bind invoice lines")
	}
	found.Lines = []InvoiceLine{}
	if err := s.db.SelectContext(ctx, &found.Lines, query, args...); err != nil {
		return Invoice{}, apperr.Wrap(err, "read invoice lines")
	}
	lines := make([]*documentline.Line, 0, len(found.Lines))
	for index := range found.Lines {
		lines = append(lines, &found.Lines[index].Line)
	}
	found.Totals, err = documentline.Totals(lines)
	if err != nil {
		return Invoice{}, err
	}
	return found, nil
}
