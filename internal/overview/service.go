package overview

import (
	"context"
	"time"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/cashreceipt"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
)

const (
	shownMonths = 12
	listedItems = 5
	monthLayout = "2006-01"
)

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
	From           string       `json:"from" format:"date"`
	To             string       `json:"to" format:"date"`
	InvoicedCents  amount.Money `json:"invoiced_cents"`
	ReceiptsCents  amount.Money `json:"receipts_cents"`
	CollectedCents amount.Money `json:"collected_cents"`
	OwedCents      amount.Money `json:"owed_cents"`
}

type OverviewMonth struct {
	Month          string       `json:"month" pattern:"^[0-9]{4}-[0-9]{2}$"`
	InvoicedCents  amount.Money `json:"invoiced_cents"`
	ReceiptsCents  amount.Money `json:"receipts_cents"`
	CollectedCents amount.Money `json:"collected_cents"`
}

type OverviewSetup struct {
	Company   bool `json:"company"`
	Customers bool `json:"customers"`
	Products  bool `json:"products"`
	Orders    bool `json:"orders"`
	Invoices  bool `json:"invoices"`
	Figures   bool `json:"figures"`
}

type Service struct {
	invoices  *invoice.Service
	orders    *order.Service
	stocks    *stock.Service
	receipts  *cashreceipt.Service
	companies *company.Service
	customers *customer.Service
	products  *product.Service
}

func NewService(invoices *invoice.Service, orders *order.Service, stocks *stock.Service,
	receipts *cashreceipt.Service, companies *company.Service, customers *customer.Service,
	products *product.Service,
) *Service {
	return &Service{
		invoices: invoices, orders: orders, stocks: stocks, receipts: receipts,
		companies: companies, customers: customers, products: products,
	}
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
	found.Setup, err = s.readSetup(ctx)
	if err != nil {
		return Overview{}, err
	}
	found.Overdue = invoice.ToInvoicePage(overdue)
	found.OverdueCents = overdue.OwedCents
	found.ToInvoice = order.ToOrderPage(waiting)
	found.BelowMinimum = stock.ToStockLevelPage(low)
	return found, nil
}

func (s *Service) readFigures(ctx context.Context, today time.Time, found *Overview) error {
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	year := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	oldest := month.AddDate(0, 1-shownMonths, 0)
	found.Month = OverviewPeriod{
		From: month.Format(time.DateOnly), To: month.AddDate(0, 1, -1).Format(time.DateOnly),
	}
	found.Year = OverviewPeriod{
		From: year.Format(time.DateOnly), To: year.AddDate(1, 0, -1).Format(time.DateOnly),
	}
	invoiced, err := s.invoices.MonthlySums(ctx, oldest.Format(time.DateOnly), found.Year.To)
	if err != nil {
		return err
	}
	taken, err := s.receipts.MonthlyTotals(ctx, oldest.Format(time.DateOnly), found.Year.To)
	if err != nil {
		return err
	}
	sums := make(map[string]invoice.MonthlySum, len(invoiced))
	for _, sum := range invoiced {
		sums[sum.FirstDay] = sum
	}
	receipts := make(map[string]amount.Money, len(taken))
	for _, total := range taken {
		receipts[total.FirstDay] = total.GrossCents
	}
	found.Months = make([]OverviewMonth, 0, shownMonths)
	for day := oldest; day.Format(time.DateOnly) <= found.Year.To; day = day.AddDate(0, 1, 0) {
		first := day.Format(time.DateOnly)
		sum := sums[first]
		if !day.After(month) {
			found.Months = append(found.Months, OverviewMonth{
				Month:          day.Format(monthLayout),
				InvoicedCents:  sum.InvoicedCents,
				ReceiptsCents:  receipts[first],
				CollectedCents: sum.CollectedCents,
			})
		}
		if day.Equal(month) {
			found.Month.InvoicedCents = sum.InvoicedCents
			found.Month.ReceiptsCents = receipts[first]
			found.Month.CollectedCents = sum.CollectedCents
			found.Month.OwedCents = sum.OwedCents
		}
		if day.Year() == today.Year() {
			found.Year.InvoicedCents += sum.InvoicedCents
			found.Year.ReceiptsCents += receipts[first]
			found.Year.CollectedCents += sum.CollectedCents
			found.Year.OwedCents += sum.OwedCents
		}
	}
	return nil
}

func (s *Service) readSetup(ctx context.Context) (OverviewSetup, error) {
	seller, err := s.companies.Get(ctx)
	if err != nil {
		return OverviewSetup{}, err
	}
	setup := OverviewSetup{Company: len(seller.MissingForInvoice()) == 0}
	setup.Customers, err = s.customers.Exists(ctx)
	if err != nil {
		return OverviewSetup{}, err
	}
	setup.Products, err = s.products.Exists(ctx)
	if err != nil {
		return OverviewSetup{}, err
	}
	setup.Orders, err = s.orders.Exists(ctx)
	if err != nil {
		return OverviewSetup{}, err
	}
	invoices, err := s.invoices.Presence(ctx)
	if err != nil {
		return OverviewSetup{}, err
	}
	taken, err := s.receipts.HasActive(ctx)
	if err != nil {
		return OverviewSetup{}, err
	}
	setup.Invoices, setup.Figures = invoices.Recorded, invoices.Counted || taken
	return setup, nil
}
