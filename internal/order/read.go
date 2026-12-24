package order

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	beforeEveryOrder = "1999-12-31"
	afterEveryOrder  = "9999-12-31"
)

const (
	orderColumns = `o.id, o.number, o.year, o.customer_id, c.name AS customer_name,
			to_char(o.order_date, 'YYYY-MM-DD') AS order_date,
			to_char(o.expected_delivery_date, 'YYYY-MM-DD') AS expected_delivery_date,
			CASE WHEN o.cancelled_at IS NULL THEN 'open' ELSE 'cancelled' END AS status`
	selectOrder = "SELECT " + orderColumns + `, o.notes, o.version
		FROM orders AS o
		JOIN customers AS c ON c.id = o.customer_id
		WHERE o.id = :id`
	selectLines = `SELECT l.id, l.product_id, coalesce(p.code, '') AS product_code, l.description, l.quantity,
			l.unit, l.net_unit_price,
			r.id AS "vat_rate.id", r.percentage AS "vat_rate.percentage", r.description AS "vat_rate.description",
			r.exemption_reason AS "vat_rate.exemption_reason", r.archived_at IS NOT NULL AS "vat_rate.archived",
			r.version AS "vat_rate.version"
		FROM order_lines AS l
		JOIN vat_rates AS r ON r.id = l.vat_rate_id
		LEFT JOIN products AS p ON p.id = l.product_id
		WHERE l.order_id = :id
		ORDER BY l.position`

	listedOrders = ` FROM orders AS o
		JOIN customers AS c ON c.id = o.customer_id
		WHERE (CAST(:customer_id AS bigint) = 0 OR o.customer_id = :customer_id)
			AND (:status = 'all' OR (o.cancelled_at IS NOT NULL) = (:status = 'cancelled'))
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
	StatusAll       Status = "all"
	StatusCancelled Status = "cancelled"
	StatusOpen      Status = "open"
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
	Status               Status                 `json:"status" db:"status" enum:"cancelled,open"`
	Lines                []OrderLine            `json:"lines" db:"-" nullable:"false"`
	Totals               pricing.DocumentTotals `json:"totals" db:"-"`
	Version              int64                  `json:"version" db:"version"`
}

type OrderLine struct {
	ID           int64            `json:"id" db:"id"`
	ProductID    *int64           `json:"product_id" db:"product_id"`
	ProductCode  string           `json:"product_code" db:"product_code"`
	Description  string           `json:"description" db:"description"`
	Quantity     amount.Quantity  `json:"quantity" db:"quantity"`
	Unit         string           `json:"unit" db:"unit"`
	NetUnitPrice amount.UnitPrice `json:"net_unit_price" db:"net_unit_price"`
	VatRate      vatrate.VatRate  `json:"vat_rate" db:"vat_rate"`
	NetCents     amount.Money     `json:"net_cents" db:"-"`
}

type Summary struct {
	ID                   int64        `json:"id" db:"id"`
	Number               int64        `json:"number" db:"number"`
	Year                 int64        `json:"year" db:"year"`
	CustomerID           int64        `json:"customer_id" db:"customer_id"`
	CustomerName         string       `json:"customer_name" db:"customer_name"`
	Date                 string       `json:"date" db:"order_date" format:"date"`
	ExpectedDeliveryDate *string      `json:"expected_delivery_date" db:"expected_delivery_date" format:"date"`
	Status               Status       `json:"status" db:"status" enum:"cancelled,open"`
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
	bound := listQuery{
		Search:     filter.Search,
		CustomerID: filter.CustomerID,
		Status:     filter.Status,
		From:       beforeEveryOrder,
		To:         afterEveryOrder,
		Sort:       filter.Sort,
		Direction:  filter.Direction,
		Limit:      filter.Paging.Limit(),
		Offset:     filter.Paging.Offset(),
	}
	if filter.From != "" {
		bound.From = max(filter.From, beforeEveryOrder)
	}
	if filter.To != "" {
		bound.To = max(filter.To, beforeEveryOrder)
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

func (s *Service) Get(ctx context.Context, id int64) (Order, error) {
	query, args, err := s.db.BindNamed(selectOrder, header{ID: id})
	if err != nil {
		return Order{}, apperr.Wrap(err, "bind order")
	}
	var found Order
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

	priced := make([]pricing.Line, 0, len(found.Lines))
	for _, line := range found.Lines {
		priced = append(priced, pricing.Line{Quantity: line.Quantity, UnitPrice: line.NetUnitPrice, VatRate: line.VatRate})
	}
	calculation, err := pricing.Calculate(priced)
	if err != nil {
		return Order{}, apperr.New(apperr.ErrInternal, "stored order amounts too large")
	}
	for index := range found.Lines {
		found.Lines[index].NetCents = calculation.LineNetCents[index]
	}
	found.Totals = calculation.Totals
	return found, nil
}
