package postgres

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb/testserver"
)

const (
	concurrentMigrations = 2
	checkTimeout         = 3 * time.Second
	beforeLogoOutside    = 7
	beforeIssuing        = 10
	paymentsVersion      = 12
	beforeCreditNotes    = 13
	beforeImports        = 14
	beforeNumberings     = 15
	beforeDefaultRate    = 16
	beforeEndOfMonth     = 18
)

func emptyDatabase(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := Open(t.Context(), testserver.NewDatabase(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

func exists(t *testing.T, db *sqlx.DB, query string) bool {
	t.Helper()
	var found bool
	require.NoError(t, db.GetContext(t.Context(), &found, query))
	return found
}

const (
	finalInvoicesQuery = "SELECT count(*) = 2 FROM pg_trigger " +
		"WHERE tgname IN ('issued_invoices_are_final', 'issued_invoice_lines_are_final')"
	finalFunctionsQuery = "SELECT EXISTS (SELECT 1 FROM pg_proc WHERE proname LIKE 'refuse_issued_invoice%')"
	collationQuery      = "SELECT EXISTS (SELECT 1 FROM pg_collation WHERE collname = 'italian')"
	versionTableQuery   = "SELECT to_regclass('goose_db_version') IS NOT NULL"
	settingsQuery       = "SELECT to_regclass('settings') IS NOT NULL AND to_regclass('setting_changes') IS NOT NULL " +
		"AND to_regclass('setting_changes_newest') IS NOT NULL"
	companyQuery   = "SELECT to_regclass('company_profile') IS NOT NULL AND to_regclass('company_logo') IS NOT NULL"
	customersQuery = "SELECT to_regclass('customers') IS NOT NULL " +
		"AND to_regclass('customers_active_vat_number') IS NOT NULL"
	catalogueQuery = "SELECT to_regclass('vat_rates') IS NOT NULL AND to_regclass('products') IS NOT NULL " +
		"AND to_regclass('vat_rates_active_key') IS NOT NULL AND to_regclass('products_code_key') IS NOT NULL"
	stockQuery   = "SELECT to_regclass('stock_movements') IS NOT NULL AND to_regclass('stock_movements_history') IS NOT NULL"
	searchQuery  = "SELECT EXISTS (SELECT 1 FROM pg_proc WHERE proname = 'contains_all_words')"
	logoRowQuery = "SELECT EXISTS (SELECT 1 FROM company_logo)"
	contentQuery = "SELECT EXISTS (SELECT 1 FROM information_schema.columns " +
		"WHERE table_name = 'company_logo' AND column_name = 'content')"
	objectKeyQuery = "SELECT EXISTS (SELECT 1 FROM information_schema.columns " +
		"WHERE table_name = 'company_logo' AND column_name = 'object_key')"
	ordersQuery = "SELECT to_regclass('orders') IS NOT NULL AND to_regclass('order_lines') IS NOT NULL " +
		"AND to_regclass('document_numbers') IS NOT NULL AND to_regclass('promised_quantities') IS NOT NULL"
	invoicesQuery = "SELECT to_regclass('invoices') IS NOT NULL AND to_regclass('invoice_lines') IS NOT NULL " +
		"AND to_regclass('counted_invoices') IS NOT NULL AND to_regclass('invoiced_quantities') IS NOT NULL " +
		"AND to_regclass('order_statuses') IS NOT NULL " +
		"AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'orders' AND column_name = 'closed_at')"
	issuingQuery = "SELECT EXISTS (SELECT 1 FROM information_schema.columns " +
		"WHERE table_name = 'stock_movements' AND column_name = 'invoice_id')"
	paymentsQuery = "SELECT to_regclass('payments') IS NOT NULL AND to_regclass('payments_invoice') IS NOT NULL " +
		"AND to_regclass('invoice_balances') IS NOT NULL"
	cashReceiptsQuery = "SELECT to_regclass('cash_receipts') IS NOT NULL " +
		"AND to_regclass('cash_receipts_date') IS NOT NULL AND to_regclass('cash_receipts_vat_rate') IS NOT NULL"
	creditNotesQuery = "SELECT to_regclass('credit_uses') IS NOT NULL " +
		"AND to_regclass('credit_uses_credit_note') IS NOT NULL AND to_regclass('credit_uses_invoice') IS NOT NULL " +
		"AND to_regclass('invoices_credited_invoice') IS NOT NULL " +
		"AND to_regclass('invoice_lines_credited_line') IS NOT NULL"
	paymentTermsQuery = "SELECT to_regclass('payment_terms') IS NOT NULL " +
		"AND to_regclass('payment_terms_description_key') IS NOT NULL " +
		"AND to_regclass('payment_terms_one_default') IS NOT NULL " +
		"AND to_regclass('customers_payment_term_id') IS NOT NULL"
	defaultRateColumnQuery = "SELECT EXISTS (SELECT 1 FROM information_schema.columns " +
		"WHERE table_name = 'vat_rates' AND column_name = 'is_default')"
	daysColumnQuery = "SELECT EXISTS (SELECT 1 FROM information_schema.columns " +
		"WHERE table_name = 'customers' AND column_name = 'payment_terms_days')"
	defaultRateQuery = "SELECT percentage FROM vat_rates WHERE is_default"
	termsQuery       = "SELECT description || ':' || days || ':' || is_default FROM payment_terms ORDER BY id"
	linkedQuery      = "SELECT c.name || ':' || coalesce(t.days::text, '-') FROM customers AS c " +
		"LEFT JOIN payment_terms AS t ON t.id = c.payment_term_id ORDER BY c.id"
	restoredQuery    = "SELECT name || ':' || coalesce(payment_terms_days::text, '-') FROM customers ORDER BY id"
	termSettingQuery = "SELECT value::text FROM settings WHERE key = 'payment_terms_days'"

	endOfMonthColumnQuery = "SELECT EXISTS (SELECT 1 FROM information_schema.columns " +
		"WHERE table_name = 'payment_terms' AND column_name = 'end_of_month')"
	endOfMonthCheckQuery = "SELECT EXISTS (SELECT 1 FROM pg_constraint " +
		"WHERE conname = 'payment_terms_end_of_month_in_months')"
	monthlyTermsQuery = "SELECT description || ':' || days || ':' || end_of_month || ':' || is_default " +
		"FROM payment_terms ORDER BY id"
	keptTermsQuery = "SELECT CAST(to_jsonb(t) - 'end_of_month' AS text) FROM payment_terms AS t " +
		"WHERE to_jsonb(t) ->> 'end_of_month' IS DISTINCT FROM 'true' ORDER BY id"
	keptCustomersQuery = "SELECT CAST(to_jsonb(c) AS text) FROM customers AS c ORDER BY id"

	seededCustomers = `INSERT INTO customers (kind, name, payment_terms_days) VALUES
		('business', 'a', 0), ('business', 'b', 1), ('business', 'c', 30), ('business', 'd', 45),
		('business', 'e', NULL)`
)

func column(t *testing.T, db *sqlx.DB, query string) []string {
	t.Helper()
	found := []string{}
	require.NoError(t, db.SelectContext(t.Context(), &found, query))
	return found
}

func beforeTerms(t *testing.T, statements ...string) (*sqlx.DB, *goose.Provider) {
	t.Helper()
	db := emptyDatabase(t)
	provider, err := newProvider(db)
	require.NoError(t, err)
	_, err = provider.UpTo(t.Context(), beforeDefaultRate)
	require.NoError(t, err)
	for _, statement := range statements {
		_, err = db.ExecContext(t.Context(), statement)
		require.NoError(t, err)
	}
	return db, provider
}

func beforeMonthEnd(t *testing.T, statements ...string) *sqlx.DB {
	t.Helper()
	db := emptyDatabase(t)
	provider, err := newProvider(db)
	require.NoError(t, err)
	_, err = provider.UpTo(t.Context(), beforeEndOfMonth)
	require.NoError(t, err)
	for _, statement := range statements {
		_, err = db.ExecContext(t.Context(), statement)
		require.NoError(t, err)
	}
	return db
}

func upStatements(t *testing.T, name string) []string {
	t.Helper()
	content, err := migrationsFS.ReadFile("migrations/" + name)
	require.NoError(t, err)
	up, _, found := strings.Cut(string(content), "-- +goose Down")
	require.True(t, found)
	up = strings.TrimPrefix(up, "-- +goose Up\n")
	before, rest, found := strings.Cut(up, "-- +goose StatementBegin\n")
	require.True(t, found)
	block, after, found := strings.Cut(rest, "-- +goose StatementEnd\n")
	require.True(t, found)
	return []string{before, block, after}
}

func TestMigrate(t *testing.T) {
	t.Run("up, down to zero and up again", func(t *testing.T) {
		db := emptyDatabase(t)

		require.NoError(t, Migrate(t.Context(), db))
		assert.True(t, exists(t, db, collationQuery))
		assert.True(t, exists(t, db, settingsQuery))
		assert.True(t, exists(t, db, companyQuery))
		assert.True(t, exists(t, db, customersQuery))
		assert.True(t, exists(t, db, catalogueQuery))
		assert.True(t, exists(t, db, searchQuery))
		assert.True(t, exists(t, db, stockQuery))
		assert.True(t, exists(t, db, ordersQuery))
		assert.True(t, exists(t, db, invoicesQuery))
		assert.True(t, exists(t, db, paymentsQuery))
		assert.True(t, exists(t, db, cashReceiptsQuery))
		assert.True(t, exists(t, db, creditNotesQuery))
		assert.True(t, exists(t, db, paymentTermsQuery))
		assert.True(t, exists(t, db, defaultRateColumnQuery))

		provider, err := newProvider(db)
		require.NoError(t, err)
		_, err = provider.DownTo(t.Context(), 0)
		require.NoError(t, err)
		assert.False(t, exists(t, db, collationQuery))
		assert.False(t, exists(t, db, settingsQuery))
		assert.False(t, exists(t, db, companyQuery))
		assert.False(t, exists(t, db, customersQuery))
		assert.False(t, exists(t, db, catalogueQuery))
		assert.False(t, exists(t, db, searchQuery))
		assert.False(t, exists(t, db, stockQuery))
		assert.False(t, exists(t, db, ordersQuery))
		assert.False(t, exists(t, db, invoicesQuery))
		assert.False(t, exists(t, db, paymentsQuery))
		assert.False(t, exists(t, db, cashReceiptsQuery))
		assert.False(t, exists(t, db, creditNotesQuery))
		assert.False(t, exists(t, db, paymentTermsQuery))

		require.NoError(t, Migrate(t.Context(), db))
		assert.True(t, exists(t, db, collationQuery))
		assert.True(t, exists(t, db, settingsQuery))
		assert.True(t, exists(t, db, companyQuery))
		assert.True(t, exists(t, db, customersQuery))
		assert.True(t, exists(t, db, catalogueQuery))
		assert.True(t, exists(t, db, searchQuery))
		assert.True(t, exists(t, db, stockQuery))
		assert.True(t, exists(t, db, ordersQuery))
		assert.True(t, exists(t, db, invoicesQuery))
		assert.True(t, exists(t, db, paymentsQuery))
		assert.True(t, exists(t, db, cashReceiptsQuery))
		assert.True(t, exists(t, db, creditNotesQuery))
		assert.True(t, exists(t, db, paymentTermsQuery))
		assert.True(t, exists(t, db, defaultRateColumnQuery))
	})

	t.Run("down and up again with an issued credit note", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO customers (kind, name) VALUES ('business', 'Acme Example');
			INSERT INTO products (code, name, net_unit_price, vat_rate_id, kind, track_stock)
				VALUES ('A', 'Alpha', 1, 1, 'goods', true);
			INSERT INTO invoices (customer_id, invoice_date, due_date, gross_cents, number, year, issued_at, document)
				VALUES (1, DATE '2026-03-10', DATE '2026-03-10', 10, 1, 2026, now(), '{}');
			INSERT INTO invoices (kind, credited_invoice_id, customer_id, invoice_date, due_date, gross_cents)
				VALUES ('credit_note', 1, 1, DATE '2026-03-10', DATE '2026-03-10', -10);
			INSERT INTO invoice_lines (invoice_id, position, description, quantity, net_unit_price, vat_rate_id,
					returned)
				VALUES (2, 0, 'Widget', 1000, 1, 1, true);
			UPDATE invoices SET number = 2, year = 2026, issued_at = now(), document = '{}' WHERE id = 2;
			INSERT INTO credit_uses (credit_note_id, invoice_id, used_on, amount_cents)
				VALUES (2, 1, DATE '2026-03-10', 10);
			INSERT INTO stock_movements (product_id, kind, movement_date, quantity, invoice_id)
				VALUES (1, 'return', DATE '2026-03-10', 1000, 2),
					(1, 'return_cancelled', DATE '2026-03-10', -1000, 2);`)
		require.NoError(t, err)
		provider, err := newProvider(db)
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), beforeCreditNotes)
		require.NoError(t, err)

		assert.False(t, exists(t, db, creditNotesQuery))
		assert.True(t, exists(t, db, "SELECT count(*) = 1 FROM invoices"))
		assert.True(t, exists(t, db, "SELECT owed_cents = 10 FROM invoice_balances"))
		_, err = db.ExecContext(t.Context(), "DELETE FROM invoices")
		require.ErrorContains(t, err, "issued invoices cannot be changed")
		require.NoError(t, Migrate(t.Context(), db))
		assert.True(t, exists(t, db, creditNotesQuery))
		assert.True(t, exists(t, db, "SELECT kind = 'invoice' AND credited_invoice_id IS NULL FROM invoices"))
	})

	t.Run("down removes the imported documents and their money", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO customers (kind, name) VALUES ('business', 'Acme Example');
			INSERT INTO invoices (customer_id, invoice_date, gross_cents, number, year, number_mark, issued_at,
					imported_at, document)
				VALUES (1, DATE '2024-03-10', 10, 1, 2024, '', now(), transaction_timestamp(), '{}'),
					(1, DATE '2024-03-10', 10, 1, 2024, 'bis', now(), transaction_timestamp(), '{}');
			INSERT INTO invoices (kind, customer_id, invoice_date, gross_cents, number, year, issued_at, imported_at,
					document)
				VALUES ('credit_note', 1, DATE '2024-03-10', -10, 2, 2024, now(), transaction_timestamp(), '{}');
			INSERT INTO payments (invoice_id, paid_on, amount_cents, method) VALUES (1, DATE '2024-03-10', 1, 'cash');
			INSERT INTO credit_uses (credit_note_id, invoice_id, used_on, amount_cents)
				VALUES (3, 2, DATE '2024-03-10', 1);
			INSERT INTO imports (file_sha256, customers, invoices, credit_notes, cash_receipts)
				VALUES ('sum', 1, 2, 1, 1);
			INSERT INTO cash_receipts (receipt_date, gross_cents, method, imported_at)
				VALUES (DATE '2024-03-10', 1, 'cash', transaction_timestamp());
			INSERT INTO cash_receipts (receipt_date, gross_cents, method) VALUES (DATE '2024-03-10', 2, 'cash');`)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(),
			"INSERT INTO imports (file_sha256, customers, invoices, credit_notes, cash_receipts) VALUES ('s', 0, 0, 0, 0)")
		require.True(t, IsUniqueViolation(err, "imports_once"))
		_, err = db.ExecContext(t.Context(), `INSERT INTO invoices (customer_id, invoice_date, gross_cents)
			VALUES (1, DATE '2024-03-10', 1)`)
		require.ErrorContains(t, err, "invoices_due_date_unless_imported")
		provider, err := newProvider(db)
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), beforeImports)
		require.NoError(t, err)

		assert.True(t, exists(t, db, "SELECT count(*) = 0 FROM invoices"))
		assert.True(t, exists(t, db, "SELECT count(*) = 0 FROM payments"))
		assert.True(t, exists(t, db, "SELECT to_regclass('imports') IS NULL"))
		assert.True(t, exists(t, db, "SELECT count(*) = 1 AND sum(gross_cents) = 2 FROM cash_receipts"))
		_, err = db.ExecContext(t.Context(), "DELETE FROM cash_receipts")
		require.ErrorContains(t, err, "can only be cancelled")
		require.NoError(t, Migrate(t.Context(), db))
		assert.True(t, exists(t, db, "SELECT to_regclass('imports_once') IS NOT NULL"))
	})

	t.Run("down is refused with a mark issued here and changes nothing", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO customers (kind, name) VALUES ('business', 'Acme Example');
			INSERT INTO invoices (customer_id, invoice_date, gross_cents, number, year, number_mark, issued_at,
					imported_at, document)
				VALUES (1, DATE '2024-03-10', 10, 1, 2024, 'bis', now(), transaction_timestamp(), '{}');
			INSERT INTO invoices (customer_id, invoice_date, due_date, gross_cents, number, year, number_mark,
					issued_at, document)
				VALUES (1, DATE '2026-03-10', DATE '2026-03-10', 10, 1, 2026, 'E', now(), '{}');
			INSERT INTO imports (file_sha256, customers, invoices, credit_notes, cash_receipts)
				VALUES ('sum', 1, 1, 0, 1);
			INSERT INTO cash_receipts (receipt_date, gross_cents, method, imported_at)
				VALUES (DATE '2024-03-10', 1, 'cash', transaction_timestamp());`)
		require.NoError(t, err)
		provider, err := newProvider(db)
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), beforeImports)

		require.ErrorContains(t, err, "documents issued with a number mark would lose it")
		assert.True(t, exists(t, db, "SELECT count(*) = 2 FROM invoices WHERE number_mark <> ''"))
		assert.True(t, exists(t, db, "SELECT count(*) = 1 FROM cash_receipts"))
		assert.True(t, exists(t, db, "SELECT count(*) = 1 FROM imports"))
	})

	t.Run("links the numbers that exist to numberings, down and up again", func(t *testing.T) {
		db := emptyDatabase(t)
		provider, err := newProvider(db)
		require.NoError(t, err)
		_, err = provider.UpTo(t.Context(), beforeNumberings)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), `
			INSERT INTO customers (kind, name) VALUES ('business', 'Acme Example');
			INSERT INTO invoices (customer_id, invoice_date, gross_cents, number, year, number_mark, issued_at,
					imported_at, document)
				SELECT 1, DATE '2024-03-10', 10, 1, 2024, mark, now(), transaction_timestamp(), '{}'
				FROM (VALUES (''), ('E'), ('bis'), ('ter')) AS t(mark);`)
		require.NoError(t, err)
		const linked = "SELECT string_agg(mark || ':' || (archived_at IS NOT NULL), ',' ORDER BY id) " +
			"= ':false,E:false,bis:false,ter:true' FROM numberings"

		require.NoError(t, Migrate(t.Context(), db))

		assert.True(t, exists(t, db, linked))
		assert.True(t, exists(t, db, "SELECT count(*) = 1 AND bool_and(mark = '') FROM numberings WHERE is_default"))
		_, err = db.ExecContext(t.Context(), `INSERT INTO invoices (customer_id, invoice_date, due_date, gross_cents,
				number_mark) VALUES (1, DATE '2026-03-10', DATE '2026-03-10', 1, 'unknown')`)
		require.ErrorContains(t, err, "invoices_numbering")

		_, err = provider.DownTo(t.Context(), beforeNumberings)
		require.NoError(t, err)

		assert.True(t, exists(t, db, "SELECT to_regclass('numberings') IS NULL"))
		require.NoError(t, Migrate(t.Context(), db))
		assert.True(t, exists(t, db, linked))
		assert.True(t, exists(t, db, "SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'invoices_numbering')"))
	})

	t.Run("down and up again with an issued invoice", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO customers (kind, name) VALUES ('business', 'Acme Example');
			INSERT INTO products (code, name, net_unit_price, vat_rate_id, kind, track_stock)
				VALUES ('A', 'Alpha', 1, 1, 'goods', true);
			INSERT INTO invoices (customer_id, invoice_date, due_date, gross_cents,
					number, year, issued_at, document)
				VALUES (1, DATE '2026-03-10', DATE '2026-03-10', 0, 1, 2026, now(), '{}');
			INSERT INTO stock_movements (product_id, kind, movement_date, quantity, invoice_id)
				VALUES (1, 'sale', DATE '2026-03-10', -1000, 1);`)
		require.NoError(t, err)
		provider, err := newProvider(db)
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), beforeIssuing)
		require.NoError(t, err)

		assert.False(t, exists(t, db, issuingQuery))
		require.NoError(t, Migrate(t.Context(), db))
		assert.True(t, exists(t, db, issuingQuery))
	})

	t.Run("down to the payments keeps them final", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO customers (kind, name) VALUES ('business', 'Acme Example');
			INSERT INTO invoices (customer_id, invoice_date, due_date, gross_cents)
				VALUES (1, DATE '2026-03-10', DATE '2026-03-10', 1);
			INSERT INTO payments (invoice_id, paid_on, amount_cents, method) VALUES (1, DATE '2026-03-10', 1, 'cash');`)
		require.NoError(t, err)
		provider, err := newProvider(db)
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), paymentsVersion)
		require.NoError(t, err)

		assert.False(t, exists(t, db, cashReceiptsQuery))
		_, err = db.ExecContext(t.Context(), "DELETE FROM payments")
		require.ErrorContains(t, err, "payments can only be reversed once")
		require.NoError(t, Migrate(t.Context(), db))
		_, err = db.ExecContext(t.Context(), "DELETE FROM payments")
		require.ErrorContains(t, err, "payments can only be reversed once")
	})

	t.Run("up twice", func(t *testing.T) {
		db := emptyDatabase(t)

		require.NoError(t, Migrate(t.Context(), db))
		require.NoError(t, Migrate(t.Context(), db))
	})

	t.Run("concurrent calls both succeed", func(t *testing.T) {
		db := emptyDatabase(t)
		var wg sync.WaitGroup
		results := make(chan error, concurrentMigrations)

		for range concurrentMigrations {
			wg.Go(func() { results <- Migrate(t.Context(), db) })
		}
		wg.Wait()
		close(results)

		for err := range results {
			require.NoError(t, err)
		}
		assert.True(t, exists(t, db, collationQuery))
	})

	t.Run("drops a logo that has no object, in both directions", func(t *testing.T) {
		db := emptyDatabase(t)
		provider, err := newProvider(db)
		require.NoError(t, err)
		_, err = provider.UpTo(t.Context(), beforeLogoOutside)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(),
			"INSERT INTO company_logo (content, media_type, sha256) VALUES ('x', 'image/png', 'sum')")
		require.NoError(t, err)

		require.NoError(t, Migrate(t.Context(), db))

		assert.False(t, exists(t, db, logoRowQuery))
		assert.True(t, exists(t, db, objectKeyQuery))
		assert.False(t, exists(t, db, contentQuery))
		_, err = db.ExecContext(t.Context(),
			"INSERT INTO company_logo (object_key, media_type, sha256) VALUES ('key', 'image/png', 'sum')")
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), beforeLogoOutside)
		require.NoError(t, err)

		assert.False(t, exists(t, db, logoRowQuery))
		assert.False(t, exists(t, db, objectKeyQuery))
		assert.True(t, exists(t, db, contentQuery))
	})

	t.Run("adds and removes the guard of issued invoices", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		assert.True(t, exists(t, db, finalInvoicesQuery))
		provider, err := newProvider(db)
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), beforeIssuing)
		require.NoError(t, err)

		assert.False(t, exists(t, db, finalInvoicesQuery))
		assert.False(t, exists(t, db, finalFunctionsQuery))
		require.NoError(t, Migrate(t.Context(), db))
		assert.True(t, exists(t, db, finalInvoicesQuery))
	})

	t.Run("creates the Italian vat rates once", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))

		var rates []string
		require.NoError(t, db.SelectContext(t.Context(), &rates,
			"SELECT percentage || ' ' || description FROM vat_rates ORDER BY percentage DESC"))

		assert.Equal(t, []string{
			"2200 Aliquota ordinaria", "1000 Aliquota ridotta 10%", "500 Aliquota ridotta 5%", "400 Aliquota minima 4%",
		}, rates)
	})

	t.Run("moves the days of customers to terms, down and up again", func(t *testing.T) {
		db, provider := beforeTerms(t, seededCustomers,
			"INSERT INTO settings (key, value) VALUES ('payment_terms_days', '45')")
		terms := []string{
			"Pagamento immediato:0:false", "30 giorni:30:false", "60 giorni:60:false", "90 giorni:90:false",
			"1 giorno:1:false", "45 giorni:45:true",
			"30 giorni fine mese:30:false", "60 giorni fine mese:60:false", "90 giorni fine mese:90:false",
		}
		linked := []string{"a:0", "b:1", "c:30", "d:45", "e:-"}

		require.NoError(t, Migrate(t.Context(), db))

		assert.Equal(t, terms, column(t, db, termsQuery))
		assert.Equal(t, linked, column(t, db, linkedQuery))
		assert.False(t, exists(t, db, daysColumnQuery))
		assert.Empty(t, column(t, db, termSettingQuery))
		assert.Equal(t, []string{"2200"}, column(t, db, defaultRateQuery))

		_, err := provider.DownTo(t.Context(), beforeDefaultRate)
		require.NoError(t, err)

		assert.Equal(t, []string{"a:0", "b:1", "c:30", "d:45", "e:-"}, column(t, db, restoredQuery))
		assert.Equal(t, []string{"45"}, column(t, db, termSettingQuery))
		assert.False(t, exists(t, db, paymentTermsQuery))
		assert.False(t, exists(t, db, defaultRateColumnQuery))
		_, err = db.ExecContext(t.Context(), "UPDATE customers SET payment_terms_days = 366")
		require.ErrorContains(t, err, "payment_terms_days_check")
		require.NoError(t, Migrate(t.Context(), db))
		assert.Equal(t, terms, column(t, db, termsQuery))
		assert.Equal(t, linked, column(t, db, linkedQuery))
	})

	t.Run("a stored setting of 30 days is not written back", func(t *testing.T) {
		db, provider := beforeTerms(t, "INSERT INTO settings (key, value) VALUES ('payment_terms_days', '30')")

		require.NoError(t, Migrate(t.Context(), db))

		assert.Equal(t, []string{"30 giorni"},
			column(t, db, "SELECT description FROM payment_terms WHERE is_default"))
		_, err := provider.DownTo(t.Context(), beforeDefaultRate)
		require.NoError(t, err)
		assert.Empty(t, column(t, db, termSettingQuery))
	})

	t.Run("an invalid stored setting is ignored", func(t *testing.T) {
		db, _ := beforeTerms(t, "INSERT INTO settings (key, value) VALUES ('payment_terms_days', '999')")

		require.NoError(t, Migrate(t.Context(), db))

		assert.True(t, exists(t, db, "SELECT count(*) = 7 FROM payment_terms"))
		assert.Equal(t, []string{"30 giorni"},
			column(t, db, "SELECT description FROM payment_terms WHERE is_default"))
		assert.Empty(t, column(t, db, termSettingQuery))
	})

	t.Run("a stored setting that is no number is ignored", func(t *testing.T) {
		db, _ := beforeTerms(t, `INSERT INTO settings (key, value) VALUES ('payment_terms_days', '"45"')`)

		require.NoError(t, Migrate(t.Context(), db))

		assert.True(t, exists(t, db, "SELECT count(*) = 7 FROM payment_terms"))
		assert.True(t, exists(t, db, "SELECT days = 30 FROM payment_terms WHERE is_default"))
	})

	t.Run("without a stored setting the default is 30 days", func(t *testing.T) {
		db, _ := beforeTerms(t)

		require.NoError(t, Migrate(t.Context(), db))

		assert.True(t, exists(t, db, "SELECT count(*) = 7 FROM payment_terms"))
		assert.True(t, exists(t, db, "SELECT days = 30 FROM payment_terms WHERE is_default"))
	})

	t.Run("the statements of the payment terms can run again", func(t *testing.T) {
		db, _ := beforeTerms(t, seededCustomers)
		require.NoError(t, Migrate(t.Context(), db))
		terms := column(t, db, termsQuery)

		for _, statement := range upStatements(t, "00018_create_payment_terms.sql") {
			_, err := db.ExecContext(t.Context(), statement)
			require.NoError(t, err)
		}

		assert.Equal(t, terms, column(t, db, termsQuery))
	})

	t.Run("adds the end of month terms", func(t *testing.T) {
		db := beforeMonthEnd(t)

		require.NoError(t, Migrate(t.Context(), db))

		assert.Equal(t, []string{
			"Pagamento immediato:0:false:false", "30 giorni:30:false:true", "60 giorni:60:false:false",
			"90 giorni:90:false:false", "30 giorni fine mese:30:true:false", "60 giorni fine mese:60:true:false",
			"90 giorni fine mese:90:true:false",
		}, column(t, db, monthlyTermsQuery))
		assert.True(t, exists(t, db, "SELECT bool_and(archived_at IS NULL) FROM payment_terms"))
		assert.True(t, exists(t, db, endOfMonthCheckQuery))
	})

	t.Run("leaves a term of the same name as it is", func(t *testing.T) {
		db := beforeMonthEnd(t, "INSERT INTO payment_terms (description, days) VALUES ('30 GIORNI Fine Mese', 45)")
		kept := column(t, db, keptTermsQuery)

		require.NoError(t, Migrate(t.Context(), db))

		assert.Equal(t, kept, column(t, db, keptTermsQuery))
		assert.Equal(t, []string{"30 GIORNI Fine Mese:45:false:false"},
			column(t, db, "SELECT description || ':' || days || ':' || end_of_month || ':' || is_default "+
				"FROM payment_terms WHERE lower(description) = '30 giorni fine mese'"))
		assert.True(t, exists(t, db, "SELECT count(*) = 2 FROM payment_terms WHERE end_of_month"))
	})

	t.Run("leaves terms, default and customers unchanged", func(t *testing.T) {
		db := beforeMonthEnd(t,
			"UPDATE payment_terms SET is_default = false",
			"UPDATE payment_terms SET is_default = true WHERE days = 60",
			"INSERT INTO customers (kind, name, payment_term_id) VALUES ('business', 'a', 4), ('business', 'b', NULL)")
		terms := column(t, db, keptTermsQuery)
		customers := column(t, db, keptCustomersQuery)

		require.NoError(t, Migrate(t.Context(), db))

		assert.Equal(t, terms, column(t, db, keptTermsQuery))
		assert.Equal(t, customers, column(t, db, keptCustomersQuery))
	})

	t.Run("the statements of the end of month terms can run again", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		terms := column(t, db, monthlyTermsQuery)
		content, err := migrationsFS.ReadFile("migrations/00019_add_end_of_month_terms.sql")
		require.NoError(t, err)
		up, _, found := strings.Cut(string(content), "-- +goose Down")
		require.True(t, found)

		_, err = db.ExecContext(t.Context(), up)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), up)
		require.NoError(t, err)

		assert.Equal(t, terms, column(t, db, monthlyTermsQuery))
	})

	t.Run("end of month wants whole months and is off unless given", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))

		_, err := db.ExecContext(t.Context(),
			"INSERT INTO payment_terms (description, days, end_of_month) VALUES ('x', 45, true)")
		require.ErrorContains(t, err, "payment_terms_end_of_month_in_months")
		_, err = db.ExecContext(t.Context(), "INSERT INTO payment_terms (description, days) VALUES ('y', 45)")
		require.NoError(t, err)

		assert.True(t, exists(t, db, "SELECT NOT end_of_month FROM payment_terms WHERE description = 'y'"))
	})

	t.Run("down is refused with an end of month default and changes nothing", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		_, err := db.ExecContext(t.Context(), `
			UPDATE payment_terms SET is_default = false;
			UPDATE payment_terms SET is_default = true WHERE end_of_month AND days = 30;`)
		require.NoError(t, err)
		terms := column(t, db, monthlyTermsQuery)
		provider, err := newProvider(db)
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), beforeEndOfMonth)

		require.ErrorContains(t, err, "the default payment term is an end of month term")
		assert.Equal(t, terms, column(t, db, monthlyTermsQuery))
		assert.True(t, exists(t, db, endOfMonthCheckQuery))
	})

	t.Run("down is refused with a customer on an end of month term and changes nothing", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		_, err := db.ExecContext(t.Context(), `INSERT INTO customers (kind, name, payment_term_id)
			SELECT 'business', 'a', id FROM payment_terms WHERE end_of_month AND days = 60`)
		require.NoError(t, err)
		terms := column(t, db, monthlyTermsQuery)
		provider, err := newProvider(db)
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), beforeEndOfMonth)

		require.ErrorContains(t, err, "customers use an end of month payment term")
		assert.Equal(t, terms, column(t, db, monthlyTermsQuery))
		assert.True(t, exists(t, db, endOfMonthCheckQuery))
	})

	t.Run("removes the end of month terms going down and adds them going up", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		provider, err := newProvider(db)
		require.NoError(t, err)

		_, err = provider.DownTo(t.Context(), beforeEndOfMonth)
		require.NoError(t, err)

		assert.False(t, exists(t, db, endOfMonthColumnQuery))
		assert.False(t, exists(t, db, endOfMonthCheckQuery))
		assert.True(t, exists(t, db, "SELECT count(*) = 4 FROM payment_terms"))
		content, err := migrationsFS.ReadFile("migrations/00019_add_end_of_month_terms.sql")
		require.NoError(t, err)
		_, down, found := strings.Cut(string(content), "-- +goose Down")
		require.True(t, found)
		_, err = db.ExecContext(t.Context(), down)
		require.NoError(t, err)
		require.NoError(t, Migrate(t.Context(), db))
		assert.True(t, exists(t, db, "SELECT count(*) = 3 FROM payment_terms WHERE end_of_month"))
		assert.True(t, exists(t, db, "SELECT count(*) = 7 FROM payment_terms"))
	})

	t.Run("the default rate is the highest without one of 22", func(t *testing.T) {
		db, _ := beforeTerms(t, "UPDATE vat_rates SET archived_at = now() WHERE percentage = 2200")

		require.NoError(t, Migrate(t.Context(), db))

		assert.Equal(t, []string{"1000"}, column(t, db, defaultRateQuery))
	})

	t.Run("no default rate when every rate is archived, down and up again", func(t *testing.T) {
		db, provider := beforeTerms(t, "UPDATE vat_rates SET archived_at = now()")

		require.NoError(t, Migrate(t.Context(), db))

		assert.Empty(t, column(t, db, defaultRateQuery))
		_, err := provider.DownTo(t.Context(), beforeDefaultRate)
		require.NoError(t, err)
		require.NoError(t, Migrate(t.Context(), db))
		assert.Empty(t, column(t, db, defaultRateQuery))
	})

	t.Run("search wants every word without case, accents or wildcards", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))

		var found []bool
		require.NoError(t, db.SelectContext(t.Context(), &found,
			`SELECT contains_all_words(document, words) FROM (VALUES
				(1, 'Caffè in grani', 'GRANI caffe'), (2, 'Caffe', 'CAFFÈ'), (3, 'abc', ''), (4, 'abc', '   '),
				(5, 'Caffè in grani', 'grani latte'), (6, 'abc', '%'), (7, 'abc', '_'), (8, 'abc', 'a\c'),
				(9, '50% a_b c\d', '% _ \'), (10, 'Caffè in grani', U&'grani\00A0caffe\00A0')
			) AS t(position, document, words) ORDER BY position`))

		assert.Equal(t, []bool{true, true, true, true, false, false, false, false, true, true}, found)
	})

	t.Run("italian collation sorts accented names", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))

		var names []string
		require.NoError(t, db.SelectContext(t.Context(), &names,
			"SELECT name FROM (VALUES ('elmo'), ('Èlite'), ('elica')) AS t(name) ORDER BY name COLLATE italian"))

		assert.Equal(t, []string{"elica", "Èlite", "elmo"}, names)
	})
}

func TestCheckMigrated(t *testing.T) {
	t.Run("refuses an empty database without writing to it", func(t *testing.T) {
		db := emptyDatabase(t)

		require.ErrorIs(t, CheckMigrated(t.Context(), db), apperr.ErrConflict)

		assert.False(t, exists(t, db, versionTableQuery))
	})

	t.Run("refuses a database with a pending migration", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		provider, err := newProvider(db)
		require.NoError(t, err)
		_, err = provider.DownTo(t.Context(), 0)
		require.NoError(t, err)

		require.ErrorIs(t, CheckMigrated(t.Context(), db), apperr.ErrConflict)
	})

	t.Run("accepts a migrated database", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))

		require.NoError(t, CheckMigrated(t.Context(), db))
	})

	t.Run("accepts a database ahead of the binary", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		_, err := db.ExecContext(t.Context(),
			"INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, true)")
		require.NoError(t, err)

		require.NoError(t, CheckMigrated(t.Context(), db))
		require.NoError(t, Migrate(t.Context(), db))
	})

	t.Run("does not wait for the migration lock", func(t *testing.T) {
		db := emptyDatabase(t)
		require.NoError(t, Migrate(t.Context(), db))
		locker, err := lock.NewPostgresSessionLocker()
		require.NoError(t, err)
		conn, err := db.Conn(t.Context())
		require.NoError(t, err)
		require.NoError(t, locker.SessionLock(t.Context(), conn))
		t.Cleanup(func() {
			require.NoError(t, locker.SessionUnlock(context.Background(), conn))
			require.NoError(t, conn.Close())
		})
		ctx, cancel := context.WithTimeout(t.Context(), checkTimeout)
		defer cancel()

		require.NoError(t, CheckMigrated(ctx, db))
	})
}
