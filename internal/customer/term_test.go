package customer_test

import (
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/paymentterm"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	unknownTermID   = 999
	termLocation    = "body.payment_term_id"
	archiveTheTerms = "UPDATE payment_terms SET archived_at = now() WHERE NOT is_default"
)

func newTerm(t *testing.T, db *sqlx.DB) int64 {
	t.Helper()
	term, err := paymentterm.NewService(db).Create(t.Context(), paymentterm.Draft{Description: t.Name(), Days: 45}, 0)
	require.NoError(t, err)
	return term.ID
}

func archiveTerm(t *testing.T, db *sqlx.DB, id int64) {
	t.Helper()
	_, err := paymentterm.NewService(db).Archive(t.Context(), id)
	require.NoError(t, err)
}

func onTerm(name string, termID int64) customer.Details {
	details := named(name)
	details.PaymentTermID = new(termID)
	return details
}

func TestPaymentTerm(t *testing.T) {
	db := testdb.New(t)

	t.Run("refuses an unknown term on create", func(t *testing.T) {
		service := reset(t, db)

		_, err := service.Create(t.Context(), onTerm("Example", unknownTermID), 0)

		assertFields(t, err, field(termLocation, apperr.FieldInvalid))
	})

	t.Run("refuses an archived term on create", func(t *testing.T) {
		service := reset(t, db)
		termID := newTerm(t, db)
		archiveTerm(t, db, termID)

		_, err := service.Create(t.Context(), onTerm("Example", termID), 0)

		assertFields(t, err, field(termLocation, apperr.FieldInvalid))
	})

	t.Run("reports the term with the other problems", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, taxed("First", vatNumber))
		details := taxed("", vatNumber)
		details.PaymentTermID = new(int64(unknownTermID))

		_, err := service.Create(t.Context(), details, 0)

		assertFields(t, err, field("body.name", apperr.FieldRequired), field(termLocation, apperr.FieldInvalid), taken())
	})

	t.Run("keeps the archived term the customer has", func(t *testing.T) {
		service := reset(t, db)
		termID := newTerm(t, db)
		created := create(t, service, onTerm("Example", termID))
		archiveTerm(t, db, termID)

		updated, err := service.Update(t.Context(), created.ID, onTerm("Changed", termID), created.Version)

		require.NoError(t, err)
		assert.Equal(t, new(termID), updated.PaymentTermID)
	})

	t.Run("refuses to change to an archived term", func(t *testing.T) {
		service := reset(t, db)
		termID := newTerm(t, db)
		created := create(t, service, named("Example"))
		archiveTerm(t, db, termID)

		_, err := service.Update(t.Context(), created.ID, onTerm("Example", termID), created.Version)

		assertFields(t, err, field(termLocation, apperr.FieldInvalid))
		assert.Equal(t, created, get(t, service, created.ID))
	})

	t.Run("removes the term", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, onTerm("Example", newTerm(t, db)))

		updated, err := service.Update(t.Context(), created.ID, named("Example"), created.Version)

		require.NoError(t, err)
		assert.Nil(t, updated.PaymentTermID)
	})

	t.Run("an unknown term on an outdated version is outdated", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, named("Example"))

		_, err := service.Update(t.Context(), created.ID, onTerm("Example", unknownTermID), created.Version+1)

		require.ErrorIs(t, err, apperr.ErrOutdated)
	})

	t.Run("an unknown term on an unknown customer is not found", func(t *testing.T) {
		_, err := reset(t, db).Update(t.Context(), missingID, onTerm("Example", unknownTermID), 1)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("waits for a term archived at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		termID := newTerm(t, db)
		holder := begin(t, db, archiveTheTerms)
		done := make(chan error, 1)
		go func() {
			_, err := service.Create(t.Context(), onTerm("Example", termID), 0)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field(termLocation, apperr.FieldInvalid))
	})

	t.Run("two updates at the same time", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		termID := newTerm(t, db)
		created := create(t, service, named("Example"))
		var first, second error
		var wg sync.WaitGroup

		wg.Go(func() {
			_, first = service.Update(t.Context(), created.ID, onTerm("First", termID), created.Version)
		})
		wg.Go(func() {
			_, second = service.Update(t.Context(), created.ID, onTerm("Second", termID), created.Version)
		})
		wg.Wait()

		if first != nil {
			first, second = second, first
		}
		require.NoError(t, first)
		require.ErrorIs(t, second, apperr.ErrOutdated)
	})
}
