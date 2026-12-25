package vatrate_test

import (
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	unknownID    = 999
	staleVersion = 9

	useRate = `INSERT INTO products (code, name, net_unit_price, vat_rate_id, kind)
		VALUES ('P1', 'Widget', 100, 1, 'goods')`
	useRateOnOrder = `WITH buyer AS (
			INSERT INTO customers (kind, name) VALUES ('business', 'Acme Example') RETURNING id
		), made AS (
			INSERT INTO orders (year, number, customer_id, order_date, gross_cents)
			SELECT 2026, 1, id, DATE '2026-03-10', 1 FROM buyer RETURNING id
		)
		INSERT INTO order_lines (order_id, position, description, quantity, net_unit_price, vat_rate_id)
		SELECT id, 0, 'Widget', 1000, 100, 1 FROM made`
	useRateOnInvoice = `WITH buyer AS (
			INSERT INTO customers (kind, name) VALUES ('business', 'Acme Example') RETURNING id
		), made AS (
			INSERT INTO invoices (customer_id, invoice_date, due_date, gross_cents)
			SELECT id, DATE '2026-03-10', DATE '2026-03-10', 1 FROM buyer RETURNING id
		)
		INSERT INTO invoice_lines (invoice_id, position, description, quantity, net_unit_price, vat_rate_id)
		SELECT id, 0, 'Widget', 1000, 100, 1 FROM made`
	useRateOnReceipt = `INSERT INTO cash_receipts (receipt_date, gross_cents, vat_rate_id, vat_percentage,
			vat_cents, net_cents, method)
		VALUES (DATE '2026-03-10', 122, 1, 2200, 22, 100, 'cash')`
)

func reset(t *testing.T, db *sqlx.DB) *vatrate.Service {
	t.Helper()
	_, err := db.ExecContext(t.Context(), "TRUNCATE cash_receipts, credit_uses, payments, invoice_lines, invoices, order_lines, orders, stock_movements, products, vat_rates RESTART IDENTITY")
	require.NoError(t, err)
	return vatrate.NewService(db)
}

func ordinary() vatrate.Draft {
	return vatrate.Draft{Percentage: "22", Description: "Ordinary"}
}

func exempt() vatrate.Draft {
	return vatrate.Draft{Percentage: "0", Description: "Exempt", ExemptionReason: "Art. 10"}
}

func create(t *testing.T, service *vatrate.Service, draft vatrate.Draft) vatrate.ManagedVatRate {
	t.Helper()
	rate, err := service.Create(t.Context(), draft, 0)
	require.NoError(t, err)
	return rate
}

func begin(t *testing.T, db *sqlx.DB, statement string) *sqlx.Tx {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), statement)
	require.NoError(t, err)
	return tx
}

func assertFields(t *testing.T, err error, want ...apperr.FieldError) {
	t.Helper()
	var invalid *apperr.ValidationError
	require.ErrorAs(t, err, &invalid)
	assert.ElementsMatch(t, want, invalid.Fields)
}

func field(location string, code apperr.FieldCode) apperr.FieldError {
	return apperr.FieldError{Location: location, Code: code}
}

func TestList(t *testing.T) {
	db := testdb.New(t)

	t.Run("answers the Italian rates of a new database", func(t *testing.T) {
		rates, err := vatrate.NewService(db).List(t.Context(), httpapi.StatusActive)

		require.NoError(t, err)
		require.Len(t, rates, 4)
		assert.Equal(t, "Aliquota ordinaria", rates[0].Description)
		assert.Equal(t, "Aliquota minima 4%", rates[3].Description)
		assert.True(t, rates[0].Default)
		assert.False(t, rates[1].Default)
	})

	t.Run("orders by percentage and description and filters by status", func(t *testing.T) {
		service := reset(t, db)
		free := create(t, service, exempt())
		second := create(t, service, vatrate.Draft{Percentage: "22", Description: "beta"})
		first := create(t, service, vatrate.Draft{Percentage: "22", Description: "Alfa"})
		free, err := service.Archive(t.Context(), free.ID)
		require.NoError(t, err)

		active, activeErr := service.List(t.Context(), httpapi.StatusActive)
		archived, archivedErr := service.List(t.Context(), httpapi.StatusArchived)
		all, allErr := service.List(t.Context(), httpapi.StatusAll)

		require.NoError(t, activeErr)
		require.NoError(t, archivedErr)
		require.NoError(t, allErr)
		assert.Equal(t, []vatrate.ManagedVatRate{first, second}, active)
		assert.Equal(t, []vatrate.ManagedVatRate{free}, archived)
		assert.Equal(t, []vatrate.ManagedVatRate{first, second, free}, all)
	})

	t.Run("answers an empty list", func(t *testing.T) {
		rates, err := reset(t, db).List(t.Context(), httpapi.StatusAll)

		require.NoError(t, err)
		assert.Equal(t, []vatrate.ManagedVatRate{}, rates)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := vatrate.NewService(closed).List(t.Context(), httpapi.StatusAll)

		require.Error(t, err)
	})
}

func TestGet(t *testing.T) {
	db := testdb.New(t)

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Get(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := vatrate.NewService(closed).Get(t.Context(), 1)

		require.Error(t, err)
		require.NotErrorIs(t, err, apperr.ErrNotFound)
	})
}

func TestCreate(t *testing.T) {
	db := testdb.New(t)

	t.Run("stores the trimmed rate with version one", func(t *testing.T) {
		rate := create(t, reset(t, db),
			vatrate.Draft{Percentage: "0.00", Description: " Exempt ", ExemptionReason: " Art. 10 "})

		assert.Equal(t, vatrate.ManagedVatRate{VatRate: vatrate.VatRate{
			ID: 1, Description: "Exempt", ExemptionReason: "Art. 10", Version: 1,
		}}, rate)
	})

	t.Run("zero needs a reason", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), vatrate.Draft{Percentage: "0", Description: "x"}, 0)

		assertFields(t, err, field("body.exemption_reason", apperr.FieldRequired))
	})

	t.Run("a percentage above zero refuses a reason", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(),
			vatrate.Draft{Percentage: "4", Description: "x", ExemptionReason: "y"}, 0)

		assertFields(t, err, field("body.exemption_reason", apperr.FieldInvalid))
	})

	t.Run("reports every problem together", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), vatrate.Draft{Percentage: "101", Description: "  "}, 1)

		assertFields(t, err,
			field("body.percentage", apperr.FieldOutOfRange),
			field("body.description", apperr.FieldRequired),
			field("body.version", apperr.FieldInvalid))
	})

	t.Run("same active rate ignoring case", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, exempt())

		_, err := service.Create(t.Context(),
			vatrate.Draft{Percentage: "0", Description: "EXEMPT", ExemptionReason: "art. 10"}, 0)

		assertFields(t, err, field("body.description", apperr.FieldAlreadyUsed))
	})

	t.Run("same description with another reason", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, exempt())

		create(t, service, vatrate.Draft{Percentage: "0", Description: "Exempt", ExemptionReason: "Art. 15"})
	})

	t.Run("same as an archived rate", func(t *testing.T) {
		service := reset(t, db)
		old := create(t, service, ordinary())
		_, err := service.Archive(t.Context(), old.ID)
		require.NoError(t, err)

		create(t, service, ordinary())
	})

	t.Run("same rate created at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		holder := begin(t, db, "INSERT INTO vat_rates (percentage, description) VALUES (2200, 'ordinary')")
		done := make(chan error, 1)
		go func() {
			_, err := service.Create(t.Context(), ordinary(), 0)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.description", apperr.FieldAlreadyUsed))
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := vatrate.NewService(closed).Create(t.Context(), ordinary(), 0)

		require.Error(t, err)
	})
}

func TestUpdate(t *testing.T) {
	db := testdb.New(t)

	t.Run("saves and raises the version", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())

		saved, err := service.Update(t.Context(), rate.ID, exempt(), rate.Version)

		require.NoError(t, err)
		assert.Equal(t, vatrate.ManagedVatRate{VatRate: vatrate.VatRate{
			ID: rate.ID, Description: "Exempt", ExemptionReason: "Art. 10", Version: 2,
		}}, saved)
	})

	t.Run("old version", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())

		_, err := service.Update(t.Context(), rate.ID, ordinary(), staleVersion)

		require.ErrorIs(t, err, apperr.ErrOutdated)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Update(t.Context(), unknownID, ordinary(), 1)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("field problems", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())

		_, err := service.Update(t.Context(), rate.ID, vatrate.Draft{Percentage: "x", Description: "x"}, rate.Version)

		assertFields(t, err, field("body.percentage", apperr.FieldInvalid))
	})

	t.Run("keeps the percentage of a used rate", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())
		require.NoError(t, begin(t, db, useRate).Commit())

		_, refused := service.Update(t.Context(), rate.ID,
			vatrate.Draft{Percentage: "10", Description: "Ordinary"}, rate.Version)
		renamed, err := service.Update(t.Context(), rate.ID,
			vatrate.Draft{Percentage: "22.00", Description: "Standard"}, rate.Version)

		assertFields(t, refused, field("body.percentage", apperr.FieldInUse))
		require.NoError(t, err)
		assert.Equal(t, "Standard", renamed.Description)
	})

	t.Run("edits an archived rate", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())
		archived, err := service.Archive(t.Context(), rate.ID)
		require.NoError(t, err)

		saved, err := service.Update(t.Context(), rate.ID,
			vatrate.Draft{Percentage: "22", Description: "Old"}, archived.Version)

		require.NoError(t, err)
		assert.True(t, saved.Archived)
	})

	t.Run("becomes the same as another rate", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, ordinary())
		other := create(t, service, exempt())

		_, err := service.Update(t.Context(), other.ID, ordinary(), other.Version)

		assertFields(t, err, field("body.description", apperr.FieldAlreadyUsed))
	})

	t.Run("a product that starts using the rate at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		rate := create(t, service, ordinary())
		holder := begin(t, db, useRate)
		done := make(chan error, 1)
		go func() {
			_, err := service.Update(t.Context(), rate.ID,
				vatrate.Draft{Percentage: "10", Description: "Ordinary"}, rate.Version)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.percentage", apperr.FieldInUse))
	})

	t.Run("an order line that starts using the rate at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		rate := create(t, service, ordinary())
		holder := begin(t, db, useRateOnOrder)
		done := make(chan error, 1)
		go func() {
			_, err := service.Update(t.Context(), rate.ID,
				vatrate.Draft{Percentage: "10", Description: "Ordinary"}, rate.Version)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.percentage", apperr.FieldInUse))
	})

	t.Run("an invoice line that uses the rate", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())
		require.NoError(t, begin(t, db, useRateOnInvoice).Commit())

		_, err := service.Update(t.Context(), rate.ID,
			vatrate.Draft{Percentage: "10", Description: "Ordinary"}, rate.Version)

		assertFields(t, err, field("body.percentage", apperr.FieldInUse))
	})

	t.Run("a cash receipt that uses the rate", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())
		require.NoError(t, begin(t, db, useRateOnReceipt).Commit())

		_, err := service.Update(t.Context(), rate.ID,
			vatrate.Draft{Percentage: "10", Description: "Ordinary"}, rate.Version)

		assertFields(t, err, field("body.percentage", apperr.FieldInUse))
	})

	t.Run("archived at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		rate := create(t, service, ordinary())
		holder := begin(t, db, "UPDATE vat_rates SET archived_at = now(), version = version + 1")
		done := make(chan error, 1)
		go func() {
			_, err := service.Update(t.Context(), rate.ID, exempt(), rate.Version)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrOutdated)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := vatrate.NewService(closed).Update(t.Context(), 1, ordinary(), 1)

		require.Error(t, err)
	})
}

func TestArchive(t *testing.T) {
	db := testdb.New(t)

	t.Run("raises the version only once", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())

		first, firstErr := service.Archive(t.Context(), rate.ID)
		again, againErr := service.Archive(t.Context(), rate.ID)

		require.NoError(t, firstErr)
		require.NoError(t, againErr)
		assert.True(t, first.Archived)
		assert.Equal(t, int64(2), first.Version)
		assert.Equal(t, first, again)
	})

	t.Run("keeps a change saved at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		rate := create(t, service, ordinary())
		holder := begin(t, db, "UPDATE vat_rates SET description = 'Changed', version = version + 1")
		done := make(chan vatrate.ManagedVatRate, 1)
		go func() {
			archived, err := service.Archive(t.Context(), rate.ID)
			assert.NoError(t, err)
			done <- archived
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assert.Equal(t, vatrate.ManagedVatRate{VatRate: vatrate.VatRate{
			ID: rate.ID, Percentage: rate.Percentage, Description: "Changed", Archived: true, Version: 3,
		}}, <-done)
	})

	t.Run("the default rate", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())
		_, err := service.SetDefault(t.Context(), rate.ID)
		require.NoError(t, err)

		_, err = service.Archive(t.Context(), rate.ID)

		require.ErrorIs(t, err, apperr.ErrDefaultRequired)
		found, err := service.Get(t.Context(), rate.ID)
		require.NoError(t, err)
		assert.False(t, found.Archived)
	})

	t.Run("against SetDefault on the same rate", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		first := create(t, service, ordinary())
		second := create(t, service, exempt())
		_, err := service.SetDefault(t.Context(), first.ID)
		require.NoError(t, err)
		var chosen, archived error
		var wg sync.WaitGroup

		wg.Go(func() { _, chosen = service.SetDefault(t.Context(), second.ID) })
		wg.Go(func() { _, archived = service.Archive(t.Context(), second.ID) })
		wg.Wait()

		found, err := service.Get(t.Context(), second.ID)
		require.NoError(t, err)
		if found.Archived {
			require.NoError(t, archived)
			require.ErrorIs(t, chosen, apperr.ErrDefaultArchived)
		} else {
			require.NoError(t, chosen)
			require.ErrorIs(t, archived, apperr.ErrDefaultRequired)
		}
		assert.Len(t, defaults(t, service), 1)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Archive(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := vatrate.NewService(closed).Archive(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestRestore(t *testing.T) {
	db := testdb.New(t)

	t.Run("raises the version only when something changes", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())
		untouched, err := service.Restore(t.Context(), rate.ID)
		require.NoError(t, err)
		_, err = service.Archive(t.Context(), rate.ID)
		require.NoError(t, err)

		restored, err := service.Restore(t.Context(), rate.ID)

		require.NoError(t, err)
		assert.Equal(t, rate, untouched)
		assert.False(t, restored.Archived)
		assert.Equal(t, int64(3), restored.Version)
	})

	t.Run("an active rate took its place", func(t *testing.T) {
		service := reset(t, db)
		old := create(t, service, ordinary())
		_, err := service.Archive(t.Context(), old.ID)
		require.NoError(t, err)
		create(t, service, ordinary())

		_, err = service.Restore(t.Context(), old.ID)

		assertFields(t, err, field("body.description", apperr.FieldAlreadyUsed))
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Restore(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := vatrate.NewService(closed).Restore(t.Context(), 1)

		require.Error(t, err)
	})
}

func defaults(t *testing.T, service *vatrate.Service) []int64 {
	t.Helper()
	rates, err := service.List(t.Context(), httpapi.StatusAll)
	require.NoError(t, err)
	found := []int64{}
	for _, rate := range rates {
		if rate.Default {
			found = append(found, rate.ID)
		}
	}
	return found
}

func TestSetDefault(t *testing.T) {
	db := testdb.New(t)

	t.Run("moves the default and raises both versions", func(t *testing.T) {
		service := reset(t, db)
		first := create(t, service, ordinary())
		second := create(t, service, exempt())
		_, err := service.SetDefault(t.Context(), first.ID)
		require.NoError(t, err)

		chosen, err := service.SetDefault(t.Context(), second.ID)

		require.NoError(t, err)
		old, err := service.Get(t.Context(), first.ID)
		require.NoError(t, err)
		assert.True(t, chosen.Default)
		assert.Equal(t, int64(2), chosen.Version)
		assert.False(t, old.Default)
		assert.Equal(t, int64(3), old.Version)
	})

	t.Run("the current default again", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())
		chosen, err := service.SetDefault(t.Context(), rate.ID)
		require.NoError(t, err)

		again, err := service.SetDefault(t.Context(), rate.ID)

		require.NoError(t, err)
		assert.Equal(t, chosen, again)
	})

	t.Run("an archived rate", func(t *testing.T) {
		service := reset(t, db)
		rate := create(t, service, ordinary())
		_, err := service.Archive(t.Context(), rate.ID)
		require.NoError(t, err)

		_, err = service.SetDefault(t.Context(), rate.ID)

		require.ErrorIs(t, err, apperr.ErrDefaultArchived)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).SetDefault(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("two at the same time leave one default", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		first := create(t, service, ordinary())
		second := create(t, service, exempt())
		var firstErr, secondErr error
		var wg sync.WaitGroup

		wg.Go(func() { _, firstErr = service.SetDefault(t.Context(), first.ID) })
		wg.Go(func() { _, secondErr = service.SetDefault(t.Context(), second.ID) })
		wg.Wait()

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		assert.Len(t, defaults(t, service), 1)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := vatrate.NewService(closed).SetDefault(t.Context(), 1)

		require.Error(t, err)
	})
}
