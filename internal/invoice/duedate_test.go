package invoice_test

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/paymentterm"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil/testparty"
)

const (
	termOfZeroDays = 1
	termOf30Days   = 2
	termOf60Days   = 3

	termOf30DaysEndOfMonth = 5
	termOf60DaysEndOfMonth = 6
)

func withTerm(t *testing.T, db *sqlx.DB, termID int64) int64 {
	t.Helper()
	details := testparty.Customer("Terms Example")
	details.PaymentTermID = new(termID)
	created, err := customers(db).Create(t.Context(), details, 0)
	require.NoError(t, err)
	return created.ID
}

func undated(customerID int64) invoice.Draft {
	made := draft(free("1"))
	made.CustomerID, made.DueDate = customerID, nil
	return made
}

func defaultTerm(t *testing.T, db *sqlx.DB, days int) paymentterm.PaymentTerm {
	t.Helper()
	terms := paymentterm.NewService(db)
	made, err := terms.Create(t.Context(), paymentterm.Draft{Description: t.Name(), Days: days}, 0)
	require.NoError(t, err)
	chosen, err := terms.SetDefault(t.Context(), made.ID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := terms.SetDefault(context.Background(), termOf30Days)
		require.NoError(t, err)
	})
	return chosen
}

func TestProposedDueDate(t *testing.T) {
	db := testdb.New(t)

	t.Run("the terms of the customer", func(t *testing.T) {
		service := reset(t, db)

		proposed, err := service.ProposedDueDate(t.Context(), withTerm(t, db, termOf60Days), today)

		require.NoError(t, err)
		assert.Equal(t, invoice.ProposedDueDate{DueDate: "2026-05-09", Days: 60, Source: invoice.DueDateFromCustomer}, proposed)
	})

	t.Run("terms of zero days", func(t *testing.T) {
		service := reset(t, db)

		proposed, err := service.ProposedDueDate(t.Context(), withTerm(t, db, termOfZeroDays), today)

		require.NoError(t, err)
		assert.Equal(t, invoice.ProposedDueDate{DueDate: today, Days: 0, Source: invoice.DueDateFromCustomer}, proposed)
	})

	t.Run("the default without customer terms", func(t *testing.T) {
		service := reset(t, db)
		defaultTerm(t, db, 10)

		proposed, err := service.ProposedDueDate(t.Context(), 1, today)

		require.NoError(t, err)
		assert.Equal(t, invoice.ProposedDueDate{DueDate: "2026-03-20", Days: 10, Source: invoice.DueDateFromDefault}, proposed)
	})

	t.Run("an archived term of the customer", func(t *testing.T) {
		service := reset(t, db)
		terms := paymentterm.NewService(db)
		made, err := terms.Create(t.Context(), paymentterm.Draft{Description: t.Name(), Days: 45}, 0)
		require.NoError(t, err)
		buyer := withTerm(t, db, made.ID)
		_, err = terms.Archive(t.Context(), made.ID)
		require.NoError(t, err)

		proposed, err := service.ProposedDueDate(t.Context(), buyer, today)

		require.NoError(t, err)
		assert.Equal(t, invoice.ProposedDueDate{DueDate: "2026-04-24", Days: 45, Source: invoice.DueDateFromCustomer}, proposed)
	})

	t.Run("follows the default when it changes", func(t *testing.T) {
		service := reset(t, db)
		before, err := service.ProposedDueDate(t.Context(), 1, today)
		require.NoError(t, err)
		defaultTerm(t, db, 15)

		after, err := service.ProposedDueDate(t.Context(), 1, today)

		require.NoError(t, err)
		assert.Equal(t, 30, before.Days)
		assert.Equal(t, invoice.ProposedDueDate{DueDate: "2026-03-25", Days: 15, Source: invoice.DueDateFromDefault}, after)
	})

	t.Run("an end of month term of the customer", func(t *testing.T) {
		service := reset(t, db)

		proposed, err := service.ProposedDueDate(t.Context(), withTerm(t, db, termOf30DaysEndOfMonth), today)

		require.NoError(t, err)
		assert.Equal(t, invoice.ProposedDueDate{
			DueDate: "2026-04-30", Days: 30, EndOfMonth: true, Source: invoice.DueDateFromCustomer,
		}, proposed)
	})

	t.Run("an end of month default", func(t *testing.T) {
		service := reset(t, db)
		terms := paymentterm.NewService(db)
		_, err := terms.SetDefault(t.Context(), termOf60DaysEndOfMonth)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := terms.SetDefault(context.Background(), termOf30Days)
			require.NoError(t, err)
		})

		proposed, err := service.ProposedDueDate(t.Context(), 1, today)

		require.NoError(t, err)
		assert.Equal(t, invoice.ProposedDueDate{
			DueDate: "2026-05-31", Days: 60, EndOfMonth: true, Source: invoice.DueDateFromDefault,
		}, proposed)
	})

	t.Run("an end of month date never after the last date", func(t *testing.T) {
		service := reset(t, db)

		proposed, err := service.ProposedDueDate(t.Context(), withTerm(t, db, termOf30DaysEndOfMonth), "2100-12-20")

		require.NoError(t, err)
		assert.Equal(t, "2100-12-31", proposed.DueDate)
	})

	t.Run("never after the last date", func(t *testing.T) {
		service := reset(t, db)

		proposed, err := service.ProposedDueDate(t.Context(), withTerm(t, db, termOf60Days), "2100-12-20")

		require.NoError(t, err)
		assert.Equal(t, "2100-12-31", proposed.DueDate)
	})

	t.Run("an unknown customer", func(t *testing.T) {
		_, err := reset(t, db).ProposedDueDate(t.Context(), unknownID, today)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("a date that is none", func(t *testing.T) {
		_, err := reset(t, db).ProposedDueDate(t.Context(), 1, "today")

		assertFields(t, err, field("query.date", apperr.FieldInvalid))
	})

	t.Run("a date beyond the limits", func(t *testing.T) {
		_, err := reset(t, db).ProposedDueDate(t.Context(), 1, "1999-12-31")

		assertFields(t, err, field("query.date", apperr.FieldOutOfRange))
	})
}

func TestDueDateLeftEmpty(t *testing.T) {
	db := testdb.New(t)

	t.Run("a customer with terms", func(t *testing.T) {
		service := reset(t, db)

		created := create(t, service, undated(withTerm(t, db, termOf60Days)))

		assert.Equal(t, new("2026-05-09"), created.DueDate)
	})

	t.Run("a customer with end of month terms", func(t *testing.T) {
		service := reset(t, db)

		created := create(t, service, undated(withTerm(t, db, termOf30DaysEndOfMonth)))

		assert.Equal(t, new("2026-04-30"), created.DueDate)
		assert.Equal(t, created.DueDate, get(t, service, created.ID).DueDate)
	})

	t.Run("a customer without terms", func(t *testing.T) {
		service := reset(t, db)

		created := create(t, service, undated(1))

		assert.Equal(t, new(dueDay), created.DueDate)
	})

	t.Run("a customer with terms of zero days", func(t *testing.T) {
		service := reset(t, db)

		created := create(t, service, undated(withTerm(t, db, termOfZeroDays)))

		assert.Equal(t, new(today), created.DueDate)
	})

	t.Run("an existing invoice keeps its date when the term changes", func(t *testing.T) {
		service := reset(t, db)
		terms := paymentterm.NewService(db)
		made, err := terms.Create(t.Context(), paymentterm.Draft{Description: t.Name(), Days: 20}, 0)
		require.NoError(t, err)
		buyer := withTerm(t, db, made.ID)
		created := create(t, service, undated(buyer))
		_, err = terms.Update(t.Context(), made.ID, paymentterm.Draft{Description: made.Description, Days: 90}, made.Version)
		require.NoError(t, err)

		kept := get(t, service, created.ID)

		assert.Equal(t, new("2026-03-30"), created.DueDate)
		assert.Equal(t, created.DueDate, kept.DueDate)
	})

	t.Run("on saving again", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(free("1")))
		made := undated(1)
		made.Date = "2026-03-01"

		saved, err := service.Update(t.Context(), created.ID, made, 1)

		require.NoError(t, err)
		assert.Equal(t, new("2026-03-31"), saved.DueDate)
	})

	t.Run("an unknown customer", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), undated(unknownID), 0)

		assertFields(t, err, field("body.customer_id", apperr.FieldInvalid))
	})

	t.Run("a date that is none", func(t *testing.T) {
		made := undated(1)
		made.Date = "today"

		_, err := reset(t, db).Create(t.Context(), made, 0)

		assertFields(t, err, field("body.date", apperr.FieldInvalid))
	})

	t.Run("a filled date never after the last date", func(t *testing.T) {
		service := reset(t, db)
		made := undated(withTerm(t, db, termOf60Days))
		made.Date = "2100-12-31"

		created := create(t, service, made)

		assert.Equal(t, new("2100-12-31"), created.DueDate)
	})
}
