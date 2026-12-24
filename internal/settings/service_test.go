package settings_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	defaultDays = 30
	maxDays     = 365
	writers     = 8
)

func reset(t *testing.T, db *sqlx.DB) *settings.Service {
	t.Helper()
	_, err := db.ExecContext(context.Background(), "TRUNCATE settings, setting_changes RESTART IDENTITY")
	require.NoError(t, err)
	return settings.NewService(db)
}

func days(number int) []settings.Update {
	return []settings.Update{{Key: settings.KeyPaymentTermsDays, Value: settings.Integer(number)}}
}

func storedRows(t *testing.T, db *sqlx.DB) int {
	t.Helper()
	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, "SELECT count(*) FROM settings"))
	return count
}

func paymentTerms(t *testing.T, service *settings.Service) int {
	t.Helper()
	number, err := service.PaymentTermsDays(t.Context())
	require.NoError(t, err)
	return number
}

func history(t *testing.T, service *settings.Service) settings.ChangePage {
	t.Helper()
	page, err := service.Changes(t.Context(), httpapi.Paging{Page: 1, PageSize: 100})
	require.NoError(t, err)
	return page
}

func store(t *testing.T, db *sqlx.DB, statement string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), statement)
	require.NoError(t, err)
}

func assertRefused(t *testing.T, service *settings.Service, updates []settings.Update, fields ...apperr.FieldError) {
	t.Helper()
	err := service.Update(t.Context(), updates)

	require.ErrorIs(t, err, apperr.ErrValidation)
	var invalid *apperr.ValidationError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, fields, invalid.Fields)
}

func TestList(t *testing.T) {
	db := testdb.New(t)

	t.Run("shows the definition with its default", func(t *testing.T) {
		list, err := reset(t, db).List(t.Context())

		require.NoError(t, err)
		assert.Equal(t, []settings.Setting{{
			Key:          settings.KeyPaymentTermsDays,
			Section:      settings.SectionInvoices,
			Type:         settings.TypeInteger,
			Value:        settings.Integer(defaultDays),
			DefaultValue: settings.Integer(defaultDays),
			Minimum:      new(0),
			Maximum:      new(maxDays),
		}, {
			Key:          settings.KeyAllowNegativeStock,
			Section:      settings.SectionStock,
			Type:         settings.TypeBoolean,
			Value:        settings.Boolean(true),
			DefaultValue: settings.Boolean(true),
		}}, list)
	})

	t.Run("shows the stored value", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.Update(t.Context(), days(60)))

		list, err := service.List(t.Context())

		require.NoError(t, err)
		require.Len(t, list, 2)
		assert.Equal(t, settings.Integer(60), list[0].Value)
	})

	t.Run("fails without a database", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := reset(t, db).List(ctx)

		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestPaymentTermsDays(t *testing.T) {
	db := testdb.New(t)

	t.Run("reads the database on every call", func(t *testing.T) {
		service := reset(t, db)
		assert.Equal(t, defaultDays, paymentTerms(t, service))

		store(t, db, "INSERT INTO settings (key, value) VALUES ('payment_terms_days', '45')")

		assert.Equal(t, 45, paymentTerms(t, service))
	})

	t.Run("ignores a stored value outside the limits", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, "INSERT INTO settings (key, value) VALUES ('payment_terms_days', '999')")
		logs := testutil.CaptureLogs(t)

		assert.Equal(t, defaultDays, paymentTerms(t, service))
		assert.Contains(t, logs.String(), `"msg":"stored setting ignored"`)
		assert.Contains(t, logs.String(), `"level":"WARN"`)
	})

	t.Run("ignores a stored value of another type", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, `INSERT INTO settings (key, value) VALUES ('payment_terms_days', '"45"')`)
		logs := testutil.CaptureLogs(t)

		assert.Equal(t, defaultDays, paymentTerms(t, service))
		assert.Contains(t, logs.String(), `"msg":"stored setting ignored"`)
	})

	t.Run("ignores a key without definition", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, "INSERT INTO settings (key, value) VALUES ('removed', '1')")

		list, err := service.List(t.Context())

		require.NoError(t, err)
		assert.Len(t, list, 2)
	})

	t.Run("fails without a database", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := reset(t, db).PaymentTermsDays(ctx)

		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestAllowNegativeStock(t *testing.T) {
	db := testdb.New(t)

	t.Run("allowed by default", func(t *testing.T) {
		allowed, err := reset(t, db).AllowNegativeStock(t.Context(), db)

		require.NoError(t, err)
		assert.True(t, allowed)
	})

	t.Run("reads the stored value", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.Update(t.Context(),
			[]settings.Update{{Key: settings.KeyAllowNegativeStock, Value: settings.Boolean(false)}}))

		allowed, err := service.AllowNegativeStock(t.Context(), db)

		require.NoError(t, err)
		assert.False(t, allowed)
	})

	t.Run("reads inside the transaction of the caller", func(t *testing.T) {
		service := reset(t, db)
		tx, err := db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		_, err = tx.ExecContext(t.Context(), "INSERT INTO settings (key, value) VALUES ('allow_negative_stock', 'false')")
		require.NoError(t, err)

		inside, insideErr := service.AllowNegativeStock(t.Context(), tx)
		require.NoError(t, tx.Rollback())

		require.NoError(t, insideErr)
		assert.False(t, inside)
	})

	t.Run("fails without a database", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := reset(t, db).AllowNegativeStock(ctx, db)

		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestUpdate(t *testing.T) {
	db := testdb.New(t)

	t.Run("stores a value and records the change", func(t *testing.T) {
		service := reset(t, db)

		require.NoError(t, service.Update(t.Context(), days(60)))

		assert.Equal(t, 60, paymentTerms(t, service))
		page := history(t, service)
		require.Len(t, page.Items, 1)
		assert.Equal(t, settings.Integer(defaultDays), page.Items[0].OldValue)
		assert.Equal(t, settings.Integer(60), page.Items[0].NewValue)
	})

	t.Run("the present value changes nothing", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.Update(t.Context(), days(60)))

		require.NoError(t, service.Update(t.Context(), days(60)))

		assert.Equal(t, 1, history(t, service).Total)
	})

	t.Run("the default removes the row", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.Update(t.Context(), days(60)))

		require.NoError(t, service.Update(t.Context(), days(defaultDays)))

		assert.Zero(t, storedRows(t, db))
		assert.Equal(t, 2, history(t, service).Total)
	})

	t.Run("the default over an ignored row removes it without history", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, "INSERT INTO settings (key, value) VALUES ('payment_terms_days', '999')")
		testutil.CaptureLogs(t)

		require.NoError(t, service.Update(t.Context(), days(defaultDays)))

		assert.Zero(t, storedRows(t, db))
		assert.Zero(t, history(t, service).Total)
	})

	t.Run("accepts the limits", func(t *testing.T) {
		service := reset(t, db)

		require.NoError(t, service.Update(t.Context(), days(0)))
		require.NoError(t, service.Update(t.Context(), days(maxDays)))

		assert.Equal(t, maxDays, paymentTerms(t, service))
	})

	t.Run("refuses a value below the minimum", func(t *testing.T) {
		assertRefused(t, reset(t, db), days(-1),
			apperr.FieldError{Location: "body.values[0].value", Code: apperr.FieldOutOfRange})
	})

	t.Run("refuses a value above the maximum", func(t *testing.T) {
		assertRefused(t, reset(t, db), days(maxDays+1),
			apperr.FieldError{Location: "body.values[0].value", Code: apperr.FieldOutOfRange})
	})

	t.Run("refuses the wrong type", func(t *testing.T) {
		assertRefused(t, reset(t, db),
			[]settings.Update{{Key: settings.KeyPaymentTermsDays, Value: settings.Boolean(true)}},
			apperr.FieldError{Location: "body.values[0].value", Code: apperr.FieldInvalid})
	})

	t.Run("reports every problem and stores nothing", func(t *testing.T) {
		service := reset(t, db)

		assertRefused(t, service,
			[]settings.Update{
				{Key: settings.KeyPaymentTermsDays, Value: settings.Integer(60)},
				{Key: settings.KeyPaymentTermsDays, Value: settings.Integer(61)},
				{Key: "unknown", Value: settings.Integer(1)},
			},
			apperr.FieldError{Location: "body.values[1].key", Code: apperr.FieldInvalid},
			apperr.FieldError{Location: "body.values[2].key", Code: apperr.FieldInvalid})

		assert.Zero(t, storedRows(t, db))
		assert.Zero(t, history(t, service).Total)
	})

	t.Run("concurrent updates keep an unbroken history", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		results := make(chan error, writers)
		var wg sync.WaitGroup

		for number := range writers {
			wg.Go(func() { results <- service.Update(t.Context(), days(100+number)) })
		}
		wg.Wait()
		close(results)

		for err := range results {
			require.NoError(t, err)
		}
		page := history(t, service)
		require.Len(t, page.Items, writers)
		assert.Equal(t, settings.Integer(defaultDays), page.Items[writers-1].OldValue)
		for index := range writers - 1 {
			assert.Equal(t, page.Items[index+1].NewValue, page.Items[index].OldValue)
		}
		assert.Equal(t, page.Items[0].NewValue, settings.Integer(paymentTerms(t, service)))
	})

	t.Run("fails and stores nothing when the history cannot be written", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, "ALTER TABLE setting_changes ADD CONSTRAINT refuse_all CHECK (false) NOT VALID")
		t.Cleanup(func() {
			_, err := db.ExecContext(context.Background(), "ALTER TABLE setting_changes DROP CONSTRAINT refuse_all")
			require.NoError(t, err)
		})

		require.ErrorContains(t, service.Update(t.Context(), days(60)), "record setting change")

		assert.Zero(t, storedRows(t, db))
	})
}

func TestChanges(t *testing.T) {
	db := testdb.New(t)

	t.Run("is empty and not null without changes", func(t *testing.T) {
		page := history(t, reset(t, db))

		assert.NotNil(t, page.Items)
		assert.Empty(t, page.Items)
		assert.Zero(t, page.Total)
	})

	t.Run("pages newest first in UTC", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.Update(t.Context(), days(10)))
		require.NoError(t, service.Update(t.Context(), days(20)))
		require.NoError(t, service.Update(t.Context(), days(40)))

		page, err := service.Changes(t.Context(), httpapi.Paging{Page: 2, PageSize: 2})

		require.NoError(t, err)
		assert.Equal(t, 3, page.Total)
		require.Len(t, page.Items, 1)
		assert.Equal(t, settings.Integer(10), page.Items[0].NewValue)
		assert.Equal(t, "UTC", page.Items[0].ChangedAt.Location().String())
	})

	t.Run("ignores a key without definition", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, "INSERT INTO setting_changes (key, old_value, new_value) VALUES ('removed', '1', '2')")

		page := history(t, service)

		assert.Empty(t, page.Items)
		assert.Zero(t, page.Total)
	})

	t.Run("fails without a database", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := reset(t, db).Changes(ctx, httpapi.Paging{Page: 1, PageSize: 1})

		require.ErrorIs(t, err, context.Canceled)
	})
}
