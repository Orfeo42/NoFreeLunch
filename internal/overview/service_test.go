package overview_test

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/cashreceipt"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/overview"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	today    = "2026-03-10"
	listed   = 5
	truncate = `TRUNCATE payments, cash_receipts, invoice_lines, invoices, order_lines, orders, document_numbers,
		stock_movements, products, customers, company_profile RESTART IDENTITY`

	insertInvoice = `INSERT INTO invoices (customer_id, invoice_date, due_date, gross_cents,
			number, year, issued_at, document, cancelled_at, cancel_reason)
		SELECT 1, :invoice_date, :due_date, :gross_cents,
			CASE WHEN :state <> 'draft' THEN count(*) + 1 END,
			CASE WHEN :state <> 'draft' THEN 2026 END,
			CASE WHEN :state <> 'draft' THEN now() END,
			CASE WHEN :state <> 'draft' THEN CAST('{}' AS jsonb) END,
			CASE WHEN :state = 'cancelled' THEN now() END,
			CASE WHEN :state = 'cancelled' THEN 'wrong' ELSE '' END
		FROM invoices
		RETURNING id`
	insertPayment = `INSERT INTO payments (invoice_id, paid_on, amount_cents, method, reversed_at)
		VALUES (:invoice_id, :paid_on, :amount_cents, 'cash', CASE WHEN :reversed THEN now() END)`
	insertReceipt = `INSERT INTO cash_receipts (receipt_date, gross_cents, method, cancelled_at, cancel_reason)
		VALUES (:receipt_date, :gross_cents, 'cash', CASE WHEN :cancelled THEN now() END,
			CASE WHEN :cancelled THEN 'wrong' ELSE '' END)`
)

const (
	draftState     = "draft"
	issuedState    = "issued"
	cancelledState = "cancelled"
)

type invoiceRow struct {
	Date  string       `db:"invoice_date"`
	Due   string       `db:"due_date"`
	Gross amount.Money `db:"gross_cents"`
	State string       `db:"state"`
}

type paymentRow struct {
	InvoiceID int64        `db:"invoice_id"`
	Date      string       `db:"paid_on"`
	Amount    amount.Money `db:"amount_cents"`
	Reversed  bool         `db:"reversed"`
}

type receiptRow struct {
	Date      string       `db:"receipt_date"`
	Gross     amount.Money `db:"gross_cents"`
	Cancelled bool         `db:"cancelled"`
}

type services struct {
	overview *overview.Service
	invoices *invoice.Service
	orders   *order.Service
	stocks   *stock.Service
}

func clock() time.Time {
	return time.Date(2026, time.March, 9, 23, 30, 0, 0, time.UTC)
}

func wire(db *sqlx.DB, now func() time.Time) services {
	config := settings.NewService(db)
	stocks := stock.NewService(db, config, now)
	invoices := invoice.NewService(db, customer.NewService(db), config, stocks)
	orders := order.NewService(db)
	return services{
		overview: overview.NewService(invoices, orders, stocks, cashreceipt.NewService(db, stocks),
			company.NewService(db, nil), customer.NewService(db), product.NewService(db)),
		invoices: invoices, orders: orders, stocks: stocks,
	}
}

func execute(t *testing.T, db *sqlx.DB, statement string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), statement)
	require.NoError(t, err)
}

func reset(t *testing.T, db *sqlx.DB) services {
	t.Helper()
	execute(t, db, truncate)
	addCustomer(t, db, "Acme Example")
	return wire(db, clock)
}

func addCustomer(t *testing.T, db *sqlx.DB, name string) int64 {
	t.Helper()
	created, err := customer.NewService(db).Create(t.Context(), customer.Details{
		Kind: customer.KindBusiness, Name: name, Address: check.Address{Country: "IT"},
	}, 0)
	require.NoError(t, err)
	return created.ID
}

func addInvoice(t *testing.T, db *sqlx.DB, row invoiceRow) int64 {
	t.Helper()
	query, args, err := db.BindNamed(insertInvoice, row)
	require.NoError(t, err)
	var id int64
	require.NoError(t, db.GetContext(t.Context(), &id, query, args...))
	return id
}

func issued(t *testing.T, db *sqlx.DB, date string, gross amount.Money) int64 {
	t.Helper()
	return addInvoice(t, db, invoiceRow{Date: date, Due: "2026-12-31", Gross: gross, State: issuedState})
}

func addPayment(t *testing.T, db *sqlx.DB, row paymentRow) {
	t.Helper()
	_, err := db.NamedExecContext(t.Context(), insertPayment, row)
	require.NoError(t, err)
}

func addReceipt(t *testing.T, db *sqlx.DB, row receiptRow) {
	t.Helper()
	_, err := db.NamedExecContext(t.Context(), insertReceipt, row)
	require.NoError(t, err)
}

func get(t *testing.T, service *overview.Service) overview.Overview {
	t.Helper()
	found, err := service.Get(t.Context())
	require.NoError(t, err)
	return found
}

func seedFigures(t *testing.T, db *sqlx.DB) services {
	t.Helper()
	wired := reset(t, db)
	february := issued(t, db, "2026-02-28", 1000)
	issued(t, db, "2026-03-01", 200)
	issued(t, db, "2026-03-31", 30)
	issued(t, db, "2026-01-01", 5000)
	older := issued(t, db, "2025-12-31", 7000)
	issued(t, db, "2026-12-31", 9)
	addInvoice(t, db, invoiceRow{Date: "2026-03-05", Due: "2026-03-05", Gross: 100000, State: draftState})
	addInvoice(t, db, invoiceRow{Date: "2026-03-05", Due: "2026-03-05", Gross: 200000, State: cancelledState})
	addPayment(t, db, paymentRow{InvoiceID: february, Date: "2026-03-01", Amount: 400})
	addPayment(t, db, paymentRow{InvoiceID: february, Date: "2026-03-02", Amount: 100, Reversed: true})
	addPayment(t, db, paymentRow{InvoiceID: older, Date: "2025-12-31", Amount: 70})
	addPayment(t, db, paymentRow{InvoiceID: older, Date: "2026-01-01", Amount: 1000})
	addReceipt(t, db, receiptRow{Date: "2026-03-01", Gross: 11})
	addReceipt(t, db, receiptRow{Date: "2026-03-31", Gross: 13})
	addReceipt(t, db, receiptRow{Date: "2025-12-31", Gross: 17})
	addReceipt(t, db, receiptRow{Date: "2026-01-01", Gross: 19})
	addReceipt(t, db, receiptRow{Date: "2026-03-02", Gross: 23, Cancelled: true})
	addReceipt(t, db, receiptRow{Date: "2025-04-01", Gross: 29})
	addReceipt(t, db, receiptRow{Date: "2025-03-31", Gross: 31})
	return wired
}

func sums(t *testing.T, service *invoice.Service, from, to string) (amount.Money, amount.Money) {
	t.Helper()
	page, err := service.List(t.Context(), invoice.Filter{
		Status: invoice.StatusIssued, PaymentStatus: invoice.PaymentStatusAll, From: from, To: to,
		Sort: invoice.SortDate, Direction: httpapi.Ascending, Paging: httpapi.Paging{Page: 1, PageSize: 100},
	})
	require.NoError(t, err)
	var gross, owed amount.Money
	for _, item := range page.Items {
		gross += item.GrossCents
		owed += item.OwedCents
	}
	return gross, owed
}

func TestGetFigures(t *testing.T) {
	db := testdb.New(t)
	wired := seedFigures(t, db)
	found := get(t, wired.overview)

	t.Run("today is the business day", func(t *testing.T) {
		assert.Equal(t, today, found.Today)
	})

	t.Run("month is the complete calendar month", func(t *testing.T) {
		assert.Equal(t, overview.OverviewPeriod{
			From: "2026-03-01", To: "2026-03-31",
			InvoicedCents: 230, ReceiptsCents: 24, CollectedCents: 400, OwedCents: 230,
		}, found.Month)
	})

	t.Run("year is the complete calendar year", func(t *testing.T) {
		assert.Equal(t, overview.OverviewPeriod{
			From: "2026-01-01", To: "2026-12-31",
			InvoicedCents: 6239, ReceiptsCents: 43, CollectedCents: 1400, OwedCents: 5839,
		}, found.Year)
	})

	t.Run("twelve months across the year change, oldest first", func(t *testing.T) {
		assert.Equal(t, []overview.OverviewMonth{
			{Month: "2025-04", ReceiptsCents: 29},
			{Month: "2025-05"},
			{Month: "2025-06"},
			{Month: "2025-07"},
			{Month: "2025-08"},
			{Month: "2025-09"},
			{Month: "2025-10"},
			{Month: "2025-11"},
			{Month: "2025-12", InvoicedCents: 7000, ReceiptsCents: 17, CollectedCents: 70},
			{Month: "2026-01", InvoicedCents: 5000, ReceiptsCents: 19, CollectedCents: 1000},
			{Month: "2026-02", InvoicedCents: 1000},
			{Month: "2026-03", InvoicedCents: 230, ReceiptsCents: 24, CollectedCents: 400},
		}, found.Months)
	})

	t.Run("month figures equal the sums over the invoice list", func(t *testing.T) {
		gross, owed := sums(t, wired.invoices, "2026-03-01", "2026-03-31")

		assert.Equal(t, gross, found.Month.InvoicedCents)
		assert.Equal(t, owed, found.Month.OwedCents)
	})

	t.Run("year figures equal the sums over the invoice list", func(t *testing.T) {
		gross, owed := sums(t, wired.invoices, "2026-01-01", "2026-12-31")

		assert.Equal(t, gross, found.Year.InvoicedCents)
		assert.Equal(t, owed, found.Year.OwedCents)
	})

	t.Run("in December the year and the months coincide", func(t *testing.T) {
		december := wire(db, func() time.Time { return time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC) })

		late := get(t, december.overview)

		require.Len(t, late.Months, 12)
		assert.Equal(t, "2026-01", late.Months[0].Month)
		assert.Equal(t, overview.OverviewMonth{Month: "2026-12", InvoicedCents: 9}, late.Months[11])
		assert.Equal(t, found.Year, late.Year)
	})
}

func overdue(t *testing.T, db *sqlx.DB, due string, gross amount.Money) int64 {
	t.Helper()
	return addInvoice(t, db, invoiceRow{Date: "2026-01-01", Due: due, Gross: gross, State: issuedState})
}

func TestGetOverdue(t *testing.T) {
	db := testdb.New(t)
	wired := reset(t, db)
	sixth := overdue(t, db, "2026-03-09", 600)
	second := overdue(t, db, "2026-02-02", 200)
	first := overdue(t, db, "2026-02-01", 100)
	fourth := overdue(t, db, "2026-02-04", 400)
	third := overdue(t, db, "2026-02-03", 300)
	fifth := overdue(t, db, "2026-02-05", 500)
	overdue(t, db, today, 7000)
	paid := overdue(t, db, "2026-01-15", 8000)
	addPayment(t, db, paymentRow{InvoiceID: paid, Date: "2026-02-01", Amount: 8000})
	addPayment(t, db, paymentRow{InvoiceID: sixth, Date: "2026-03-01", Amount: 50})
	addInvoice(t, db, invoiceRow{Date: "2026-01-01", Due: "2026-01-02", Gross: 9000, State: draftState})
	addInvoice(t, db, invoiceRow{Date: "2026-01-01", Due: "2026-01-02", Gross: 9000, State: cancelledState})

	found := get(t, wired.overview)

	t.Run("lists the oldest due and counts all", func(t *testing.T) {
		ids := make([]int64, 0, listed)
		for _, item := range found.Overdue.Items {
			ids = append(ids, item.ID)
		}
		assert.Equal(t, []int64{first, second, third, fourth, fifth}, ids)
		assert.Equal(t, int64(6), found.Overdue.Total)
	})

	t.Run("sums what is owed on all of them", func(t *testing.T) {
		assert.Equal(t, amount.Money(2050), found.OverdueCents)
	})
}

func placed(t *testing.T, wired services, date string) order.Order {
	t.Helper()
	created, err := wired.orders.Create(t.Context(), order.Draft{
		CustomerID: 1, Date: date,
		Lines: []order.LineDraft{{Description: "Widget", Quantity: "5", NetUnitPrice: "1", VatRateID: 1}},
	}, 0)
	require.NoError(t, err)
	return created
}

func bill(t *testing.T, wired services, source order.Order, quantity string) {
	t.Helper()
	_, err := wired.invoices.Create(t.Context(), invoice.Draft{
		OrderID: &source.ID, CustomerID: source.CustomerID, Date: today, DueDate: new(today),
		Lines: []invoice.LineDraft{{
			OrderLineID: &source.Lines[0].ID,
			Draft:       documentline.Draft{Description: "Widget", Quantity: quantity, NetUnitPrice: "1", VatRateID: 1},
		}},
	}, 0)
	require.NoError(t, err)
}

func TestGetToInvoice(t *testing.T) {
	db := testdb.New(t)
	wired := reset(t, db)
	sixth := placed(t, wired, "2026-03-06")
	second := placed(t, wired, "2026-03-02")
	first := placed(t, wired, "2026-03-01")
	fourth := placed(t, wired, "2026-03-04")
	third := placed(t, wired, "2026-03-03")
	fifth := placed(t, wired, "2026-03-05")
	complete := placed(t, wired, "2026-01-01")
	closed := placed(t, wired, "2026-01-02")
	cancelled := placed(t, wired, "2026-01-03")
	bill(t, wired, second, "2")
	bill(t, wired, complete, "5")
	bill(t, wired, closed, "1")
	_, err := wired.orders.Close(t.Context(), closed.ID)
	require.NoError(t, err)
	_, err = wired.orders.Cancel(t.Context(), cancelled.ID)
	require.NoError(t, err)

	found := get(t, wired.overview)

	t.Run("lists the oldest open and partly invoiced orders", func(t *testing.T) {
		ids := make([]int64, 0, listed)
		for _, item := range found.ToInvoice.Items {
			ids = append(ids, item.ID)
		}
		assert.Equal(t, []int64{first.ID, second.ID, third.ID, fourth.ID, fifth.ID}, ids)
		assert.Equal(t, int64(6), found.ToInvoice.Total)
		assert.NotContains(t, ids, sixth.ID)
		assert.Equal(t, order.StatusPartlyInvoiced, found.ToInvoice.Items[1].Status)
	})
}

func stocked(t *testing.T, db *sqlx.DB, wired services, code, onHand string) int64 {
	t.Helper()
	minimum := "10"
	created, err := product.NewService(db).Create(t.Context(), product.Draft{
		Code: code, Name: code, Unit: "pz", NetUnitPrice: "1", VatRateID: 1, Kind: product.KindGoods,
		TrackStock: true, MinimumQuantity: &minimum,
	}, 0)
	require.NoError(t, err)
	_, err = wired.stocks.Create(t.Context(), created.ID, stock.Draft{
		Kind: stock.KindLoad, Date: today, Quantity: onHand,
	})
	require.NoError(t, err)
	return created.ID
}

func TestGetBelowMinimum(t *testing.T) {
	db := testdb.New(t)
	wired := reset(t, db)
	sixth := stocked(t, db, wired, "A", "6")
	second := stocked(t, db, wired, "B", "2")
	first := stocked(t, db, wired, "C", "1")
	fourth := stocked(t, db, wired, "D", "4")
	third := stocked(t, db, wired, "E", "3")
	fifth := stocked(t, db, wired, "F", "5")
	stocked(t, db, wired, "G", "20")
	archived := stocked(t, db, wired, "H", "1")
	_, err := product.NewService(db).Archive(t.Context(), archived)
	require.NoError(t, err)

	found := get(t, wired.overview)

	t.Run("lists the lowest on hand first, without archived products", func(t *testing.T) {
		ids := make([]int64, 0, listed)
		for _, item := range found.BelowMinimum.Items {
			ids = append(ids, item.ID)
		}
		assert.Equal(t, []int64{first, second, third, fourth, fifth}, ids)
		assert.Equal(t, int64(6), found.BelowMinimum.Total)
		assert.NotContains(t, ids, sixth)
	})
}

func TestGetSetup(t *testing.T) {
	db := testdb.New(t)

	t.Run("an empty database", func(t *testing.T) {
		execute(t, db, truncate)

		found := get(t, wire(db, clock).overview)

		assert.Equal(t, overview.OverviewSetup{}, found.Setup)
		assert.Equal(t, overview.OverviewPeriod{From: "2026-03-01", To: "2026-03-31"}, found.Month)
		assert.Equal(t, overview.OverviewPeriod{From: "2026-01-01", To: "2026-12-31"}, found.Year)
		assert.Zero(t, found.OverdueCents)
		assert.Equal(t, []overview.OverviewMonth{
			{Month: "2025-04"},
			{Month: "2025-05"},
			{Month: "2025-06"},
			{Month: "2025-07"},
			{Month: "2025-08"},
			{Month: "2025-09"},
			{Month: "2025-10"},
			{Month: "2025-11"},
			{Month: "2025-12"},
			{Month: "2026-01"},
			{Month: "2026-02"},
			{Month: "2026-03"},
		}, found.Months)
		assert.Empty(t, found.Overdue.Items)
		assert.NotNil(t, found.Overdue.Items)
		assert.Empty(t, found.ToInvoice.Items)
		assert.NotNil(t, found.ToInvoice.Items)
		assert.Empty(t, found.BelowMinimum.Items)
		assert.NotNil(t, found.BelowMinimum.Items)
	})

	t.Run("drafts, archived and cancelled records count as steps, not as figures", func(t *testing.T) {
		wired := reset(t, db)
		require.NoError(t, company.NewService(db, nil).Update(t.Context(), company.Profile{
			Name: "Example Seller", Address: check.Address{Country: "IT"},
		}, 0))
		productID := stocked(t, db, wired, "A", "1")
		_, err := product.NewService(db).Archive(t.Context(), productID)
		require.NoError(t, err)
		made := placed(t, wired, today)
		_, err = wired.orders.Cancel(t.Context(), made.ID)
		require.NoError(t, err)
		addInvoice(t, db, invoiceRow{Date: today, Due: today, Gross: 1, State: draftState})
		addReceipt(t, db, receiptRow{Date: today, Gross: 1, Cancelled: true})
		execute(t, db, "UPDATE customers SET archived_at = now()")

		found := get(t, wired.overview)

		assert.Equal(t, overview.OverviewSetup{
			Customers: true, Products: true, Orders: true, Invoices: true,
		}, found.Setup)
	})

	t.Run("the company counts once an invoice could be issued with it", func(t *testing.T) {
		wired := reset(t, db)
		require.NoError(t, company.NewService(db, nil).Update(t.Context(), company.Profile{
			Name: "Example Seller", VATNumber: "12345678903",
			Address: check.Address{Street: "Via Esempio 1", PostalCode: "00100", City: "Roma", Country: "IT"},
		}, 0))

		assert.True(t, get(t, wired.overview).Setup.Company)
	})

	t.Run("an order without an invoice gives no figures", func(t *testing.T) {
		wired := reset(t, db)
		placed(t, wired, today)

		found := get(t, wired.overview)

		assert.True(t, found.Setup.Orders)
		assert.False(t, found.Setup.Figures)
	})

	t.Run("a draft invoice gives no figures", func(t *testing.T) {
		wired := reset(t, db)
		addInvoice(t, db, invoiceRow{Date: today, Due: today, Gross: 1, State: draftState})

		found := get(t, wired.overview)

		assert.True(t, found.Setup.Invoices)
		assert.False(t, found.Setup.Figures)
	})

	t.Run("figures need an issued invoice or an active receipt", func(t *testing.T) {
		reset(t, db)
		addInvoice(t, db, invoiceRow{Date: today, Due: today, Gross: 1, State: issuedState})
		assert.True(t, get(t, wire(db, clock).overview).Setup.Figures)

		reset(t, db)
		addReceipt(t, db, receiptRow{Date: today, Gross: 1})
		assert.True(t, get(t, wire(db, clock).overview).Setup.Figures)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := wire(closed, clock).overview.Get(t.Context())

		require.Error(t, err)
	})
}
