package paymentterm_test

import (
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/paymentterm"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	unknownID    = 999
	staleVersion = 9
)

func reset(t *testing.T, db *sqlx.DB) *paymentterm.Service {
	t.Helper()
	_, err := db.ExecContext(t.Context(),
		"TRUNCATE credit_uses, payments, invoice_lines, invoices, order_lines, orders, stock_movements, "+
			"customers, payment_terms RESTART IDENTITY")
	require.NoError(t, err)
	return paymentterm.NewService(db)
}

func thirty() paymentterm.Draft {
	return paymentterm.Draft{Description: "30 days", Days: 30}
}

func sixty() paymentterm.Draft {
	return paymentterm.Draft{Description: "60 days", Days: 60}
}

func monthEnd(days int) paymentterm.Draft {
	return paymentterm.Draft{Description: "month end", Days: days, EndOfMonth: true}
}

func dueDate(t *testing.T, days int, endOfMonth bool, from string) string {
	t.Helper()
	date, err := time.Parse(time.DateOnly, from)
	require.NoError(t, err)
	return paymentterm.PaymentTerm{Days: days, EndOfMonth: endOfMonth}.DueDate(date).Format(time.DateOnly)
}

func create(t *testing.T, service *paymentterm.Service, draft paymentterm.Draft) paymentterm.PaymentTerm {
	t.Helper()
	term, err := service.Create(t.Context(), draft, 0)
	require.NoError(t, err)
	return term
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

func defaults(t *testing.T, service *paymentterm.Service) []int64 {
	t.Helper()
	terms, err := service.List(t.Context(), httpapi.StatusAll)
	require.NoError(t, err)
	found := []int64{}
	for _, term := range terms {
		if term.Default {
			found = append(found, term.ID)
		}
	}
	return found
}

func TestList(t *testing.T) {
	db := testdb.New(t)

	t.Run("answers the terms of a new database", func(t *testing.T) {
		terms, err := paymentterm.NewService(db).List(t.Context(), httpapi.StatusActive)

		require.NoError(t, err)
		assert.Equal(t, []paymentterm.PaymentTerm{
			{ID: 1, Description: "Pagamento immediato", Days: 0, Version: 1},
			{ID: 2, Description: "30 giorni", Days: 30, Default: true, Version: 1},
			{ID: 5, Description: "30 giorni fine mese", Days: 30, EndOfMonth: true, Version: 1},
			{ID: 3, Description: "60 giorni", Days: 60, Version: 1},
			{ID: 6, Description: "60 giorni fine mese", Days: 60, EndOfMonth: true, Version: 1},
			{ID: 4, Description: "90 giorni", Days: 90, Version: 1},
			{ID: 7, Description: "90 giorni fine mese", Days: 90, EndOfMonth: true, Version: 1},
		}, terms)
	})

	t.Run("orders by days and description and filters by status", func(t *testing.T) {
		service := reset(t, db)
		late := create(t, service, sixty())
		second := create(t, service, paymentterm.Draft{Description: "beta", Days: 30})
		first := create(t, service, paymentterm.Draft{Description: "Alfa", Days: 30})
		late, err := service.Archive(t.Context(), late.ID)
		require.NoError(t, err)

		active, activeErr := service.List(t.Context(), httpapi.StatusActive)
		archived, archivedErr := service.List(t.Context(), httpapi.StatusArchived)
		all, allErr := service.List(t.Context(), httpapi.StatusAll)

		require.NoError(t, activeErr)
		require.NoError(t, archivedErr)
		require.NoError(t, allErr)
		assert.Equal(t, []paymentterm.PaymentTerm{first, second}, active)
		assert.Equal(t, []paymentterm.PaymentTerm{late}, archived)
		assert.Equal(t, []paymentterm.PaymentTerm{first, second, late}, all)
	})

	t.Run("puts end of month after the plain term of the same days", func(t *testing.T) {
		service := reset(t, db)
		longer := create(t, service, sixty())
		monthly := create(t, service, paymentterm.Draft{Description: "Alfa", Days: 30, EndOfMonth: true})
		second := create(t, service, paymentterm.Draft{Description: "gamma", Days: 30})
		first := create(t, service, paymentterm.Draft{Description: "Beta", Days: 30})

		terms, err := service.List(t.Context(), httpapi.StatusAll)

		require.NoError(t, err)
		assert.Equal(t, []paymentterm.PaymentTerm{first, second, monthly, longer}, terms)
	})

	t.Run("answers an empty list", func(t *testing.T) {
		terms, err := reset(t, db).List(t.Context(), httpapi.StatusAll)

		require.NoError(t, err)
		assert.Equal(t, []paymentterm.PaymentTerm{}, terms)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := paymentterm.NewService(closed).List(t.Context(), httpapi.StatusAll)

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

		_, err := paymentterm.NewService(closed).Get(t.Context(), 1)

		require.Error(t, err)
		require.NotErrorIs(t, err, apperr.ErrNotFound)
	})
}

func TestApplied(t *testing.T) {
	db := testdb.New(t)

	t.Run("the given term", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, sixty())

		applied, err := service.Applied(t.Context(), &term.ID)

		require.NoError(t, err)
		assert.Equal(t, term, applied)
	})

	t.Run("the given term even when archived", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, sixty())
		archived, err := service.Archive(t.Context(), term.ID)
		require.NoError(t, err)

		applied, err := service.Applied(t.Context(), &term.ID)

		require.NoError(t, err)
		assert.Equal(t, archived, applied)
	})

	t.Run("the default without a term", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, thirty())
		term := create(t, service, sixty())
		chosen, err := service.SetDefault(t.Context(), term.ID)
		require.NoError(t, err)

		applied, err := service.Applied(t.Context(), nil)

		require.NoError(t, err)
		assert.Equal(t, chosen, applied)
	})

	t.Run("fails without a default", func(t *testing.T) {
		_, err := reset(t, db).Applied(t.Context(), nil)

		require.ErrorContains(t, err, "read applied payment term")
	})
}

func TestCreate(t *testing.T) {
	db := testdb.New(t)

	t.Run("stores the trimmed term with version one", func(t *testing.T) {
		term := create(t, reset(t, db), paymentterm.Draft{Description: " Immediate ", Days: 0})

		assert.Equal(t, paymentterm.PaymentTerm{ID: 1, Description: "Immediate", Version: 1}, term)
	})

	t.Run("reports every problem together", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), paymentterm.Draft{Description: "  "}, 1)

		assertFields(t, err,
			field("body.description", apperr.FieldRequired),
			field("body.version", apperr.FieldInvalid))
	})

	t.Run("end of month with 0 days", func(t *testing.T) {
		term := create(t, reset(t, db), monthEnd(0))

		assert.True(t, term.EndOfMonth)
	})

	t.Run("end of month with 30 days", func(t *testing.T) {
		term := create(t, reset(t, db), monthEnd(30))

		assert.Equal(t, paymentterm.PaymentTerm{ID: 1, Description: "month end", Days: 30, EndOfMonth: true, Version: 1}, term)
	})

	t.Run("end of month with 60 days", func(t *testing.T) {
		term := create(t, reset(t, db), monthEnd(60))

		assert.Equal(t, 60, term.Days)
	})

	t.Run("end of month with 90 days", func(t *testing.T) {
		term := create(t, reset(t, db), monthEnd(90))

		assert.Equal(t, 90, term.Days)
	})

	t.Run("end of month with 360 days", func(t *testing.T) {
		term := create(t, reset(t, db), monthEnd(360))

		assert.Equal(t, 360, term.Days)
	})

	t.Run("end of month with 45 days", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), monthEnd(45), 0)

		assertFields(t, err, field("body.days", apperr.FieldInvalid))
	})

	t.Run("45 days without end of month", func(t *testing.T) {
		term := create(t, reset(t, db), paymentterm.Draft{Description: "45 days", Days: 45})

		assert.False(t, term.EndOfMonth)
	})

	t.Run("end of month problem together with the others", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), paymentterm.Draft{Days: 45, EndOfMonth: true}, 1)

		assertFields(t, err,
			field("body.description", apperr.FieldRequired),
			field("body.days", apperr.FieldInvalid),
			field("body.version", apperr.FieldInvalid))
	})

	t.Run("same description ignoring case", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, thirty())

		_, err := service.Create(t.Context(), paymentterm.Draft{Description: "30 DAYS", Days: 5}, 0)

		assertFields(t, err, field("body.description", apperr.FieldAlreadyUsed))
	})

	t.Run("same description as an archived term", func(t *testing.T) {
		service := reset(t, db)
		old := create(t, service, thirty())
		_, err := service.Archive(t.Context(), old.ID)
		require.NoError(t, err)

		_, err = service.Create(t.Context(), thirty(), 0)

		assertFields(t, err, field("body.description", apperr.FieldAlreadyUsed))
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := paymentterm.NewService(closed).Create(t.Context(), thirty(), 0)

		require.Error(t, err)
	})
}

func TestUpdate(t *testing.T) {
	db := testdb.New(t)

	t.Run("saves and raises the version", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, thirty())

		saved, err := service.Update(t.Context(), term.ID, sixty(), term.Version)

		require.NoError(t, err)
		assert.Equal(t, paymentterm.PaymentTerm{ID: term.ID, Description: "60 days", Days: 60, Version: 2}, saved)
	})

	t.Run("switches end of month on and off", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, thirty())

		on, onErr := service.Update(t.Context(), term.ID, monthEnd(30), term.Version)
		off, offErr := service.Update(t.Context(), term.ID, thirty(), on.Version)

		require.NoError(t, onErr)
		require.NoError(t, offErr)
		assert.True(t, on.EndOfMonth)
		assert.False(t, off.EndOfMonth)
	})

	t.Run("end of month with 45 days", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, monthEnd(30))

		_, err := service.Update(t.Context(), term.ID, monthEnd(45), term.Version)

		assertFields(t, err, field("body.days", apperr.FieldInvalid))
	})

	t.Run("switching a term of 45 days to end of month", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, paymentterm.Draft{Description: "45 days", Days: 45})

		_, err := service.Update(t.Context(), term.ID, monthEnd(45), term.Version)

		assertFields(t, err, field("body.days", apperr.FieldInvalid))
		kept, err := service.Get(t.Context(), term.ID)
		require.NoError(t, err)
		assert.Equal(t, term, kept)
	})

	t.Run("old version", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, thirty())

		_, err := service.Update(t.Context(), term.ID, thirty(), staleVersion)

		require.ErrorIs(t, err, apperr.ErrOutdated)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Update(t.Context(), unknownID, thirty(), 1)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("blank description", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, thirty())

		_, err := service.Update(t.Context(), term.ID, paymentterm.Draft{Description: " "}, term.Version)

		assertFields(t, err, field("body.description", apperr.FieldRequired))
	})

	t.Run("takes the description of another term", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, thirty())
		other := create(t, service, sixty())

		_, err := service.Update(t.Context(), other.ID, thirty(), other.Version)

		assertFields(t, err, field("body.description", apperr.FieldAlreadyUsed))
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := paymentterm.NewService(closed).Update(t.Context(), 1, thirty(), 1)

		require.Error(t, err)
	})
}

func TestArchive(t *testing.T) {
	db := testdb.New(t)

	t.Run("raises the version only once", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, thirty())

		first, firstErr := service.Archive(t.Context(), term.ID)
		again, againErr := service.Archive(t.Context(), term.ID)

		require.NoError(t, firstErr)
		require.NoError(t, againErr)
		assert.True(t, first.Archived)
		assert.Equal(t, int64(2), first.Version)
		assert.Equal(t, first, again)
	})

	t.Run("the default term", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, thirty())
		_, err := service.SetDefault(t.Context(), term.ID)
		require.NoError(t, err)

		_, err = service.Archive(t.Context(), term.ID)

		require.ErrorIs(t, err, apperr.ErrDefaultRequired)
	})

	t.Run("against SetDefault on the same term", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		first := create(t, service, thirty())
		second := create(t, service, sixty())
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

		_, err := paymentterm.NewService(closed).Archive(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestRestore(t *testing.T) {
	db := testdb.New(t)

	t.Run("raises the version only when something changes", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, thirty())
		untouched, err := service.Restore(t.Context(), term.ID)
		require.NoError(t, err)
		_, err = service.Archive(t.Context(), term.ID)
		require.NoError(t, err)

		restored, err := service.Restore(t.Context(), term.ID)

		require.NoError(t, err)
		assert.Equal(t, term, untouched)
		assert.False(t, restored.Archived)
		assert.Equal(t, int64(3), restored.Version)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Restore(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := paymentterm.NewService(closed).Restore(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestSetDefault(t *testing.T) {
	db := testdb.New(t)

	t.Run("moves the default and raises both versions", func(t *testing.T) {
		service := reset(t, db)
		first := create(t, service, thirty())
		second := create(t, service, sixty())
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
		term := create(t, service, thirty())
		chosen, err := service.SetDefault(t.Context(), term.ID)
		require.NoError(t, err)

		again, err := service.SetDefault(t.Context(), term.ID)

		require.NoError(t, err)
		assert.Equal(t, chosen, again)
	})

	t.Run("an archived term", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, thirty())
		_, err := service.Archive(t.Context(), term.ID)
		require.NoError(t, err)

		_, err = service.SetDefault(t.Context(), term.ID)

		require.ErrorIs(t, err, apperr.ErrDefaultArchived)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).SetDefault(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("two at the same time leave one default", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		first := create(t, service, thirty())
		second := create(t, service, sixty())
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

		_, err := paymentterm.NewService(closed).SetDefault(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestLockUsable(t *testing.T) {
	db := testdb.New(t)

	usable := func(t *testing.T, id int64, kept *int64) bool {
		t.Helper()
		tx := begin(t, db, "SELECT 1")
		found, err := paymentterm.LockUsable(t.Context(), tx, id, kept)
		require.NoError(t, err)
		require.NoError(t, tx.Rollback())
		return found
	}

	t.Run("an active term", func(t *testing.T) {
		term := create(t, reset(t, db), thirty())

		assert.True(t, usable(t, term.ID, nil))
	})

	t.Run("an unknown term", func(t *testing.T) {
		reset(t, db)

		assert.False(t, usable(t, unknownID, nil))
	})

	t.Run("an archived term", func(t *testing.T) {
		service := reset(t, db)
		term := create(t, service, thirty())
		_, err := service.Archive(t.Context(), term.ID)
		require.NoError(t, err)

		assert.False(t, usable(t, term.ID, nil))
		assert.False(t, usable(t, term.ID, new(int64(unknownID))))
		assert.True(t, usable(t, term.ID, &term.ID))
	})

	t.Run("fails in a finished transaction", func(t *testing.T) {
		tx := begin(t, db, "SELECT 1")
		require.NoError(t, tx.Rollback())

		_, err := paymentterm.LockUsable(t.Context(), tx, 1, nil)

		require.Error(t, err)
	})
}

func TestDueDate(t *testing.T) {
	t.Run("days without end of month", func(t *testing.T) {
		assert.Equal(t, "2026-08-14", dueDate(t, 45, false, "2026-06-30"))
	})

	t.Run("30 days from the first of July", func(t *testing.T) {
		assert.Equal(t, "2026-08-31", dueDate(t, 30, true, "2026-07-01"))
	})

	t.Run("30 days from the last of July", func(t *testing.T) {
		assert.Equal(t, "2026-08-31", dueDate(t, 30, true, "2026-07-31"))
	})

	t.Run("30 days into February", func(t *testing.T) {
		assert.Equal(t, "2027-02-28", dueDate(t, 30, true, "2027-01-31"))
	})

	t.Run("30 days into a leap February", func(t *testing.T) {
		assert.Equal(t, "2028-02-29", dueDate(t, 30, true, "2028-01-31"))
	})

	t.Run("30 days into the next year", func(t *testing.T) {
		assert.Equal(t, "2027-01-31", dueDate(t, 30, true, "2026-12-15"))
	})

	t.Run("0 days", func(t *testing.T) {
		assert.Equal(t, "2026-07-31", dueDate(t, 0, true, "2026-07-10"))
	})

	t.Run("90 days", func(t *testing.T) {
		assert.Equal(t, "2027-02-28", dueDate(t, 90, true, "2026-11-30"))
	})
}
