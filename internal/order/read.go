package order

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
	selectAny    = "SELECT EXISTS (SELECT 1 FROM orders)"
	orderColumns = `o.id, o.number, o.year, o.customer_id, c.name AS customer_name,
			to_char(o.order_date, 'YYYY-MM-DD') AS order_date,
			to_char(o.expected_delivery_date, 'YYYY-MM-DD') AS expected_delivery_date,
			s.status`
	selectOrder = "SELECT " + orderColumns + `, o.notes, o.version,
			EXISTS (SELECT 1 FROM counted_invoices AS i WHERE i.order_id = o.id) AS has_invoices
		FROM orders AS o
		JOIN customers AS c ON c.id = o.customer_id
		JOIN order_statuses AS s ON s.order_id = o.id
		WHERE o.id = :id`
	selectLines = `SELECT l.id, l.product_id, coalesce(p.code, '') AS product_code, l.description, l.quantity,
			l.unit, l.net_unit_price,
			r.id AS "vat_rate.id", r.percentage AS "vat_rate.percentage", r.description AS "vat_rate.description",
			r.exemption_reason AS "vat_rate.exemption_reason", r.archived_at IS NOT NULL AS "vat_rate.archived",
			r.version AS "vat_rate.version", coalesce(q.quantity, 0) AS invoiced_quantity,
			l.quantity - coalesce(q.quantity, 0) AS remaining_quantity
		FROM order_lines AS l
		JOIN vat_rates AS r ON r.id = l.vat_rate_id
		LEFT JOIN products AS p ON p.id = l.product_id
		LEFT JOIN invoiced_quantities AS q ON q.order_line_id = l.id
		WHERE l.order_id = :id
		ORDER BY l.position`

	listedOrders = ` FROM orders AS o
		JOIN customers AS c ON c.id = o.customer_id
		JOIN order_statuses AS s ON s.order_id = o.id
		WHERE (CAST(:customer_id AS bigint) = 0 OR o.customer_id = :customer_id)
			AND (:status = 'all' OR s.status = :status
				OR (:status = 'to_invoice' AND s.status IN ('open', 'partly_invoiced')))
			AND o.order_date BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
			AND (:search = '' OR
				contains_all_words(concat_ws(' ', o.number, concat(o.number, '/', o.year), c.name, o.notes), :search))`
	countOrders  = "SELECT count(*)" + listedOrders
	selectOrders = "SELECT " + orderColumns + ", o.gross_cents" + listedOrders + `
		ORDER BY
			CASE WHEN :sort = 'date' AND :direction = 'asc' THEN o.order_date END ASC,
			CASE WHEN :sort = 'date' AND :direction = 'desc' THEN o.order_date END DESC,
			CASE WHEN :sort = 'number' AND :direction = 'asc' THEN o.year END ASC,
			CASE WHEN :sort = 'number' AND :direction = 'desc' THEN o.year END DESC,
			CASE WHEN :sort = 'number' AND :direction = 'asc' THEN o.number END ASC,
			CASE WHEN :sort = 'number' AND :direction = 'desc' THEN o.number END DESC,
			CASE WHEN :sort = 'customer' AND :direction = 'asc' THEN c.name END COLLATE italian ASC,
			CASE WHEN :sort = 'customer' AND :direction = 'desc' THEN c.name END COLLATE italian DESC,
			CASE WHEN :sort = 'gross' AND :direction = 'asc' THEN o.gross_cents END ASC,
			CASE WHEN :sort = 'gross' AND :direction = 'desc' THEN o.gross_cents END DESC,
			CASE WHEN :direction = 'asc' THEN o.id END ASC,
			CASE WHEN :direction = 'desc' THEN o.id END DESC
		LIMIT :limit OFFSET :offset`
)

type Status string

const (
	StatusAll            Status = "all"
	StatusCancelled      Status = "cancelled"
	StatusClosed         Status = "closed"
	StatusInvoiced       Status = "invoiced"
	StatusOpen           Status = "open"
	StatusPartlyInvoiced Status = "partly_invoiced"
	StatusToInvoice      Status = "to_invoice"
)

type Sort string

const (
	SortCustomer Sort = "customer"
	SortDate     Sort = "date"
	SortGross    Sort = "gross"
	SortNumber   Sort = "number"
)

type Order struct {
	ID                   int64                  `json:"id" db:"id"`
	Number               int64                  `json:"number" db:"number"`
	Year                 int64                  `json:"year" db:"year"`
	CustomerID           int64                  `json:"customer_id" db:"customer_id"`
	CustomerName         string                 `json:"customer_name" db:"customer_name"`
	Date                 string                 `json:"date" db:"order_date" format:"date"`
	ExpectedDeliveryDate *string                `json:"expected_delivery_date" db:"expected_delivery_date" format:"date"`
	Notes                string                 `json:"notes" db:"notes"`
	Status               Status                 `json:"status" db:"status" enum:"cancelled,closed,invoiced,open,partly_invoiced"`
	Lines                []OrderLine            `json:"lines" db:"-" nullable:"false"`
	Totals               pricing.DocumentTotals `json:"totals" db:"-"`
	Version              int64                  `json:"version" db:"version"`
	Actions              []Action               `json:"actions" db:"-" nullable:"false" enum:"cancel,close,edit,invoice,reopen"`
}

type record struct {
	Order

	HasInvoices bool `db:"has_invoices"`
}

type OrderLine struct {
	documentline.Line

	InvoicedQuantity  amount.Quantity `json:"invoiced_quantity" db:"invoiced_quantity"`
	RemainingQuantity amount.Quantity `json:"remaining_quantity" db:"remaining_quantity"`
}

type Summary struct {
	ID                   int64        `json:"id" db:"id"`
	Number               int64        `json:"number" db:"number"`
	Year                 int64        `json:"year" db:"year"`
	CustomerID           int64        `json:"customer_id" db:"customer_id"`
	CustomerName         string       `json:"customer_name" db:"customer_name"`
	Date                 string       `json:"date" db:"order_date" format:"date"`
	ExpectedDeliveryDate *string      `json:"expected_delivery_date" db:"expected_delivery_date" format:"date"`
	Status               Status       `json:"status" db:"status" enum:"cancelled,closed,invoiced,open,partly_invoiced"`
	GrossCents           amount.Money `json:"gross_cents" db:"gross_cents"`
}

type Filter struct {
	Search     string
	CustomerID int64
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
	Status     Status            `db:"status"`
	From       string            `db:"from_date"`
	To         string            `db:"to_date"`
	Sort       Sort              `db:"sort"`
	Direction  httpapi.Direction `db:"direction"`
	Limit      int               `db:"limit"`
	Offset     int               `db:"offset"`
}

func (s *Service) List(ctx context.Context, filter Filter) (Page, error) {
	from, to := documentline.DateRange(filter.From, filter.To)
	bound := listQuery{
		Search:     filter.Search,
		CustomerID: filter.CustomerID,
		Status:     filter.Status,
		From:       from,
		To:         to,
		Sort:       filter.Sort,
		Direction:  filter.Direction,
		Limit:      filter.Paging.Limit(),
		Offset:     filter.Paging.Offset(),
	}
	query, args, err := s.db.BindNamed(countOrders, bound)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind order count")
	}
	page := Page{Items: []Summary{}}
	if err := s.db.GetContext(ctx, &page.Total, query, args...); err != nil {
		return Page{}, apperr.Wrap(err, "count orders")
	}
	query, args, err = s.db.BindNamed(selectOrders, bound)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind orders")
	}
	if err := s.db.SelectContext(ctx, &page.Items, query, args...); err != nil {
		return Page{}, apperr.Wrap(err, "read orders")
	}
	return page, nil
}

func (s *Service) Exists(ctx context.Context) (bool, error) {
	var found bool
	if err := s.db.GetContext(ctx, &found, selectAny); err != nil {
		return false, apperr.Wrap(err, "look up orders")
	}
	return found, nil
}

func (s *Service) Get(ctx context.Context, id int64) (Order, error) {
	query, args, err := s.db.BindNamed(selectOrder, header{ID: id})
	if err != nil {
		return Order{}, apperr.Wrap(err, "bind order")
	}
	var found record
	err = s.db.GetContext(ctx, &found, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return Order{}, apperr.New(apperr.ErrNotFound, "no such order")
	}
	if err != nil {
		return Order{}, apperr.Wrap(err, "read order")
	}
	query, args, err = s.db.BindNamed(selectLines, header{ID: id})
	if err != nil {
		return Order{}, apperr.Wrap(err, "bind order lines")
	}
	found.Lines = []OrderLine{}
	if err := s.db.SelectContext(ctx, &found.Lines, query, args...); err != nil {
		return Order{}, apperr.Wrap(err, "read order lines")
	}

	lines := make([]*documentline.Line, 0, len(found.Lines))
	for index := range found.Lines {
		lines = append(lines, &found.Lines[index].Line)
	}
	found.Totals, err = documentline.Totals(lines)
	if err != nil {
		return Order{}, err
	}
	found.Actions = actions(found.Status, found.HasInvoices)
	return found.Order, nil
}
