package invoice_test

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func withTerms(t *testing.T, db *sqlx.DB, days int) int64 {
	t.Helper()
	created, err := customers(db).Create(t.Context(), customer.Details{
		Kind: customer.KindBusiness, Name: "Terms Example", Address: check.Address{Country: "IT"},
		PaymentTermsDays: &days,
	}, 0)
	require.NoError(t, err)
	return created.ID
}

func undated(customerID int64) invoice.Draft {
	made := draft(free("1"))
	made.CustomerID, made.DueDate = customerID, nil
	return made
}

func defaultTerms(t *testing.T, db *sqlx.DB, days int) {
	t.Helper()
	require.NoError(t, settings.NewService(db).Update(t.Context(),
		[]settings.Update{{Key: settings.KeyPaymentTermsDays, Value: settings.Integer(days)}}))
}

func TestProposedDueDate(t *testing.T) {
	db := testdb.New(t)

	t.Run("the terms of the customer", func(t *testing.T) {
		service := reset(t, db)

		proposed, err := service.ProposedDueDate(t.Context(), withTerms(t, db, 60), today)

		require.NoError(t, err)
		assert.Equal(t, invoice.ProposedDueDate{DueDate: "2026-05-09", Days: 60, Source: invoice.DueDateFromCustomer}, proposed)
	})

	t.Run("terms of zero days", func(t *testing.T) {
		service := reset(t, db)

		proposed, err := service.ProposedDueDate(t.Context(), withTerms(t, db, 0), today)

		require.NoError(t, err)
		assert.Equal(t, invoice.ProposedDueDate{DueDate: today, Days: 0, Source: invoice.DueDateFromCustomer}, proposed)
	})

	t.Run("the default without customer terms", func(t *testing.T) {
		service := reset(t, db)
		defaultTerms(t, db, 10)

		proposed, err := service.ProposedDueDate(t.Context(), 1, today)

		require.NoError(t, err)
		assert.Equal(t, invoice.ProposedDueDate{DueDate: "2026-03-20", Days: 10, Source: invoice.DueDateFromDefault}, proposed)
	})

	t.Run("never after the last date", func(t *testing.T) {
		service := reset(t, db)

		proposed, err := service.ProposedDueDate(t.Context(), withTerms(t, db, 60), "2100-12-20")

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

		created := create(t, service, undated(withTerms(t, db, 60)))

		assert.Equal(t, new("2026-05-09"), created.DueDate)
	})

	t.Run("a customer without terms", func(t *testing.T) {
		service := reset(t, db)

		created := create(t, service, undated(1))

		assert.Equal(t, new(dueDay), created.DueDate)
	})

	t.Run("a customer with terms of zero days", func(t *testing.T) {
		service := reset(t, db)

		created := create(t, service, undated(withTerms(t, db, 0)))

		assert.Equal(t, new(today), created.DueDate)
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
		made := undated(withTerms(t, db, 60))
		made.Date = "2100-12-31"

		created := create(t, service, made)

		assert.Equal(t, new("2100-12-31"), created.DueDate)
	})
}
