package order_test

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/paymentterm"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func newInvoices(db *sqlx.DB) *invoice.Service {
	config := settings.NewService(db)
	return invoice.NewService(db, customers(db), paymentterm.NewService(db), stock.NewService(db, config, time.Now))
}

func bill(t *testing.T, db *sqlx.DB, source order.Order, position int, quantity string) {
	t.Helper()
	made := invoice.LineDraft{Draft: documentline.Draft{
		ProductID: source.Lines[position].ProductID, Description: "Widget", Quantity: quantity,
		NetUnitPrice: "1", VatRateID: 1,
	}}
	made.OrderLineID = &source.Lines[position].ID
	_, err := newInvoices(db).Create(t.Context(), invoice.Draft{
		Kind: invoice.KindInvoice, OrderID: &source.ID, CustomerID: source.CustomerID, Date: today, DueDate: new(today),
		Lines: []invoice.LineDraft{made},
	}, 0)
	require.NoError(t, err)
}

func billFreely(t *testing.T, db *sqlx.DB, source order.Order) {
	t.Helper()
	_, err := newInvoices(db).Create(t.Context(), invoice.Draft{
		Kind: invoice.KindInvoice, OrderID: &source.ID, CustomerID: source.CustomerID, Date: today, DueDate: new(today),
		Lines: []invoice.LineDraft{{Draft: documentline.Draft{
			Description: "Transport", Quantity: "1", NetUnitPrice: "1", VatRateID: 1,
		}}},
	}, 0)
	require.NoError(t, err)
}

func TestInvoicedStatus(t *testing.T) {
	db := testdb.New(t)
	service := reset(t, db)
	open := create(t, service, draft(line("5", "1", 1)))
	partly := create(t, service, draft(line("5", "1", 1), line("5", "1", 1)))
	complete := create(t, service, draft(line("5", "1", 1)))
	closed := create(t, service, draft(line("5", "1", 1)))
	cancelled := create(t, service, draft(line("5", "1", 1)))
	bill(t, db, partly, 0, "5")
	bill(t, db, complete, 0, "5")
	bill(t, db, closed, 0, "1")
	_, err := service.Close(t.Context(), closed.ID)
	require.NoError(t, err)
	_, err = service.Cancel(t.Context(), cancelled.ID)
	require.NoError(t, err)

	t.Run("open", func(t *testing.T) {
		asked := filter()
		asked.Status = order.StatusOpen

		assertListed(t, service, asked, 1, open.ID)
	})

	t.Run("partly invoiced", func(t *testing.T) {
		asked := filter()
		asked.Status = order.StatusPartlyInvoiced

		assertListed(t, service, asked, 1, partly.ID)
	})

	t.Run("invoiced", func(t *testing.T) {
		asked := filter()
		asked.Status = order.StatusInvoiced

		assertListed(t, service, asked, 1, complete.ID)
	})

	t.Run("to invoice is open and partly invoiced", func(t *testing.T) {
		asked := filter()
		asked.Status = order.StatusToInvoice

		assertListed(t, service, asked, 2, partly.ID, open.ID)
	})

	t.Run("closed", func(t *testing.T) {
		asked := filter()
		asked.Status = order.StatusClosed

		assertListed(t, service, asked, 1, closed.ID)
	})

	t.Run("cancelled", func(t *testing.T) {
		asked := filter()
		asked.Status = order.StatusCancelled

		assertListed(t, service, asked, 1, cancelled.ID)
	})
}

func TestClose(t *testing.T) {
	db := testdb.New(t)

	t.Run("closes once and reopens once", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("5", "1", 1)))
		bill(t, db, created, 0, "2")

		closed, err := service.Close(t.Context(), created.ID)
		require.NoError(t, err)
		again, err := service.Close(t.Context(), created.ID)
		require.NoError(t, err)
		reopened, err := service.Reopen(t.Context(), created.ID)
		require.NoError(t, err)
		unchanged, err := service.Reopen(t.Context(), created.ID)

		require.NoError(t, err)
		assert.Equal(t, order.StatusClosed, closed.Status)
		assert.Equal(t, "3", closed.Lines[0].RemainingQuantity.String())
		assert.Equal(t, int64(2), closed.Version)
		assert.Equal(t, closed, again)
		assert.Equal(t, order.StatusPartlyInvoiced, reopened.Status)
		assert.Equal(t, int64(3), reopened.Version)
		assert.Equal(t, reopened, unchanged)
	})

	t.Run("nothing invoiced", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("5", "1", 1)))

		_, err := service.Close(t.Context(), created.ID)

		require.ErrorIs(t, err, apperr.ErrConflict)
	})

	t.Run("nothing remaining", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("5", "1", 1)))
		bill(t, db, created, 0, "5")

		_, err := service.Close(t.Context(), created.ID)

		require.ErrorIs(t, err, apperr.ErrConflict)
	})

	t.Run("a cancelled order", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, dated(today))
		_, err := service.Cancel(t.Context(), created.ID)
		require.NoError(t, err)

		_, closed := service.Close(t.Context(), created.ID)
		_, reopened := service.Reopen(t.Context(), created.ID)

		require.ErrorIs(t, closed, apperr.ErrOrderNotOpen)
		require.ErrorIs(t, reopened, apperr.ErrOrderNotOpen)
	})

	t.Run("an unknown order", func(t *testing.T) {
		service := reset(t, db)

		_, closed := service.Close(t.Context(), unknownID)
		_, reopened := service.Reopen(t.Context(), unknownID)

		require.ErrorIs(t, closed, apperr.ErrNotFound)
		require.ErrorIs(t, reopened, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := order.NewService(closed).Close(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestInvoicedOrder(t *testing.T) {
	db := testdb.New(t)

	t.Run("cannot be cancelled", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("5", "1", 1)))
		bill(t, db, created, 0, "1")

		_, err := service.Cancel(t.Context(), created.ID)

		require.ErrorIs(t, err, apperr.ErrOrderInvoiced)
	})

	t.Run("cannot be cancelled with free lines only", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("5", "1", 1)))
		billFreely(t, db, created)

		_, err := service.Cancel(t.Context(), created.ID)

		require.ErrorIs(t, err, apperr.ErrOrderInvoiced)
	})

	t.Run("keeps its customer", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("5", "1", 1)))
		billFreely(t, db, created)
		changed := draft(keeping(created.Lines[0].ID, line("5", "1", 1)))
		changed.CustomerID = addCustomer(t, db, "Zeta Example")

		_, err := service.Update(t.Context(), created.ID, changed, 1)

		assertFields(t, err, field("body.customer_id", apperr.FieldInUse))
	})

	t.Run("a closed order cannot change", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("5", "1", 1)))
		bill(t, db, created, 0, "1")
		_, err := service.Close(t.Context(), created.ID)
		require.NoError(t, err)

		_, err = service.Update(t.Context(), created.ID, draft(line("5", "1", 1)), 2)

		require.ErrorIs(t, err, apperr.ErrOrderNotOpen)
	})

	t.Run("lowers a line down to what is invoiced", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("5", "1", 1), line("5", "1", 1)))
		bill(t, db, created, 0, "3")

		saved, err := service.Update(t.Context(), created.ID, draft(keeping(created.Lines[0].ID, line("3", "1", 1))), 1)

		require.NoError(t, err)
		assert.Equal(t, order.StatusInvoiced, saved.Status)
	})

	t.Run("cannot go below the invoiced quantity or change the product", func(t *testing.T) {
		service := reset(t, db)
		widget := addProduct(t, db, "W-1", product.KindGoods)
		gadget := addProduct(t, db, "G-1", product.KindGoods)
		created := create(t, service, draft(of(widget, line("5", "1", 1))))
		bill(t, db, created, 0, "3")

		_, err := service.Update(t.Context(), created.ID,
			draft(keeping(created.Lines[0].ID, of(gadget, line("2", "1", 1)))), 1)

		assertFields(t, err,
			field("body.lines[0].quantity", apperr.FieldBelowInvoiced),
			field("body.lines[0].product_id", apperr.FieldInUse),
		)
	})

	t.Run("cannot leave an invoiced line out", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("5", "1", 1), line("5", "1", 1)))
		bill(t, db, created, 0, "1")
		bill(t, db, created, 1, "1")

		_, err := service.Update(t.Context(), created.ID, draft(line("5", "1", 1)), 1)

		assertFields(t, err, field("body.lines", apperr.FieldInUse))
	})
}
