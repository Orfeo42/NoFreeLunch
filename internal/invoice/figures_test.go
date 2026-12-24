package invoice_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func TestMonthlySums(t *testing.T) {
	db := testdb.New(t)

	t.Run("invoiced and owed by invoice month, collected by payment month", func(t *testing.T) {
		service := seedPaid(t, db)

		found, err := service.MonthlySums(t.Context(), "2026-02-01", "2026-12-31")

		require.NoError(t, err)
		assert.Equal(t, []invoice.MonthlySum{
			{FirstDay: "2026-02-01", InvoicedCents: gross, OwedCents: gross},
			{
				FirstDay: "2026-03-01", InvoicedCents: 3 * gross, OwedCents: gross + rest,
				CollectedCents: gross + part,
			},
		}, found)
	})

	t.Run("a credit note lowers the invoiced amount, money paid back the collected one", func(t *testing.T) {
		service := seedPaid(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 6)
		_, err := service.RecordCreditUse(t.Context(), note.ID, payingBack(part))
		require.NoError(t, err)

		found, err := service.MonthlySums(t.Context(), "2026-03-01", "2026-03-31")

		require.NoError(t, err)
		assert.Equal(t, []invoice.MonthlySum{{
			FirstDay: "2026-03-01", InvoicedCents: 2 * gross, OwedCents: gross + rest, CollectedCents: gross,
		}}, found)
	})

	t.Run("nothing in the range", func(t *testing.T) {
		found, err := seedPaid(t, db).MonthlySums(t.Context(), "2025-01-01", "2025-12-31")

		require.NoError(t, err)
		assert.Empty(t, found)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).MonthlySums(t.Context(), "2026-01-01", "2026-12-31")

		require.Error(t, err)
	})
}

func TestHasIssued(t *testing.T) {
	db := testdb.New(t)

	t.Run("no invoice", func(t *testing.T) {
		found, err := ready(t, db).HasIssued(t.Context())

		require.NoError(t, err)
		assert.False(t, found)
	})

	t.Run("a draft is not issued", func(t *testing.T) {
		service := ready(t, db)
		create(t, service, draft(free("1")))

		found, err := service.HasIssued(t.Context())

		require.NoError(t, err)
		assert.False(t, found)
	})

	t.Run("a cancelled invoice does not count", func(t *testing.T) {
		service := ready(t, db)
		cancel(t, service, issued(t, service, 1).ID)

		found, err := service.HasIssued(t.Context())

		require.NoError(t, err)
		assert.False(t, found)
	})

	t.Run("an issued invoice counts", func(t *testing.T) {
		service := ready(t, db)
		issued(t, service, 1)

		found, err := service.HasIssued(t.Context())

		require.NoError(t, err)
		assert.True(t, found)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).HasIssued(t.Context())

		require.Error(t, err)
	})
}
