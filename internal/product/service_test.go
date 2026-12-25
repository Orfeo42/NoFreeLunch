package product_test

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	unknownID    = 999
	staleVersion = 9
	pageSize     = 20

	ordinaryRate = 1
	reducedRate  = 2

	insertTaken = `INSERT INTO products (code, name, net_unit_price, vat_rate_id, kind)
		VALUES ('ab-1', 'Held', 100, 1, 'goods')`
	archiveRate = "UPDATE vat_rates SET archived_at = now() WHERE id = 1"
)

func reset(t *testing.T, db *sqlx.DB) *product.Service {
	t.Helper()
	_, err := db.ExecContext(t.Context(), "TRUNCATE credit_uses, payments, invoice_lines, invoices, order_lines, orders, stock_movements, products RESTART IDENTITY")
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), "UPDATE vat_rates SET archived_at = NULL, is_default = false")
	require.NoError(t, err)
	return product.NewService(db)
}

func draft() product.Draft {
	return product.Draft{
		Code: "AB-1", Name: "Widget", NetUnitPrice: "0.29", VatRateID: ordinaryRate, Kind: product.KindGoods,
	}
}

func named(code, name, price string) product.Draft {
	made := draft()
	made.Code, made.Name, made.NetUnitPrice = code, name, price
	return made
}

func create(t *testing.T, service *product.Service, made product.Draft) product.Product {
	t.Helper()
	created, err := service.Create(t.Context(), made, 0)
	require.NoError(t, err)
	return created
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

func filter() product.Filter {
	return product.Filter{
		Status: httpapi.StatusActive, Sort: product.SortName, Direction: httpapi.Ascending,
		Paging: httpapi.Paging{Page: 1, PageSize: pageSize},
	}
}

func sorted(sort product.Sort, direction httpapi.Direction) product.Filter {
	made := filter()
	made.Sort, made.Direction = sort, direction
	return made
}

func searched(text string) product.Filter {
	made := filter()
	made.Search = text
	return made
}

func assertCodes(t *testing.T, service *product.Service, asked product.Filter, total int, codes ...string) {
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

func TestList(t *testing.T) {
	db := testdb.New(t)
	service := reset(t, db)
	create(t, service, named("b", "Èlite", "10"))
	create(t, service, named("C", "elica", "2"))
	create(t, service, named("a", "elmo", "10"))
	gone := create(t, service, named("d", "zeta", "1"))
	_, err := service.Archive(t.Context(), gone.ID)
	require.NoError(t, err)

	t.Run("by name", func(t *testing.T) {
		assertCodes(t, service, filter(), 3, "C", "b", "a")
	})

	t.Run("by name descending", func(t *testing.T) {
		assertCodes(t, service, sorted(product.SortName, httpapi.Descending), 3, "a", "b", "C")
	})

	t.Run("by code", func(t *testing.T) {
		assertCodes(t, service, sorted(product.SortCode, httpapi.Ascending), 3, "a", "b", "C")
	})

	t.Run("by code descending", func(t *testing.T) {
		assertCodes(t, service, sorted(product.SortCode, httpapi.Descending), 3, "C", "b", "a")
	})

	t.Run("by price with the id last", func(t *testing.T) {
		assertCodes(t, service, sorted(product.SortNetUnitPrice, httpapi.Ascending), 3, "C", "b", "a")
	})

	t.Run("by price descending with the id last", func(t *testing.T) {
		assertCodes(t, service, sorted(product.SortNetUnitPrice, httpapi.Descending), 3, "b", "a", "C")
	})

	t.Run("archived", func(t *testing.T) {
		asked := filter()
		asked.Status = httpapi.StatusArchived

		assertCodes(t, service, asked, 1, "d")
	})

	t.Run("all", func(t *testing.T) {
		asked := filter()
		asked.Status = httpapi.StatusAll

		assertCodes(t, service, asked, 4, "C", "b", "a", "d")
	})

	t.Run("second page", func(t *testing.T) {
		asked := filter()
		asked.Paging = httpapi.Paging{Page: 2, PageSize: 2}

		assertCodes(t, service, asked, 3, "a")
	})

	t.Run("page after the last", func(t *testing.T) {
		asked := filter()
		asked.Paging = httpapi.Paging{Page: 3, PageSize: 2}

		assertCodes(t, service, asked, 3)
	})

	t.Run("search without accents and case", func(t *testing.T) {
		assertCodes(t, service, searched("ELITE"), 1, "b")
	})

	t.Run("search wants every word in any field", func(t *testing.T) {
		assertCodes(t, service, searched(" elmo  A "), 1, "a")
	})

	t.Run("search without wildcards", func(t *testing.T) {
		assertCodes(t, service, searched("%"), 0)
	})

	t.Run("search finds the description", func(t *testing.T) {
		described := draft()
		described.Code, described.Description = "e", "Caffè tostato"
		added := create(t, service, described)

		assertCodes(t, service, searched("caffe"), 1, "e")

		_, err := service.Archive(t.Context(), added.ID)
		require.NoError(t, err)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := product.NewService(closed).List(t.Context(), filter())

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

		_, err := product.NewService(closed).Get(t.Context(), 1)

		require.Error(t, err)
		require.NotErrorIs(t, err, apperr.ErrNotFound)
	})
}

func TestCreate(t *testing.T) {
	db := testdb.New(t)

	t.Run("stores the trimmed product with its rate", func(t *testing.T) {
		created := create(t, reset(t, db), product.Draft{
			Code: " AB-1 ", Name: " Widget ", Description: " Round ", Unit: " pz ", NetUnitPrice: "0.29",
			VatRateID: ordinaryRate, Kind: product.KindGoods, TrackStock: true,
		})

		assert.Equal(t, "AB-1", created.Code)
		assert.Equal(t, "Widget", created.Name)
		assert.Equal(t, "Round", created.Description)
		assert.Equal(t, "pz", created.Unit)
		assert.Equal(t, "0.29", created.NetUnitPrice.String())
		assert.Equal(t, "Aliquota ordinaria", created.VatRate.Description)
		assert.Equal(t, "22", created.VatRate.Percentage.String())
		assert.True(t, created.TrackStock)
		assert.False(t, created.Archived)
		assert.Equal(t, int64(1), created.Version)
	})

	t.Run("reports every problem together", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, draft())

		_, err := service.Create(t.Context(), product.Draft{
			Code: " ab-1 ", Name: " ", NetUnitPrice: "1,5", VatRateID: unknownID,
			Kind: product.KindService, TrackStock: true,
		}, 1)

		assertFields(t, err,
			field("body.version", apperr.FieldInvalid),
			field("body.code", apperr.FieldAlreadyUsed),
			field("body.name", apperr.FieldRequired),
			field("body.net_unit_price", apperr.FieldInvalid),
			field("body.vat_rate_id", apperr.FieldInvalid),
			field("body.track_stock", apperr.FieldInvalid))
	})

	t.Run("blank code and price out of range", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), named("  ", "Widget", "10000000"), 0)

		assertFields(t, err,
			field("body.code", apperr.FieldRequired),
			field("body.net_unit_price", apperr.FieldOutOfRange))
	})

	t.Run("code of an archived product", func(t *testing.T) {
		service := reset(t, db)
		old := create(t, service, draft())
		_, err := service.Archive(t.Context(), old.ID)
		require.NoError(t, err)

		_, err = service.Create(t.Context(), named("ab-1", "Widget", "1"), 0)

		assertFields(t, err, field("body.code", apperr.FieldAlreadyUsed))
	})

	t.Run("code with another case of an accented letter", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, named("È1", "Widget", "1"))

		_, err := service.Create(t.Context(), named("è1", "Widget", "1"), 0)

		assertFields(t, err, field("body.code", apperr.FieldAlreadyUsed))
	})

	t.Run("archived rate", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, begin(t, db, archiveRate).Commit())

		_, err := service.Create(t.Context(), draft(), 0)

		assertFields(t, err, field("body.vat_rate_id", apperr.FieldInvalid))
	})

	t.Run("same code created at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		holder := begin(t, db, insertTaken)
		done := make(chan error, 1)
		go func() {
			_, err := service.Create(t.Context(), draft(), 0)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.code", apperr.FieldAlreadyUsed))
	})

	t.Run("rate archived at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		holder := begin(t, db, archiveRate)
		done := make(chan error, 1)
		go func() {
			_, err := service.Create(t.Context(), draft(), 0)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.vat_rate_id", apperr.FieldInvalid))
	})

	t.Run("waits for a change of the rate", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		holder := begin(t, db, "SELECT id FROM vat_rates WHERE id = 1 FOR UPDATE")
		done := make(chan error, 1)
		go func() {
			_, err := service.Create(t.Context(), draft(), 0)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.NoError(t, <-done)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := product.NewService(closed).Create(t.Context(), draft(), 0)

		require.Error(t, err)
	})
}

func TestUpdate(t *testing.T) {
	db := testdb.New(t)

	t.Run("saves every field and raises the version", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft())
		changed := product.Draft{
			Code: "ab-1", Name: "Hour", Description: "Work", Unit: "h", NetUnitPrice: "40",
			VatRateID: reducedRate, Kind: product.KindService,
		}

		saved, err := service.Update(t.Context(), created.ID, changed, created.Version)

		require.NoError(t, err)
		assert.Equal(t, "ab-1", saved.Code)
		assert.Equal(t, "Hour", saved.Name)
		assert.Equal(t, "Work", saved.Description)
		assert.Equal(t, "h", saved.Unit)
		assert.Equal(t, "40.00", saved.NetUnitPrice.String())
		assert.Equal(t, int64(reducedRate), saved.VatRate.ID)
		assert.Equal(t, product.KindService, saved.Kind)
		assert.Equal(t, int64(2), saved.Version)
	})

	t.Run("old version", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft())

		_, err := service.Update(t.Context(), created.ID, draft(), staleVersion)

		require.ErrorIs(t, err, apperr.ErrOutdated)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Update(t.Context(), unknownID, draft(), 1)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("code of another product", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, draft())
		other := create(t, service, named("CD-2", "Widget", "1"))

		_, err := service.Update(t.Context(), other.ID, draft(), other.Version)

		assertFields(t, err, field("body.code", apperr.FieldAlreadyUsed))
	})

	t.Run("keeps its own archived rate and refuses another", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft())
		require.NoError(t, begin(t, db, "UPDATE vat_rates SET archived_at = now() WHERE id IN (1, 2)").Commit())
		moved := draft()
		moved.VatRateID = reducedRate

		kept, keptErr := service.Update(t.Context(), created.ID, draft(), created.Version)
		_, movedErr := service.Update(t.Context(), created.ID, moved, kept.Version)

		require.NoError(t, keptErr)
		assert.True(t, kept.VatRate.Archived)
		assertFields(t, movedErr, field("body.vat_rate_id", apperr.FieldInvalid))
	})

	t.Run("edits an archived product", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft())
		archived, err := service.Archive(t.Context(), created.ID)
		require.NoError(t, err)

		saved, err := service.Update(t.Context(), created.ID, draft(), archived.Version)

		require.NoError(t, err)
		assert.True(t, saved.Archived)
	})

	t.Run("archived at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		created := create(t, service, draft())
		holder := begin(t, db, "UPDATE products SET archived_at = now(), version = version + 1")
		done := make(chan error, 1)
		go func() {
			_, err := service.Update(t.Context(), created.ID, draft(), created.Version)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrOutdated)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := product.NewService(closed).Update(t.Context(), 1, draft(), 1)

		require.Error(t, err)
	})
}

func TestArchive(t *testing.T) {
	db := testdb.New(t)

	t.Run("raises the version only once", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft())

		first, firstErr := service.Archive(t.Context(), created.ID)
		again, againErr := service.Archive(t.Context(), created.ID)

		require.NoError(t, firstErr)
		require.NoError(t, againErr)
		assert.True(t, first.Archived)
		assert.Equal(t, int64(2), first.Version)
		assert.Equal(t, first, again)
	})

	t.Run("keeps a change saved at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		created := create(t, service, draft())
		holder := begin(t, db, "UPDATE products SET name = 'Changed', version = version + 1")
		done := make(chan product.Product, 1)
		go func() {
			archived, err := service.Archive(t.Context(), created.ID)
			assert.NoError(t, err)
			done <- archived
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())
		got := <-done

		assert.Equal(t, "Changed", got.Name)
		assert.True(t, got.Archived)
		assert.Equal(t, int64(3), got.Version)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Archive(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := product.NewService(closed).Archive(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestRestore(t *testing.T) {
	db := testdb.New(t)

	t.Run("raises the version only when something changes", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft())
		untouched, err := service.Restore(t.Context(), created.ID)
		require.NoError(t, err)
		_, err = service.Archive(t.Context(), created.ID)
		require.NoError(t, err)

		restored, err := service.Restore(t.Context(), created.ID)

		require.NoError(t, err)
		assert.Equal(t, created, untouched)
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

		_, err := product.NewService(closed).Restore(t.Context(), 1)

		require.Error(t, err)
	})
}

func tracked(minimum string) product.Draft {
	made := draft()
	made.TrackStock = true
	if minimum != "" {
		made.MinimumQuantity = &minimum
	}
	return made
}

func firstLoad(t *testing.T, db *sqlx.DB, id int64) *sqlx.Tx {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	movements := stock.NewService(db, settings.NewService(db), time.Now)
	require.NoError(t, movements.Record(t.Context(), tx,
		[]stock.Entry{{ProductID: id, Kind: stock.KindLoad, Date: time.Now(), Quantity: 1000}}))
	return tx
}

func TestMinimumQuantity(t *testing.T) {
	db := testdb.New(t)

	t.Run("none", func(t *testing.T) {
		created := create(t, reset(t, db), tracked(""))

		assert.Nil(t, created.MinimumQuantity)
	})

	t.Run("zero is a minimum", func(t *testing.T) {
		created := create(t, reset(t, db), tracked("0.000"))

		require.NotNil(t, created.MinimumQuantity)
		assert.Equal(t, "0", created.MinimumQuantity.String())
	})

	t.Run("removed again", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, tracked("2"))

		saved, err := service.Update(t.Context(), created.ID, tracked(""), created.Version)

		require.NoError(t, err)
		assert.Nil(t, saved.MinimumQuantity)
	})

	t.Run("empty text", func(t *testing.T) {
		made := tracked("")
		made.MinimumQuantity = new("")

		_, err := reset(t, db).Create(t.Context(), made, 0)

		assertFields(t, err, field("body.minimum_quantity", apperr.FieldInvalid))
	})

	t.Run("stored in its canonical form", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, tracked("2.500"))

		saved, err := service.Update(t.Context(), created.ID, tracked("12.125"), created.Version)

		require.NoError(t, err)
		assert.Equal(t, "2.5", created.MinimumQuantity.String())
		assert.Equal(t, "12.125", saved.MinimumQuantity.String())
	})

	t.Run("without stock tracking", func(t *testing.T) {
		made := draft()
		made.MinimumQuantity = new("0")

		_, err := reset(t, db).Create(t.Context(), made, 0)

		assertFields(t, err, field("body.minimum_quantity", apperr.FieldInvalid))
	})

	t.Run("negative", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), tracked("-1"), 0)

		assertFields(t, err, field("body.minimum_quantity", apperr.FieldInvalid))
	})

	t.Run("not a number", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), tracked("1,5"), 0)

		assertFields(t, err, field("body.minimum_quantity", apperr.FieldInvalid))
	})

	t.Run("out of range", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), tracked("10000000"), 0)

		assertFields(t, err, field("body.minimum_quantity", apperr.FieldOutOfRange))
	})
}

func TestUpdateWithMovements(t *testing.T) {
	db := testdb.New(t)

	t.Run("tracking goes off without movements", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, tracked(""))

		saved, err := service.Update(t.Context(), created.ID, draft(), created.Version)

		require.NoError(t, err)
		assert.False(t, saved.TrackStock)
	})

	t.Run("tracking stays on with movements", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, tracked(""))
		require.NoError(t, firstLoad(t, db, created.ID).Commit())

		_, offErr := service.Update(t.Context(), created.ID, draft(), created.Version)
		made := draft()
		made.Kind = product.KindService
		_, serviceErr := service.Update(t.Context(), created.ID, made, created.Version)
		_, keptErr := service.Update(t.Context(), created.ID, tracked("3"), created.Version)

		assertFields(t, offErr, field("body.track_stock", apperr.FieldInUse))
		assertFields(t, serviceErr, field("body.track_stock", apperr.FieldInUse))
		require.NoError(t, keptErr)
	})

	t.Run("first movement recorded at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		created := create(t, service, tracked(""))
		holder := firstLoad(t, db, created.ID)
		done := make(chan error, 1)
		go func() {
			_, err := service.Update(t.Context(), created.ID, draft(), created.Version)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.track_stock", apperr.FieldInUse))
	})
}

func TestExists(t *testing.T) {
	db := testdb.New(t)

	t.Run("after the first product", func(t *testing.T) {
		service := reset(t, db)
		before, err := service.Exists(t.Context())
		require.NoError(t, err)
		create(t, service, draft())

		after, err := service.Exists(t.Context())

		require.NoError(t, err)
		assert.False(t, before)
		assert.True(t, after)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := product.NewService(closed).Exists(t.Context())

		require.Error(t, err)
	})
}
