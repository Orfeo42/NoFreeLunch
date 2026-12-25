package postgres

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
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
)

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
