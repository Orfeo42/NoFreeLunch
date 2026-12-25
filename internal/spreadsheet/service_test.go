package spreadsheet

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/cashreceipt"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/overview"
	"github.com/Orfeo42/NoFreeLunch/internal/paymentterm"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil/testparty"
)

const (
	countEverything = `SELECT (SELECT count(*) FROM customers) + (SELECT count(*) FROM invoices)
		+ (SELECT count(*) FROM payments) + (SELECT count(*) FROM credit_uses)
		+ (SELECT count(*) FROM cash_receipts) + (SELECT count(*) FROM imports)`
	holdImport = `INSERT INTO imports (file_sha256, customers, invoices, credit_notes, cash_receipts)
		VALUES ('held', 0, 0, 0, 0)`
	selectStatistics = `SELECT DISTINCT tablename FROM pg_stats WHERE schemaname = 'public' ORDER BY 1`
)

type system struct {
	db       *sqlx.DB
	imports  *Service
	invoices *invoice.Service
	handler  http.Handler
}

func newSystem(t *testing.T) system {
	t.Helper()
	db := testdb.New(t)
	config := settings.NewService(db)
	stocks := stock.NewService(db, config, func() time.Time {
		return time.Date(2026, time.March, 10, 12, 0, 0, 0, time.UTC)
	})
	buyers := customer.NewService(db)
	invoices := invoice.NewService(db, buyers, paymentterm.NewService(db), stocks)
	overviews := overview.NewService(invoices, order.NewService(db), stocks, cashreceipt.NewService(db, stocks),
		company.NewService(db, nil), buyers, product.NewService(db))
	handler, _ := httpapi.New("test", invoices.Register, overviews.Register)
	return system{db: db, imports: NewService(db, stocks), invoices: invoices, handler: handler}
}

func sample(t *testing.T) []byte {
	t.Helper()
	return content(t, newWorkbook(t, []string{"Alfa Prova", "Beta Prova", "Alfa Prova srl"},
		fixtureSheet{name: "2025", rows: []sheetRow{
			{customer: "beta prova", date: "2025-02-01", number: "1", amount: "10"},
		}},
		fixtureSheet{name: "2024", rows: []sheetRow{
			{
				customer: "Alfa Prova", date: "2024-03-01", number: "5", amount: "122", paid: "22",
				paidOn: "2024-04-01", method: "bonifico", expected: "2024-04-30",
			},
			{customer: "Alfa Prova", date: "2024-03-02", numberE: "5E", amount: "30"},
			{customer: "Gamma Prova", date: "2024-03-03", number: "5", amount: "-40", paid: "-15"},
			{date: "2024-03-04", amount: "8.50", method: "contanti"},
			{},
			{customer: "Alfa Prova", number: "9", amount: "1"},
		}},
	))
}

func (s system) load(t *testing.T, file []byte, confirm bool) (string, error) {
	t.Helper()
	var report bytes.Buffer
	err := s.imports.Import(t.Context(), bytes.NewReader(file), confirm, &report)
	return report.String(), err
}

func (s system) count(t *testing.T) int {
	t.Helper()
	var found int
	require.NoError(t, s.db.GetContext(t.Context(), &found, countEverything))
	return found
}

func (s system) analyzed(t *testing.T) []string {
	t.Helper()
	var tables []string
	require.NoError(t, s.db.SelectContext(t.Context(), &tables, selectStatistics))
	return tables
}

func (s system) send(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	s.handler.ServeHTTP(response, request)
	return response
}

func (s system) find(t *testing.T, search string) invoice.Summary {
	t.Helper()
	page, err := s.invoices.List(t.Context(), invoice.Filter{
		Search: search, Status: invoice.StatusAll, PaymentStatus: invoice.PaymentStatusAll, Kind: invoice.KindAll,
		Sort: invoice.SortNumber, Direction: httpapi.Ascending, Paging: httpapi.Paging{Page: 1, PageSize: 50},
	})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	return page.Items[0]
}

func TestImport(t *testing.T) {
	t.Run("dry run reports and writes nothing", func(t *testing.T) {
		made := newSystem(t)

		report, err := made.load(t, sample(t), false)

		require.NoError(t, err)
		assert.Zero(t, made.count(t))
		assert.Contains(t, report, "Year 2024\n  rows read: 6\n  empty rows: 1\n  invoices: 2\n"+
			"  credit notes: 1\n  cash receipts: 1\n  unusable rows: 1\n")
		assert.Contains(t, report, "Customers: 4 new, 0 matched")
		assert.Contains(t, report, "Alfa Prova | Alfa Prova srl")
		assert.Contains(t, report, "2024 7: no invoice date")
		assert.Contains(t, report, "Dry run: nothing was written.")
	})

	t.Run("writes the documents with the totals of each year", func(t *testing.T) {
		made := newSystem(t)
		details := testparty.Customer("ALFA  PROVA")
		details.Kind = customer.KindPerson
		existing, err := customer.NewService(made.db).Create(t.Context(), details, 0)
		require.NoError(t, err)

		report, err := made.load(t, sample(t), true)

		require.NoError(t, err)
		assert.Contains(t, report, "Customers: 3 new, 1 matched")
		assert.Contains(t, report, "  invoiced total: 112.00\n  cash receipt total: 8.50\n"+
			"  amounts not taken over: 1.00\n")
		assert.Contains(t, report, "  paid total: 7.00\n")
		assert.Contains(t, report, "Import done.")
		var sums []string
		require.NoError(t, made.db.SelectContext(t.Context(), &sums, `SELECT year || ' ' || count(*) || ' ' ||
			sum(gross_cents) FROM invoices GROUP BY year ORDER BY year`))
		assert.Equal(t, []string{"2024 3 11200", "2025 1 1000"}, sums)
		matched := made.find(t, "5/E/2024")
		assert.Equal(t, existing.ID, matched.CustomerID)
		shown, err := made.invoices.Get(t.Context(), matched.ID)
		require.NoError(t, err)
		assert.Equal(t, customer.KindPerson, shown.Customer.Kind)
		assert.Nil(t, shown.Totals)
		var withoutTotals int
		require.NoError(t, made.db.GetContext(t.Context(), &withoutTotals,
			`SELECT count(*) FROM invoices WHERE jsonb_typeof(document -> 'totals') = 'null'`))
		assert.Equal(t, 4, withoutTotals)
	})

	t.Run("refuses a second import", func(t *testing.T) {
		made := newSystem(t)
		_, err := made.load(t, sample(t), true)
		require.NoError(t, err)
		before := made.count(t)

		report, err := made.load(t, sample(t), true)

		require.ErrorIs(t, err, apperr.ErrConflict)
		assert.NotContains(t, report, "Numbers of the file already in the database")
		require.ErrorContains(t, err, alreadyImported)
		assert.Equal(t, before, made.count(t))
		_, err = made.load(t, sample(t), false)
		require.ErrorContains(t, err, alreadyImported)
	})

	t.Run("refuses the second of two imports at the same moment", func(t *testing.T) {
		made := newSystem(t)
		testdb.AllowParallel(t, made.db)
		file := sample(t)
		holder, err := made.db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		_, err = holder.ExecContext(t.Context(), holdImport)
		require.NoError(t, err)
		done := make(chan error, 1)
		go func() {
			done <- made.imports.Import(t.Context(), bytes.NewReader(file), true, &bytes.Buffer{})
		}()
		testdb.WaitForLock(t, made.db)

		require.NoError(t, holder.Commit())

		err = <-done
		require.ErrorContains(t, err, alreadyImported)
		assert.Equal(t, 1, made.count(t))
	})

	t.Run("refuses a number that is already in the database", func(t *testing.T) {
		made := newSystem(t)
		_, err := made.db.ExecContext(t.Context(), `INSERT INTO customers (kind, name) VALUES ('business', 'Altro');
			INSERT INTO invoices (customer_id, invoice_date, due_date, gross_cents, number, year, issued_at, document)
			VALUES (1, DATE '2024-01-01', DATE '2024-01-01', 1, 5, 2024, now(), '{}')`)
		require.NoError(t, err)

		report, err := made.load(t, sample(t), true)

		require.ErrorIs(t, err, apperr.ErrConflict)
		assert.Contains(t, report, "Numbers of the file already in the database:\n  5/2024\n")
		assert.Equal(t, 2, made.count(t))
	})

	t.Run("rolls everything back when the stored totals differ", func(t *testing.T) {
		made := newSystem(t)
		_, err := made.db.ExecContext(t.Context(), `CREATE FUNCTION add_a_cent() RETURNS trigger LANGUAGE plpgsql
				AS $$ BEGIN NEW.gross_cents := NEW.gross_cents + 1; RETURN NEW; END $$;
			CREATE TRIGGER add_a_cent BEFORE INSERT ON cash_receipts FOR EACH ROW EXECUTE FUNCTION add_a_cent()`)
		require.NoError(t, err)

		_, err = made.load(t, sample(t), true)

		require.ErrorIs(t, err, apperr.ErrInternal)
		assert.Zero(t, made.count(t))
	})

	t.Run("stamps the imported cash receipts and lists the sheets left out", func(t *testing.T) {
		made := newSystem(t)
		file := newWorkbook(t, nil,
			fixtureSheet{name: "2024", rows: []sheetRow{{date: "2024-03-04", amount: "8"}}},
			fixtureSheet{name: "Appunti"}, fixtureSheet{name: "2023"})
		require.NoError(t, file.SetSheetVisible("2023", false))

		report, err := made.load(t, content(t, file), true)

		require.NoError(t, err)
		assert.Contains(t, report, "Ignored sheets: Appunti (1 rows)\nHidden sheets: 2023\n")
		assert.Contains(t, report, "  payments with an unreadable date in the file: 0\n")
		var stamped int
		require.NoError(t, made.db.GetContext(t.Context(), &stamped,
			`SELECT count(*) FROM cash_receipts WHERE imported_at IS NOT NULL`))
		assert.Equal(t, 1, stamped)
	})

	t.Run("collects the statistics of the filled tables", func(t *testing.T) {
		made := newSystem(t)

		_, err := made.load(t, sample(t), false)
		require.NoError(t, err)
		assert.Empty(t, made.analyzed(t))

		_, err = made.load(t, sample(t), true)
		require.NoError(t, err)
		assert.Equal(t, []string{"cash_receipts", "credit_uses", "customers", "invoices", "payments"}, made.analyzed(t))
	})

	t.Run("refuses two sheets of one year in the dry run", func(t *testing.T) {
		made := newSystem(t)
		file := newWorkbook(t, nil, fixtureSheet{name: "2024"}, fixtureSheet{name: "2024 "})

		_, err := made.load(t, content(t, file), false)

		require.ErrorIs(t, err, apperr.ErrValidation)
		assert.Zero(t, made.count(t))
	})

	t.Run("fails on an unreadable file", func(t *testing.T) {
		made := newSystem(t)

		_, err := made.load(t, []byte("nothing"), true)

		require.Error(t, err)
		assert.Zero(t, made.count(t))
	})
}

func TestImportedDocuments(t *testing.T) {
	made := newSystem(t)
	_, err := made.load(t, sample(t), true)
	require.NoError(t, err)
	invoiced, marked, credited := made.find(t, "5/2024 alfa"), made.find(t, "5/E/2024"), made.find(t, "gamma")
	path := func(id int64) string {
		return "/api/v1/invoices/" + strconv.FormatInt(id, 10)
	}

	t.Run("shows an imported invoice", func(t *testing.T) {
		response := made.send(t, http.MethodGet, path(invoiced.ID), "")

		require.Equal(t, http.StatusOK, response.Code)
		body := response.Body.String()
		assert.Contains(t, body, `"lines":[]`)
		assert.Contains(t, body, `"company":null`)
		assert.Contains(t, body, `"customer":{"kind":"business","name":"Alfa Prova","vat_number":"",`)
		assert.Contains(t, body, `"totals":null,"gross_cents":12200,`)
		assert.Contains(t, body, `"due_date":"2024-04-30"`)
		assert.Contains(t, body, `"status":"issued"`)
		assert.Contains(t, body, `"number_mark":""`)
		assert.Contains(t, body, `"imported":true`)
		assert.Contains(t, body, `"paid_cents":2200`)
		assert.Contains(t, body, `"owed_cents":10000`)
		assert.Contains(t, body, `"payment_status":"overdue"`)
	})

	t.Run("shows an imported invoice without due date as not overdue", func(t *testing.T) {
		response := made.send(t, http.MethodGet, path(marked.ID), "")

		body := response.Body.String()
		assert.Contains(t, body, `"due_date":null`)
		assert.Contains(t, body, `"number_mark":"E"`)
		assert.Contains(t, body, `"payment_status":"unpaid"`)
	})

	t.Run("shows an imported credit note paid back in part", func(t *testing.T) {
		response := made.send(t, http.MethodGet, path(credited.ID), "")

		body := response.Body.String()
		assert.Contains(t, body, `"kind":"credit_note"`)
		assert.Contains(t, body, `"gross_cents":-4000`)
		assert.Contains(t, body, `"credited_cents":1500`)
		assert.Contains(t, body, `"owed_cents":-2500`)
		assert.Contains(t, body, `"credit_note_number_mark":"bis"`)
		assert.Contains(t, body, `"invoice_number_mark":""`)
		assert.Contains(t, body, `"note":"`+missingPaidOn+`"`)
	})

	t.Run("lists them with mark and flag", func(t *testing.T) {
		response := made.send(t, http.MethodGet, "/api/v1/invoices?sort=due_date&direction=desc", "")

		body := response.Body.String()
		assert.Contains(t, body, `"number_mark":"E","imported":true`)
		assert.Contains(t, body, `"total":4`)
		assert.Contains(t, body, `"gross_cents":12200`)
		assert.Less(t, strings.Index(body, `"2024-04-30"`), strings.Index(body, `"due_date":null`))
	})

	t.Run("counts them in the balance", func(t *testing.T) {
		found, err := made.invoices.CustomerBalance(t.Context(), invoiced.CustomerID)

		require.NoError(t, err)
		assert.Equal(t, invoice.CustomerBalance{
			InvoicedCents: 15200, PaidCents: 2200, OwedCents: 13000, OverdueCents: 10000,
		}, found)
	})

	t.Run("counts them in the overview", func(t *testing.T) {
		response := made.send(t, http.MethodGet, "/api/v1/overview", "")

		require.Equal(t, http.StatusOK, response.Code)
		assert.Contains(t, response.Body.String(), `"figures":true`)
		assert.Contains(t, response.Body.String(), `"imported":true`)
	})

	t.Run("links them to the numberings it found", func(t *testing.T) {
		list, err := made.invoices.ListNumberings(t.Context(), httpapi.StatusAll, 2024)

		require.NoError(t, err)
		require.Len(t, list.Items, 3)
		assert.True(t, list.Items[1].Used)
		assert.True(t, list.Items[2].Used)
	})

	t.Run("does not count marked numbers for the next number", func(t *testing.T) {
		_, err := made.db.ExecContext(t.Context(), `INSERT INTO invoices (customer_id, invoice_date, due_date,
				gross_cents, number, year, number_mark, issued_at, document)
			VALUES (1, DATE '2024-05-01', DATE '2024-05-01', 0, 90, 2024, 'E', now(), '{}')`)
		require.NoError(t, err)

		list, err := made.invoices.ListNumberings(t.Context(), httpapi.StatusAll, 2024)

		require.NoError(t, err)
		assert.EqualValues(t, 6, list.Items[0].NextNumber)
	})

	t.Run("refuses a credit note on an imported invoice", func(t *testing.T) {
		body := `{"order_id":null,"customer_id":` + strconv.FormatInt(invoiced.CustomerID, 10) + `,"date":"2026-03-10",
			"due_date":null,"notes":"","version":0,"kind":"credit_note","credited_invoice_id":` +
			strconv.FormatInt(invoiced.ID, 10) + `,"lines":[{"id":null,"order_line_id":null,"product_id":null,
			"description":"Widget","quantity":"1","unit":"pz","net_unit_price":"1","vat_rate_id":1,
			"credited_line_id":null,"returned":false}]}`

		response := made.send(t, http.MethodPost, "/api/v1/invoices", body)

		require.Equal(t, http.StatusUnprocessableEntity, response.Code)
		assert.Contains(t, response.Body.String(), `[{"location":"body.credited_invoice_id","code":"invalid"}]`)
	})

	t.Run("takes payments and reversals and refuses credit of another customer", func(t *testing.T) {
		paid, err := made.invoices.RecordPayment(t.Context(), marked.ID,
			invoice.PaymentDraft{Date: today, AmountCents: 1000, Method: invoice.MethodCash})
		require.NoError(t, err)
		assert.Equal(t, amount.Money(2000), paid.OwedCents)

		reversed, err := made.invoices.ReversePayment(t.Context(), paid.Payments[0].ID)
		require.NoError(t, err)
		assert.Equal(t, amount.Money(3000), reversed.OwedCents)

		used, err := made.invoices.RecordCreditUse(t.Context(), credited.ID,
			invoice.CreditUseDraft{InvoiceID: &invoiced.ID, Date: today, AmountCents: 500})
		require.ErrorIs(t, err, apperr.ErrValidation)
		assert.Zero(t, used.ID)
	})

	t.Run("uses credit of an imported note on an imported invoice of the same customer", func(t *testing.T) {
		var noteID int64
		require.NoError(t, made.db.GetContext(t.Context(), &noteID, `INSERT INTO invoices (kind, customer_id, invoice_date,
				gross_cents, number, year, issued_at, imported_at, document)
			SELECT 'credit_note', customer_id, DATE '2024-06-01', -700, 91, 2024, now(), transaction_timestamp(), document
			FROM invoices WHERE number_mark = 'E' AND number = 5 RETURNING id`))

		used, err := made.invoices.RecordCreditUse(t.Context(), noteID,
			invoice.CreditUseDraft{InvoiceID: &marked.ID, Date: today, AmountCents: 700})

		require.NoError(t, err)
		require.Len(t, used.CreditUses, 1)
		assert.Equal(t, "E", used.CreditUses[0].InvoiceNumberMark)
		reversed, err := made.invoices.ReverseCreditUse(t.Context(), used.CreditUses[0].ID)
		require.NoError(t, err)
		assert.Equal(t, amount.Money(-700), reversed.OwedCents)
		cancelled, err := made.invoices.Cancel(t.Context(), noteID, "wrong", reversed.Version)
		require.NoError(t, err)
		assert.Equal(t, invoice.StatusCancelled, cancelled.Status)
	})

	t.Run("cancels an imported invoice", func(t *testing.T) {
		cancelled, err := made.invoices.Cancel(t.Context(), marked.ID, "wrong", 1)

		require.NoError(t, err)
		assert.Equal(t, invoice.StatusCancelled, cancelled.Status)
		assert.True(t, cancelled.Imported)
		assert.Nil(t, cancelled.Company)
	})
}
