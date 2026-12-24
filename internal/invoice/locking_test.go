package invoice_test

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	readTimeout = 5 * time.Second
	holdOrder   = "SELECT id FROM orders FOR UPDATE"
	holdInvoice = `WITH made AS (
			INSERT INTO invoices (order_id, customer_id, invoice_date, due_date, gross_cents)
			VALUES (1, 1, DATE '2026-03-10', DATE '2026-04-09', 1464) RETURNING id
		)
		INSERT INTO invoice_lines (invoice_id, order_line_id, position, description, quantity, net_unit_price,
			vat_rate_id)
		SELECT id, 1, 0, 'Widget', 6000, 20000, 1 FROM made`
	lowerQuantity = "UPDATE order_lines SET quantity = 5000"
	cancelHeld    = "UPDATE orders SET cancelled_at = now()"
)

func hold(t *testing.T, db *sqlx.DB, statement string) *sqlx.Tx {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), holdOrder)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), statement)
	require.NoError(t, err)
	return tx
}

func TestOrderLock(t *testing.T) {
	db := testdb.New(t)

	t.Run("an invoice waits for another invoice", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		holder := hold(t, db, holdInvoice)
		done := make(chan error, 1)
		go func() {
			_, err := service.Create(t.Context(), from(source, linked(source.Lines[0], "6")), 0)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.lines[0].quantity", apperr.FieldMoreThanRemaining))
	})

	t.Run("an invoice waits for an order edit", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		holder := hold(t, db, lowerQuantity)
		done := make(chan error, 1)
		go func() {
			_, err := service.Create(t.Context(), from(source, linked(source.Lines[0], "6")), 0)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.lines[0].quantity", apperr.FieldMoreThanRemaining))
	})

	t.Run("reading what is left waits for nobody", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		made := create(t, service, from(source, linked(source.Lines[0], "4")))
		holder := hold(t, db, "SELECT id FROM invoices FOR UPDATE")
		ctx, stop := context.WithTimeout(t.Context(), readTimeout)
		defer stop()

		lines, err := service.InvoiceableLines(ctx, source.ID, made.ID)

		require.NoError(t, err)
		assert.Equal(t, "10", lines[0].AvailableQuantity.String())
		require.NoError(t, holder.Rollback())
	})

	t.Run("an order edit waits for an invoice", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		reset(t, db)
		source := place(t, db, ordered("10"))
		holder := hold(t, db, holdInvoice)
		done := make(chan error, 1)
		go func() {
			line := ordered("5")
			line.ID = &source.Lines[0].ID
			_, err := order.NewService(db).Update(t.Context(), source.ID, orderDraft(line), 1)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.lines[0].quantity", apperr.FieldBelowInvoiced))
	})

	t.Run("a cancel waits for an invoice", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		reset(t, db)
		source := place(t, db, ordered("10"))
		holder := hold(t, db, holdInvoice)
		done := make(chan error, 1)
		go func() {
			_, err := order.NewService(db).Cancel(t.Context(), source.ID)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrOrderInvoiced)
		assert.Equal(t, order.StatusPartlyInvoiced, reread(t, db, source.ID).Status)
	})

	t.Run("an invoice waits for a cancel", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		holder := hold(t, db, cancelHeld)
		done := make(chan error, 1)
		go func() {
			_, err := service.Create(t.Context(), from(source, linked(source.Lines[0], "6")), 0)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrOrderNotOpen)
	})
}
