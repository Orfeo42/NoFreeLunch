package order_test

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func prepared(t *testing.T, db *sqlx.DB) (*order.Service, order.Order) {
	t.Helper()
	service := reset(t, db)
	return service, create(t, service, draft(line("5", "1", 1)))
}

func assertActions(t *testing.T, service *order.Service, id int64, status order.Status, actions ...order.Action) {
	t.Helper()
	found, err := service.Get(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, status, found.Status)
	assert.Equal(t, append([]order.Action{}, actions...), found.Actions)
}

func closeIt(t *testing.T, service *order.Service, id int64) order.Order {
	t.Helper()
	closed, err := service.Close(t.Context(), id)
	require.NoError(t, err)
	return closed
}

func TestActions(t *testing.T) {
	db := testdb.New(t)

	t.Run("open", func(t *testing.T) {
		service, made := prepared(t, db)

		assertActions(t, service, made.ID, order.StatusOpen,
			order.ActionCancel, order.ActionEdit, order.ActionInvoice)
		_, closed := service.Close(t.Context(), made.ID)
		require.ErrorIs(t, closed, apperr.ErrConflict)
		_, err := service.Reopen(t.Context(), made.ID)
		require.NoError(t, err)
		assertActions(t, service, made.ID, order.StatusOpen,
			order.ActionCancel, order.ActionEdit, order.ActionInvoice)
	})

	t.Run("open with an invoice of free lines only", func(t *testing.T) {
		service, made := prepared(t, db)
		billFreely(t, db, made)

		assertActions(t, service, made.ID, order.StatusOpen,
			order.ActionClose, order.ActionEdit, order.ActionInvoice)
		_, cancelled := service.Cancel(t.Context(), made.ID)
		require.ErrorIs(t, cancelled, apperr.ErrOrderInvoiced)
		assert.Equal(t, order.StatusClosed, closeIt(t, service, made.ID).Status)
	})

	t.Run("partly invoiced", func(t *testing.T) {
		service, made := prepared(t, db)
		bill(t, db, made, 0, "2")

		assertActions(t, service, made.ID, order.StatusPartlyInvoiced,
			order.ActionClose, order.ActionEdit, order.ActionInvoice)
		_, cancelled := service.Cancel(t.Context(), made.ID)
		require.ErrorIs(t, cancelled, apperr.ErrOrderInvoiced)
	})

	t.Run("invoiced", func(t *testing.T) {
		service, made := prepared(t, db)
		bill(t, db, made, 0, "5")

		assertActions(t, service, made.ID, order.StatusInvoiced, order.ActionEdit)
		_, cancelled := service.Cancel(t.Context(), made.ID)
		_, closed := service.Close(t.Context(), made.ID)
		_, reopened := service.Reopen(t.Context(), made.ID)
		require.ErrorIs(t, cancelled, apperr.ErrOrderInvoiced)
		require.ErrorIs(t, closed, apperr.ErrConflict)
		require.NoError(t, reopened)
	})

	t.Run("closed with invoices", func(t *testing.T) {
		service, made := prepared(t, db)
		bill(t, db, made, 0, "2")
		closed := closeIt(t, service, made.ID)

		assert.Equal(t, []order.Action{order.ActionReopen}, closed.Actions)
		_, cancelled := service.Cancel(t.Context(), made.ID)
		_, edited := service.Update(t.Context(), made.ID, draft(line("5", "1", 1)), closed.Version)
		require.ErrorIs(t, cancelled, apperr.ErrOrderInvoiced)
		require.ErrorIs(t, edited, apperr.ErrOrderNotOpen)
		assert.Equal(t, closed, closeIt(t, service, made.ID))
	})

	t.Run("closed with no invoice left", func(t *testing.T) {
		service, made := prepared(t, db)
		billFreely(t, db, made)
		closeIt(t, service, made.ID)
		require.NoError(t, newInvoices(db).Delete(t.Context(), 1))

		assertActions(t, service, made.ID, order.StatusClosed, order.ActionReopen)
		_, cancelled := service.Cancel(t.Context(), made.ID)
		require.ErrorIs(t, cancelled, apperr.ErrOrderNotOpen)
		reopened, err := service.Reopen(t.Context(), made.ID)
		require.NoError(t, err)
		assert.Equal(t, []order.Action{order.ActionCancel, order.ActionEdit, order.ActionInvoice}, reopened.Actions)
	})

	t.Run("cancelled", func(t *testing.T) {
		service, made := prepared(t, db)
		cancelled, err := service.Cancel(t.Context(), made.ID)
		require.NoError(t, err)

		assert.Equal(t, []order.Action{}, cancelled.Actions)
		again, err := service.Cancel(t.Context(), made.ID)
		require.NoError(t, err)
		assert.Equal(t, cancelled, again)
		_, closed := service.Close(t.Context(), made.ID)
		_, reopened := service.Reopen(t.Context(), made.ID)
		_, edited := service.Update(t.Context(), made.ID, draft(line("5", "1", 1)), cancelled.Version)
		require.ErrorIs(t, closed, apperr.ErrOrderNotOpen)
		require.ErrorIs(t, reopened, apperr.ErrOrderNotOpen)
		require.ErrorIs(t, edited, apperr.ErrOrderNotOpen)
	})
}

func lockedForInvoicing(t *testing.T, db *sqlx.DB, id int64) order.InvoicingState {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	state, err := order.LockForInvoicing(t.Context(), tx, id)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	return state
}

func TestLockForInvoicing(t *testing.T) {
	db := testdb.New(t)

	t.Run("customer, openness and lines in position order", func(t *testing.T) {
		service := reset(t, db)
		made := create(t, service, draft(line("5", "1", 1), line("7", "1", 1)))
		bill(t, db, made, 1, "2")

		state := lockedForInvoicing(t, db, made.ID)

		assert.True(t, state.Found)
		assert.True(t, state.Open)
		assert.Equal(t, int64(1), state.CustomerID)
		require.Len(t, state.Lines, 2)
		assert.Equal(t, []int64{state.Lines[0].ID, state.Lines[1].ID}, lineIDs(made))
		assert.Equal(t, "7", state.Lines[1].Quantity.String())
		assert.Equal(t, "2", state.Lines[1].Invoiced.String())
	})

	t.Run("a cancelled order is not open", func(t *testing.T) {
		service, made := prepared(t, db)
		_, err := service.Cancel(t.Context(), made.ID)
		require.NoError(t, err)

		state := lockedForInvoicing(t, db, made.ID)

		assert.True(t, state.Found)
		assert.False(t, state.Open)
	})

	t.Run("an unknown order", func(t *testing.T) {
		reset(t, db)

		assert.Equal(t, order.InvoicingState{}, lockedForInvoicing(t, db, unknownID))
	})
}
