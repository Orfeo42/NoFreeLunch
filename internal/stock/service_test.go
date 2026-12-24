package stock_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	unknownID = 999
	writers   = 8
	pageSize  = 20
	rounds    = 10
	today     = "2026-03-10"
	unit      = amount.Quantity(1000)

	forbidNegative = "INSERT INTO settings (key, value) VALUES ('allow_negative_stock', 'false')"
	countRows      = "SELECT count(*) FROM stock_movements"
)

func now() time.Time {
	return time.Date(2026, time.March, 9, 23, 30, 0, 0, time.UTC)
}

func reset(t *testing.T, db *sqlx.DB) *stock.Service {
	t.Helper()
	execute(t, db, "TRUNCATE credit_uses, payments, invoice_lines, invoices, order_lines, orders, stock_movements, products, settings, setting_changes RESTART IDENTITY")
	return stock.NewService(db, settings.NewService(db), now)
}

func execute(t *testing.T, db *sqlx.DB, statement string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), statement)
	require.NoError(t, err)
}

func add(t *testing.T, db *sqlx.DB, code, name, minimum string) int64 {
	t.Helper()
	draft := product.Draft{
		Code: code, Name: name, Unit: "pz", NetUnitPrice: "1", VatRateID: 1, Kind: product.KindGoods,
		TrackStock: true,
	}
	if minimum != "" {
		draft.MinimumQuantity = &minimum
	}
	created, err := product.NewService(db).Create(t.Context(), draft, 0)
	require.NoError(t, err)
	return created.ID
}

func addUntracked(t *testing.T, db *sqlx.DB, kind product.Kind) int64 {
	t.Helper()
	created, err := product.NewService(db).Create(t.Context(), product.Draft{
		Code: "U-1", Name: "Untracked", NetUnitPrice: "1", VatRateID: 1, Kind: kind,
	}, 0)
	require.NoError(t, err)
	return created.ID
}

func load(quantity string) stock.Draft {
	return stock.Draft{Kind: stock.KindLoad, Date: today, Quantity: quantity}
}

func unload(quantity string) stock.Draft {
	return stock.Draft{Kind: stock.KindUnload, Date: today, Quantity: quantity}
}

func correction(quantity string) stock.Draft {
	return stock.Draft{Kind: stock.KindCorrection, Date: today, Quantity: quantity, Reason: "count"}
}

func dated(date string) stock.Draft {
	made := load("1")
	made.Date = date
	return made
}

func move(t *testing.T, service *stock.Service, id int64, draft stock.Draft) string {
	t.Helper()
	level, err := service.Create(t.Context(), id, draft)
	require.NoError(t, err)
	return level.OnHand.String()
}

func onHand(t *testing.T, service *stock.Service, id int64) string {
	t.Helper()
	level, err := service.Level(t.Context(), id)
	require.NoError(t, err)
	return level.OnHand.String()
}

func stored(t *testing.T, db *sqlx.DB) int {
	t.Helper()
	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, countRows))
	return count
}

func entry(id int64, kind stock.Kind, quantity amount.Quantity, location string) stock.Entry {
	return stock.Entry{ProductID: id, Kind: kind, Date: now(), Quantity: quantity, Location: location}
}

func begin(t *testing.T, db *sqlx.DB) *sqlx.Tx {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	return tx
}

func record(t *testing.T, db *sqlx.DB, service *stock.Service, entries ...stock.Entry) error {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	if err != nil {
		return err
	}
	if err := service.Record(t.Context(), tx, entries); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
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

func assertRefused(t *testing.T, db *sqlx.DB, draft stock.Draft, want ...apperr.FieldError) {
	t.Helper()
	service := reset(t, db)

	_, err := service.Create(t.Context(), add(t, db, "A", "Alpha", ""), draft)

	assertFields(t, err, want...)
	assert.Zero(t, stored(t, db))
}

func filter() stock.Filter {
	return stock.Filter{
		Status: httpapi.StatusActive, Sort: stock.SortName, Direction: httpapi.Ascending,
		Paging: httpapi.Paging{Page: 1, PageSize: pageSize},
	}
}

func sorted(sort stock.Sort, direction httpapi.Direction) stock.Filter {
	made := filter()
	made.Sort, made.Direction = sort, direction
	return made
}

func assertListed(t *testing.T, service *stock.Service, asked stock.Filter, total int, codes ...string) {
	t.Helper()
	page, err := service.List(t.Context(), asked)
	require.NoError(t, err)
	got := make([]string, 0, len(page.Items))
	for _, item := range page.Items {
		got = append(got, item.Code)
	}
	assert.Equal(t, append([]string{}, codes...), got)
	assert.Equal(t, total, page.Total)
}

func TestCreate(t *testing.T) {
	db := testdb.New(t)

	t.Run("sums load, unload and correction", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")

		loaded := move(t, service, id, load("10.5"))
		unloaded := move(t, service, id, unload("3"))
		corrected := move(t, service, id, correction("-0.125"))
		raised := move(t, service, id, correction("2"))

		assert.Equal(t, []string{"10.5", "7.5", "7.375", "9.375"}, []string{loaded, unloaded, corrected, raised})
	})

	t.Run("goes below zero when allowed", func(t *testing.T) {
		service := reset(t, db)

		assert.Equal(t, "-2", move(t, service, add(t, db, "A", "Alpha", ""), unload("2")))
	})

	t.Run("refuses to go below zero when forbidden", func(t *testing.T) {
		service := reset(t, db)
		execute(t, db, forbidNegative)
		id := add(t, db, "A", "Alpha", "")
		move(t, service, id, load("2"))

		_, unloadErr := service.Create(t.Context(), id, unload("2.001"))
		_, correctionErr := service.Create(t.Context(), id, correction("-3"))

		assertFields(t, unloadErr, field("body.quantity", apperr.FieldStockTooLow))
		assertFields(t, correctionErr, field("body.quantity", apperr.FieldStockTooLow))
		assert.Equal(t, 1, stored(t, db))
		assert.Equal(t, "0", move(t, service, id, unload("2")))
	})

	t.Run("raises a negative stock when forbidden", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		move(t, service, id, unload("5"))
		execute(t, db, forbidNegative)

		assert.Equal(t, "-4", move(t, service, id, load("1")))
		assert.Equal(t, "-3", move(t, service, id, correction("1")))
	})

	t.Run("accepts an archived product", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		_, err := product.NewService(db).Archive(t.Context(), id)
		require.NoError(t, err)

		assert.Equal(t, "1", move(t, service, id, load("1")))
	})

	t.Run("refuses a service", func(t *testing.T) {
		service := reset(t, db)

		_, err := service.Create(t.Context(), addUntracked(t, db, product.KindService), load("1"))

		require.ErrorIs(t, err, apperr.ErrConflict)
		assert.Zero(t, stored(t, db))
	})

	t.Run("refuses goods without stock tracking", func(t *testing.T) {
		service := reset(t, db)

		_, err := service.Create(t.Context(), addUntracked(t, db, product.KindGoods), load("1"))

		require.ErrorIs(t, err, apperr.ErrConflict)
	})

	t.Run("unknown product", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), unknownID, load("1"))

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("zero load", func(t *testing.T) {
		assertRefused(t, db, load("0"), field("body.quantity", apperr.FieldInvalid))
	})

	t.Run("negative load", func(t *testing.T) {
		assertRefused(t, db, load("-1"), field("body.quantity", apperr.FieldInvalid))
	})

	t.Run("negative unload", func(t *testing.T) {
		assertRefused(t, db, unload("-1"), field("body.quantity", apperr.FieldInvalid))
	})

	t.Run("zero correction", func(t *testing.T) {
		assertRefused(t, db, correction("-0"), field("body.quantity", apperr.FieldInvalid))
	})

	t.Run("quantity out of range", func(t *testing.T) {
		assertRefused(t, db, load("10000000"), field("body.quantity", apperr.FieldOutOfRange))
	})

	t.Run("quantity with four decimals", func(t *testing.T) {
		assertRefused(t, db, load("1.0001"), field("body.quantity", apperr.FieldInvalid))
	})

	t.Run("correction without reason", func(t *testing.T) {
		made := correction("1")
		made.Reason = "  "

		assertRefused(t, db, made, field("body.reason", apperr.FieldRequired))
	})

	t.Run("tomorrow in Rome", func(t *testing.T) {
		assertRefused(t, db, dated("2026-03-11"), field("body.date", apperr.FieldOutOfRange))
	})

	t.Run("before 2000", func(t *testing.T) {
		assertRefused(t, db, dated("1999-12-31"), field("body.date", apperr.FieldOutOfRange))
	})

	t.Run("impossible date", func(t *testing.T) {
		assertRefused(t, db, dated("2026-02-30"), field("body.date", apperr.FieldInvalid))
	})

	t.Run("first day of 2000", func(t *testing.T) {
		service := reset(t, db)

		assert.Equal(t, "1", move(t, service, add(t, db, "A", "Alpha", ""), dated("2000-01-01")))
	})

	t.Run("counts simultaneous movements", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		results := make(chan error, writers)
		var wg sync.WaitGroup

		for range writers {
			wg.Go(func() {
				_, err := service.Create(t.Context(), id, load("1"))
				results <- err
			})
		}
		wg.Wait()
		close(results)

		for err := range results {
			require.NoError(t, err)
		}
		assert.Equal(t, "8", onHand(t, service, id))
	})

	t.Run("two unloads at the same moment stay above zero", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		execute(t, db, forbidNegative)
		id := add(t, db, "A", "Alpha", "")
		move(t, service, id, load("5"))
		holder := begin(t, db)
		require.NoError(t, service.Record(t.Context(), holder,
			[]stock.Entry{entry(id, stock.KindUnload, -3*unit, "body.quantity")}))
		done := make(chan error, 1)
		go func() {
			_, err := service.Create(t.Context(), id, unload("3"))
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.quantity", apperr.FieldStockTooLow))
		assert.Equal(t, "2", onHand(t, service, id))
	})

	t.Run("tracking switched off at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		holder := begin(t, db)
		_, err := holder.ExecContext(t.Context(), "UPDATE products SET track_stock = false")
		require.NoError(t, err)
		done := make(chan error, 1)
		go func() {
			_, createErr := service.Create(t.Context(), id, load("1"))
			done <- createErr
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrConflict)
		assert.Zero(t, stored(t, db))
	})

	t.Run("refuses a sum that cannot be represented", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		execute(t, db, `INSERT INTO stock_movements (product_id, kind, movement_date, quantity)
			VALUES (1, 'load', '2026-01-01', 9223372036854775807)`)

		_, createErr := service.Create(t.Context(), id, load("1"))

		require.ErrorContains(t, createErr, "sum stock on hand")
		assert.Equal(t, 1, stored(t, db))
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		service := reset(t, closed)
		require.NoError(t, closed.Close())

		_, err := service.Create(t.Context(), 1, load("1"))

		require.Error(t, err)
	})
}

func TestRecord(t *testing.T) {
	db := testdb.New(t)

	t.Run("nothing to record", func(t *testing.T) {
		require.NoError(t, record(t, db, reset(t, db)))
	})

	t.Run("records several products", func(t *testing.T) {
		service := reset(t, db)
		first, second := add(t, db, "A", "Alpha", ""), add(t, db, "B", "Beta", "")

		require.NoError(t, record(t, db, service,
			entry(second, stock.KindLoad, 2*unit, ""),
			entry(first, stock.KindLoad, unit, ""),
			entry(second, stock.KindUnload, -unit, "")))

		assert.Equal(t, "1", onHand(t, service, first))
		assert.Equal(t, "1", onHand(t, service, second))
	})

	t.Run("names every short product and stores nothing", func(t *testing.T) {
		service := reset(t, db)
		execute(t, db, forbidNegative)
		first, second := add(t, db, "A", "Alpha", ""), add(t, db, "B", "Beta", "")
		third := add(t, db, "C", "Gamma", "")

		err := record(t, db, service,
			entry(first, stock.KindUnload, -unit, "body.lines[0].quantity"),
			entry(third, stock.KindLoad, unit, "body.lines[1].quantity"),
			entry(second, stock.KindUnload, -unit, "body.lines[2].quantity"),
			entry(first, stock.KindUnload, -unit, "body.lines[3].quantity"))

		assertFields(t, err,
			field("body.lines[0].quantity", apperr.FieldStockTooLow),
			field("body.lines[2].quantity", apperr.FieldStockTooLow))
		assert.Zero(t, stored(t, db))
	})

	t.Run("one unknown product refuses all", func(t *testing.T) {
		service := reset(t, db)

		err := record(t, db, service,
			entry(add(t, db, "A", "Alpha", ""), stock.KindLoad, unit, ""),
			entry(unknownID, stock.KindLoad, unit, ""))

		require.ErrorIs(t, err, apperr.ErrNotFound)
		assert.Zero(t, stored(t, db))
	})

	t.Run("locks the lower id first", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		first, second := add(t, db, "A", "Alpha", ""), add(t, db, "B", "Beta", "")
		holder := begin(t, db)
		_, err := holder.ExecContext(t.Context(), "SELECT id FROM products WHERE id = 1 FOR UPDATE")
		require.NoError(t, err)
		done := make(chan error, 1)
		go func() {
			done <- record(t, db, service,
				entry(second, stock.KindLoad, unit, ""), entry(first, stock.KindLoad, unit, ""))
		}()

		testdb.WaitForLock(t, db)
		_, err = db.ExecContext(t.Context(), "SELECT id FROM products WHERE id = 2 FOR UPDATE NOWAIT")
		require.NoError(t, err)
		require.NoError(t, holder.Commit())

		require.NoError(t, <-done)
	})

	t.Run("opposite orders at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		first, second := add(t, db, "A", "Alpha", ""), add(t, db, "B", "Beta", "")
		forward := []stock.Entry{entry(first, stock.KindLoad, unit, ""), entry(second, stock.KindLoad, unit, "")}
		backward := []stock.Entry{entry(second, stock.KindLoad, unit, ""), entry(first, stock.KindLoad, unit, "")}
		results := make(chan error, 2*rounds)
		var wg sync.WaitGroup

		for range rounds {
			wg.Go(func() { results <- record(t, db, service, forward...) })
			wg.Go(func() { results <- record(t, db, service, backward...) })
		}
		wg.Wait()
		close(results)

		for err := range results {
			require.NoError(t, err)
		}
		assert.Equal(t, "20", onHand(t, service, first))
		assert.Equal(t, "20", onHand(t, service, second))
	})
}

func TestMovementsAreFinal(t *testing.T) {
	db := testdb.New(t)
	service := reset(t, db)
	id := add(t, db, "A", "Alpha", "")
	move(t, service, id, load("1"))

	t.Run("no update", func(t *testing.T) {
		_, err := db.ExecContext(t.Context(), "UPDATE stock_movements SET quantity = 2000")

		require.ErrorContains(t, err, "cannot be changed or deleted")
	})

	t.Run("no delete", func(t *testing.T) {
		_, err := db.ExecContext(t.Context(), "DELETE FROM stock_movements")

		require.ErrorContains(t, err, "cannot be changed or deleted")
		assert.Equal(t, "1", onHand(t, service, id))
	})
}

func TestList(t *testing.T) {
	db := testdb.New(t)
	service := reset(t, db)
	elite := add(t, db, "b", "Èlite", "5")
	elica := add(t, db, "C", "elica", "1")
	elmo := add(t, db, "a", "elmo", "")
	gone := add(t, db, "d", "zeta", "1")
	addUntracked(t, db, product.KindService)
	move(t, service, elite, load("3"))
	move(t, service, elica, load("1"))
	move(t, service, elmo, unload("2"))
	_, err := product.NewService(db).Archive(t.Context(), gone)
	require.NoError(t, err)

	t.Run("by name", func(t *testing.T) {
		assertListed(t, service, filter(), 3, "C", "b", "a")
	})

	t.Run("by name descending", func(t *testing.T) {
		assertListed(t, service, sorted(stock.SortName, httpapi.Descending), 3, "a", "b", "C")
	})

	t.Run("by code", func(t *testing.T) {
		assertListed(t, service, sorted(stock.SortCode, httpapi.Ascending), 3, "a", "b", "C")
	})

	t.Run("by code descending", func(t *testing.T) {
		assertListed(t, service, sorted(stock.SortCode, httpapi.Descending), 3, "C", "b", "a")
	})

	t.Run("by quantity on hand", func(t *testing.T) {
		assertListed(t, service, sorted(stock.SortOnHand, httpapi.Ascending), 3, "a", "C", "b")
	})

	t.Run("by quantity on hand descending", func(t *testing.T) {
		assertListed(t, service, sorted(stock.SortOnHand, httpapi.Descending), 3, "b", "C", "a")
	})

	t.Run("below a set minimum only", func(t *testing.T) {
		asked := filter()
		asked.BelowMinimum = true

		assertListed(t, service, asked, 1, "b")
	})

	t.Run("archived", func(t *testing.T) {
		asked := filter()
		asked.Status = httpapi.StatusArchived

		assertListed(t, service, asked, 1, "d")
	})

	t.Run("all", func(t *testing.T) {
		asked := filter()
		asked.Status = httpapi.StatusAll

		assertListed(t, service, asked, 4, "C", "b", "a", "d")
	})

	t.Run("search by words of code and name", func(t *testing.T) {
		asked := filter()
		asked.Search = "ELITE b"

		assertListed(t, service, asked, 1, "b")
	})

	t.Run("second page", func(t *testing.T) {
		asked := filter()
		asked.Paging = httpapi.Paging{Page: 2, PageSize: 2}

		assertListed(t, service, asked, 3, "a")
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		broken := reset(t, closed)
		require.NoError(t, closed.Close())

		_, err := broken.List(t.Context(), filter())

		require.Error(t, err)
	})
}

func TestLevel(t *testing.T) {
	db := testdb.New(t)

	t.Run("is zero without movements and below the minimum", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "1")

		level, err := service.Level(t.Context(), id)

		require.NoError(t, err)
		assert.Equal(t, stock.Level{
			ID: id, Code: "A", Name: "Alpha", Unit: "pz", MinimumQuantity: new(unit), BelowMinimum: true,
		}, level)
	})

	t.Run("below zero is below a minimum of zero", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "0")

		level, err := service.Create(t.Context(), id, stock.Draft{Kind: stock.KindUnload, Date: "2026-01-02", Quantity: "1"})

		require.NoError(t, err)
		assert.True(t, level.BelowMinimum)
		assert.True(t, level.BelowZero)
	})

	t.Run("below zero without a minimum", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")

		level, err := service.Create(t.Context(), id, stock.Draft{Kind: stock.KindUnload, Date: "2026-01-02", Quantity: "1"})

		require.NoError(t, err)
		assert.Nil(t, level.MinimumQuantity)
		assert.False(t, level.BelowMinimum)
		assert.True(t, level.BelowZero)
	})

	t.Run("without stock tracking", func(t *testing.T) {
		service := reset(t, db)

		_, err := service.Level(t.Context(), addUntracked(t, db, product.KindService))

		require.ErrorIs(t, err, apperr.ErrConflict)
	})

	t.Run("unknown product", func(t *testing.T) {
		_, err := reset(t, db).Level(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})
}

func TestMovements(t *testing.T) {
	db := testdb.New(t)

	t.Run("newest date first, then newest id, paged", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		move(t, service, id, dated("2026-03-01"))
		move(t, service, id, unload("2"))
		move(t, service, id, dated("2026-03-01"))

		first, firstErr := service.Movements(t.Context(), id, httpapi.Paging{Page: 1, PageSize: 2})
		second, secondErr := service.Movements(t.Context(), id, httpapi.Paging{Page: 2, PageSize: 2})

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		require.Len(t, first.Items, 2)
		require.Len(t, second.Items, 1)
		assert.Equal(t, []int64{2, 3, 1}, []int64{first.Items[0].ID, first.Items[1].ID, second.Items[0].ID})
		assert.Equal(t, 3, first.Total)
		assert.Equal(t, today, first.Items[0].Date)
		assert.Equal(t, -2*unit, first.Items[0].Quantity)
		assert.Equal(t, "UTC", first.Items[0].RecordedAt.Location().String())
	})

	t.Run("empty and not null", func(t *testing.T) {
		service := reset(t, db)

		page, err := service.Movements(t.Context(), add(t, db, "A", "Alpha", ""), filter().Paging)

		require.NoError(t, err)
		assert.NotNil(t, page.Items)
		assert.Empty(t, page.Items)
	})

	t.Run("unknown product", func(t *testing.T) {
		_, err := reset(t, db).Movements(t.Context(), unknownID, filter().Paging)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		broken := reset(t, closed)
		require.NoError(t, closed.Close())

		_, err := broken.Movements(t.Context(), 1, filter().Paging)

		require.Error(t, err)
	})
}
