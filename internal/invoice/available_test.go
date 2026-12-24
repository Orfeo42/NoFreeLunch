package invoice_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func assertAvailable(t *testing.T, service *invoice.Service, orderID, invoiceID int64, quantities ...string) {
	t.Helper()
	lines, err := service.InvoiceableLines(t.Context(), orderID, invoiceID)
	require.NoError(t, err)
	found := make([]string, 0, len(lines))
	for _, line := range lines {
		found = append(found, line.AvailableQuantity.String())
	}
	assert.Equal(t, quantities, found)
}

func TestInvoiceableLines(t *testing.T) {
	db := testdb.New(t)

	t.Run("what a new draft may take and what a draft may hold", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("10"), ordered("5"))
		first := create(t, service, from(source, linked(source.Lines[0], "4")))
		create(t, service, from(source, linked(source.Lines[0], "3")))

		lines, err := service.InvoiceableLines(t.Context(), source.ID, 0)

		require.NoError(t, err)
		assert.Equal(t, source.Lines[0].ID, lines[0].OrderLineID)
		assert.Equal(t, source.Lines[1].ID, lines[1].OrderLineID)
		assertAvailable(t, service, source.ID, 0, "3", "5")
		assertAvailable(t, service, source.ID, first.ID, "7", "5")
	})

	t.Run("a closed order", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("10"), ordered("5"))
		created := create(t, service, from(source, linked(source.Lines[0], "4")))
		closeOrder(t, db, source.ID)

		assertAvailable(t, service, source.ID, 0, "0", "0")
		assertAvailable(t, service, source.ID, created.ID, "4", "0")
	})

	t.Run("a cancelled order", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		_, err := order.NewService(db).Cancel(t.Context(), source.ID)
		require.NoError(t, err)

		assertAvailable(t, service, source.ID, 0, "0")
	})

	t.Run("an unknown order", func(t *testing.T) {
		_, err := reset(t, db).InvoiceableLines(t.Context(), unknownID, 0)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("an invoice that is no draft of the order", func(t *testing.T) {
		service := reset(t, db)
		source, other := place(t, db, ordered("5")), place(t, db, ordered("5"))
		elsewhere := create(t, service, from(other, free("1")))
		alone := create(t, service, draft(free("1")))

		_, ofAnother := service.InvoiceableLines(t.Context(), source.ID, elsewhere.ID)
		_, withoutOrder := service.InvoiceableLines(t.Context(), source.ID, alone.ID)
		_, unknown := service.InvoiceableLines(t.Context(), source.ID, unknownID)

		require.ErrorIs(t, ofAnother, apperr.ErrNotFound)
		require.ErrorIs(t, withoutOrder, apperr.ErrNotFound)
		require.ErrorIs(t, unknown, apperr.ErrNotFound)
	})

	t.Run("an invoice that is issued or cancelled", func(t *testing.T) {
		service := ready(t, db)
		source := place(t, db, ordered("10"))
		made := create(t, service, from(source, linked(source.Lines[0], "4")))

		issue(t, service, made.ID, 1)
		_, issued := service.InvoiceableLines(t.Context(), source.ID, made.ID)
		assertAvailable(t, service, source.ID, 0, "6")
		cancel(t, service, made.ID)
		_, cancelled := service.InvoiceableLines(t.Context(), source.ID, made.ID)

		require.ErrorIs(t, issued, apperr.ErrInvoiceNotDraft)
		require.ErrorIs(t, cancelled, apperr.ErrInvoiceNotDraft)
		assertAvailable(t, service, source.ID, 0, "10")
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).InvoiceableLines(t.Context(), 1, 0)

		require.Error(t, err)
	})
}
