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
	writers = 8

	storedFlag = "INSERT INTO settings (key, value) VALUES ('allow_negative_stock', 'false')"
)

func reset(t *testing.T, db *sqlx.DB) *settings.Service {
	t.Helper()
	_, err := db.ExecContext(context.Background(), "TRUNCATE settings, setting_changes RESTART IDENTITY")
	require.NoError(t, err)
	return settings.NewService(db)
}

func flag(value bool) []settings.Update {
	return []settings.Update{{Key: settings.KeyAllowNegativeStock, Value: settings.Boolean(value)}}
}

func storedRows(t *testing.T, db *sqlx.DB) int {
	t.Helper()
	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, "SELECT count(*) FROM settings"))
	return count
}

func allowed(t *testing.T, db *sqlx.DB, service *settings.Service) bool {
	t.Helper()
	found, err := service.AllowNegativeStock(t.Context(), db)
	require.NoError(t, err)
	return found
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
			Key:          settings.KeyAllowNegativeStock,
			Section:      settings.SectionStock,
			Type:         settings.TypeBoolean,
			Value:        settings.Boolean(true),
			DefaultValue: settings.Boolean(true),
		}}, list)
	})

	t.Run("shows the stored value", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.Update(t.Context(), flag(false)))

		list, err := service.List(t.Context())

		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, settings.Boolean(false), list[0].Value)
	})

	t.Run("fails without a database", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := reset(t, db).List(ctx)

		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestAllowNegativeStock(t *testing.T) {
	db := testdb.New(t)

	t.Run("allowed by default", func(t *testing.T) {
		assert.True(t, allowed(t, db, reset(t, db)))
	})

	t.Run("reads the database on every call", func(t *testing.T) {
		service := reset(t, db)
		assert.True(t, allowed(t, db, service))

		store(t, db, storedFlag)

		assert.False(t, allowed(t, db, service))
	})

	t.Run("reads inside the transaction of the caller", func(t *testing.T) {
		service := reset(t, db)
		tx, err := db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		_, err = tx.ExecContext(t.Context(), storedFlag)
		require.NoError(t, err)

		inside, insideErr := service.AllowNegativeStock(t.Context(), tx)
		require.NoError(t, tx.Rollback())

		require.NoError(t, insideErr)
		assert.False(t, inside)
	})

	t.Run("ignores a stored number", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, "INSERT INTO settings (key, value) VALUES ('allow_negative_stock', '0')")
		logs := testutil.CaptureLogs(t)

		assert.True(t, allowed(t, db, service))
		assert.Contains(t, logs.String(), `"msg":"stored setting ignored"`)
		assert.Contains(t, logs.String(), `"level":"WARN"`)
	})

	t.Run("ignores a stored text", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, `INSERT INTO settings (key, value) VALUES ('allow_negative_stock', '"false"')`)
		logs := testutil.CaptureLogs(t)

		assert.True(t, allowed(t, db, service))
		assert.Contains(t, logs.String(), `"msg":"stored setting ignored"`)
	})

	t.Run("ignores a key without definition", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, "INSERT INTO settings (key, value) VALUES ('payment_terms_days', '45')")

		list, err := service.List(t.Context())

		require.NoError(t, err)
		assert.Len(t, list, 1)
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

		require.NoError(t, service.Update(t.Context(), flag(false)))

		assert.False(t, allowed(t, db, service))
		page := history(t, service)
		require.Len(t, page.Items, 1)
		assert.Equal(t, settings.Boolean(true), page.Items[0].OldValue)
		assert.Equal(t, settings.Boolean(false), page.Items[0].NewValue)
	})

	t.Run("the present value changes nothing", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.Update(t.Context(), flag(false)))

		require.NoError(t, service.Update(t.Context(), flag(false)))

		assert.Equal(t, 1, history(t, service).Total)
	})

	t.Run("the default removes the row", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.Update(t.Context(), flag(false)))

		require.NoError(t, service.Update(t.Context(), flag(true)))

		assert.Zero(t, storedRows(t, db))
		assert.Equal(t, 2, history(t, service).Total)
	})

	t.Run("the default over an ignored row removes it without history", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, "INSERT INTO settings (key, value) VALUES ('allow_negative_stock', '0')")
		testutil.CaptureLogs(t)

		require.NoError(t, service.Update(t.Context(), flag(true)))

		assert.Zero(t, storedRows(t, db))
		assert.Zero(t, history(t, service).Total)
	})

	t.Run("refuses the wrong type", func(t *testing.T) {
		assertRefused(t, reset(t, db),
			[]settings.Update{{Key: settings.KeyAllowNegativeStock, Value: settings.Value{}}},
			apperr.FieldError{Location: "body.values[0].value", Code: apperr.FieldInvalid})
	})

	t.Run("reports every problem and stores nothing", func(t *testing.T) {
		service := reset(t, db)

		assertRefused(t, service,
			[]settings.Update{
				{Key: settings.KeyAllowNegativeStock, Value: settings.Boolean(false)},
				{Key: settings.KeyAllowNegativeStock, Value: settings.Boolean(true)},
				{Key: "unknown", Value: settings.Boolean(true)},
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
			wg.Go(func() { results <- service.Update(t.Context(), flag(number%2 == 0)) })
		}
		wg.Wait()
		close(results)

		for err := range results {
			require.NoError(t, err)
		}
		page := history(t, service)
		require.NotEmpty(t, page.Items)
		assert.Equal(t, settings.Boolean(true), page.Items[len(page.Items)-1].OldValue)
		for index := range len(page.Items) - 1 {
			assert.Equal(t, page.Items[index+1].NewValue, page.Items[index].OldValue)
			assert.NotEqual(t, page.Items[index].NewValue, page.Items[index].OldValue)
		}
		assert.Equal(t, page.Items[0].NewValue, settings.Boolean(allowed(t, db, service)))
	})

	t.Run("fails and stores nothing when the history cannot be written", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, "ALTER TABLE setting_changes ADD CONSTRAINT refuse_all CHECK (false) NOT VALID")
		t.Cleanup(func() {
			_, err := db.ExecContext(context.Background(), "ALTER TABLE setting_changes DROP CONSTRAINT refuse_all")
			require.NoError(t, err)
		})

		require.ErrorContains(t, service.Update(t.Context(), flag(false)), "record setting change")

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
		require.NoError(t, service.Update(t.Context(), flag(false)))
		require.NoError(t, service.Update(t.Context(), flag(true)))
		require.NoError(t, service.Update(t.Context(), flag(false)))

		page, err := service.Changes(t.Context(), httpapi.Paging{Page: 2, PageSize: 2})

		require.NoError(t, err)
		assert.Equal(t, 3, page.Total)
		require.Len(t, page.Items, 1)
		assert.Equal(t, settings.Boolean(false), page.Items[0].NewValue)
		assert.Equal(t, "UTC", page.Items[0].ChangedAt.Location().String())
	})

	t.Run("hides the changes of a removed key", func(t *testing.T) {
		service := reset(t, db)
		store(t, db, "INSERT INTO setting_changes (key, old_value, new_value) VALUES ('payment_terms_days', '30', '45')")
		require.NoError(t, service.Update(t.Context(), flag(false)))

		page := history(t, service)

		require.Len(t, page.Items, 1)
		assert.Equal(t, 1, page.Total)
		assert.Equal(t, settings.KeyAllowNegativeStock, page.Items[0].Key)
	})

	t.Run("fails without a database", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := reset(t, db).Changes(ctx, httpapi.Paging{Page: 1, PageSize: 1})

		require.ErrorIs(t, err, context.Canceled)
	})
}
