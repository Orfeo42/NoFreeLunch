package overview

import (
	"context"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
)

const (
	shownMonths = 12
	listedItems = 5
	yearLayout  = "2006"
)

const (
	selectMonths = `SELECT to_char(m.first_day, 'YYYY-MM') AS month,
			CAST(coalesce(i.invoiced_cents, 0) AS bigint) AS invoiced_cents,
			CAST(coalesce(r.receipts_cents, 0) AS bigint) AS receipts_cents,
			CAST(coalesce(p.collected_cents, 0) AS bigint) AS collected_cents,
			CAST(coalesce(i.owed_cents, 0) AS bigint) AS owed_cents
		FROM generate_series(CAST(:from_date AS timestamp), CAST(:to_date AS timestamp), interval '1 month')
			AS m(first_day)
		LEFT JOIN (
			SELECT date_trunc('month', CAST(v.invoice_date AS timestamp)) AS first_day,
				sum(v.gross_cents) AS invoiced_cents, sum(b.owed_cents) AS owed_cents
			FROM invoices AS v
			JOIN invoice_balances AS b ON b.invoice_id = v.id
			WHERE v.invoice_date BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
			GROUP BY 1
		) AS i ON i.first_day = m.first_day
		LEFT JOIN (
			SELECT date_trunc('month', CAST(paid_on AS timestamp)) AS first_day, sum(amount_cents) AS collected_cents
			FROM payments
			WHERE reversed_at IS NULL AND paid_on BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
			GROUP BY 1
		) AS p ON p.first_day = m.first_day
		LEFT JOIN (
			SELECT date_trunc('month', CAST(receipt_date AS timestamp)) AS first_day, sum(gross_cents) AS receipts_cents
			FROM cash_receipts
			WHERE cancelled_at IS NULL AND receipt_date BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
			GROUP BY 1
		) AS r ON r.first_day = m.first_day
		ORDER BY m.first_day`
	selectSetup = `SELECT EXISTS (SELECT 1 FROM company_profile) AS company,
			EXISTS (SELECT 1 FROM customers) AS customers,
			EXISTS (SELECT 1 FROM products) AS products,
			EXISTS (SELECT 1 FROM orders) AS orders,
			EXISTS (SELECT 1 FROM invoices) AS invoices,
			EXISTS (SELECT 1 FROM invoices WHERE issued_at IS NOT NULL AND cancelled_at IS NULL)
				OR EXISTS (SELECT 1 FROM cash_receipts WHERE cancelled_at IS NULL) AS figures`
)

type invoiceSource interface {
	List(ctx context.Context, filter invoice.Filter) (invoice.Page, error)
	OverdueCents(ctx context.Context) (amount.Money, error)
}

type orderSource interface {
	List(ctx context.Context, filter order.Filter) (order.Page, error)
}

type stockSource interface {
	List(ctx context.Context, filter stock.Filter) (stock.LevelPage, error)
	Today() (time.Time, error)
}

type Overview struct {
	Today        string               `json:"today" format:"date"`
	Month        OverviewPeriod       `json:"month"`
	Year         OverviewPeriod       `json:"year"`
	Months       []OverviewMonth      `json:"months" nullable:"false" minItems:"12" maxItems:"12"`
	Overdue      invoice.InvoicePage  `json:"overdue"`
	OverdueCents amount.Money         `json:"overdue_cents"`
	ToInvoice    order.OrderPage      `json:"to_invoice"`
	BelowMinimum stock.StockLevelPage `json:"below_minimum"`
	Setup        OverviewSetup        `json:"setup"`
}

type OverviewPeriod struct {
	InvoicedCents  amount.Money `json:"invoiced_cents"`
	ReceiptsCents  amount.Money `json:"receipts_cents"`
	CollectedCents amount.Money `json:"collected_cents"`
	OwedCents      amount.Money `json:"owed_cents"`
}

type OverviewMonth struct {
	Month          string       `json:"month" db:"month" pattern:"^[0-9]{4}-[0-9]{2}$"`
	InvoicedCents  amount.Money `json:"invoiced_cents" db:"invoiced_cents"`
	ReceiptsCents  amount.Money `json:"receipts_cents" db:"receipts_cents"`
	CollectedCents amount.Money `json:"collected_cents" db:"collected_cents"`
}

type OverviewSetup struct {
	Company   bool `json:"company" db:"company"`
	Customers bool `json:"customers" db:"customers"`
	Products  bool `json:"products" db:"products"`
	Orders    bool `json:"orders" db:"orders"`
	Invoices  bool `json:"invoices" db:"invoices"`
	Figures   bool `json:"figures" db:"figures"`
}

type monthFigures struct {
	OverviewMonth

	OwedCents amount.Money `db:"owed_cents"`
}

type monthRange struct {
	From string `db:"from_date"`
	To   string `db:"to_date"`
}

type Service struct {
	db       *sqlx.DB
	invoices invoiceSource
	orders   orderSource
	stocks   stockSource
}

func NewService(db *sqlx.DB, invoices invoiceSource, orders orderSource, stocks stockSource) *Service {
	return &Service{db: db, invoices: invoices, orders: orders, stocks: stocks}
}

func (s *Service) Get(ctx context.Context) (Overview, error) {
	today, err := s.stocks.Today()
	if err != nil {
		return Overview{}, err
	}
	found := Overview{Today: today.Format(time.DateOnly)}
	if err := s.readFigures(ctx, today, &found); err != nil {
		return Overview{}, err
	}
	first := httpapi.Paging{Page: 1, PageSize: listedItems}
	overdue, err := s.invoices.List(ctx, invoice.Filter{
		Status: invoice.StatusAll, PaymentStatus: invoice.PaymentStatusOverdue,
		Sort: invoice.SortDueDate, Direction: httpapi.Ascending, Paging: first,
	})
	if err != nil {
		return Overview{}, err
	}
	found.OverdueCents, err = s.invoices.OverdueCents(ctx)
	if err != nil {
		return Overview{}, err
	}
	waiting, err := s.orders.List(ctx, order.Filter{
		Status: order.StatusToInvoice, Sort: order.SortDate, Direction: httpapi.Ascending, Paging: first,
	})
	if err != nil {
		return Overview{}, err
	}
	low, err := s.stocks.List(ctx, stock.Filter{
		Status: httpapi.StatusActive, BelowMinimum: true,
		Sort: stock.SortOnHand, Direction: httpapi.Ascending, Paging: first,
	})
	if err != nil {
		return Overview{}, err
	}
	if err := s.db.GetContext(ctx, &found.Setup, selectSetup); err != nil {
		return Overview{}, apperr.Wrap(err, "read overview setup")
	}
	found.Overdue = invoice.ToInvoicePage(overdue)
	found.ToInvoice = order.ToOrderPage(waiting)
	found.BelowMinimum = stock.ToStockLevelPage(low)
	return found, nil
}

func (s *Service) readFigures(ctx context.Context, today time.Time, found *Overview) error {
	bound := monthRange{
		From: time.Date(today.Year(), today.Month()-shownMonths+1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly),
		To:   time.Date(today.Year(), time.December, 31, 0, 0, 0, 0, time.UTC).Format(time.DateOnly),
	}
	query, args, err := s.db.BindNamed(selectMonths, bound)
	if err != nil {
		return apperr.Wrap(err, "bind overview months")
	}
	var rows []monthFigures
	if err := s.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return apperr.Wrap(err, "read overview months")
	}
	found.Months = make([]OverviewMonth, 0, shownMonths)
	year := today.Format(yearLayout)
	for index, row := range rows {
		if index < shownMonths {
			found.Months = append(found.Months, row.OverviewMonth)
		}
		if index == shownMonths-1 {
			found.Month = OverviewPeriod{
				InvoicedCents:  row.InvoicedCents,
				ReceiptsCents:  row.ReceiptsCents,
				CollectedCents: row.CollectedCents,
				OwedCents:      row.OwedCents,
			}
		}
		if strings.HasPrefix(row.Month, year) {
			found.Year.InvoicedCents += row.InvoicedCents
			found.Year.ReceiptsCents += row.ReceiptsCents
			found.Year.CollectedCents += row.CollectedCents
			found.Year.OwedCents += row.OwedCents
		}
	}
	return nil
}
