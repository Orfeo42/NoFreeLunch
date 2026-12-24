package order_test

import (
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	unknownID = int64(999)
	writers   = 8
	today     = "2026-03-10"

	truncate = `TRUNCATE credit_uses, payments, invoice_lines, invoices, order_lines, orders, document_numbers, stock_movements, products, customers
		RESTART IDENTITY`
	restoreRates = "UPDATE vat_rates SET archived_at = NULL, percentage = 2200 WHERE id = 1"
	breakLines   = `CREATE FUNCTION refuse_line() RETURNS trigger LANGUAGE plpgsql
		AS 'BEGIN RAISE EXCEPTION ''refused''; END';
		CREATE TRIGGER refuse_line BEFORE INSERT ON order_lines FOR EACH ROW EXECUTE FUNCTION refuse_line()`
	repairLines = "DROP TRIGGER refuse_line ON order_lines; DROP FUNCTION refuse_line()"
)

func execute(t *testing.T, db *sqlx.DB, statement string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), statement)
	require.NoError(t, err)
}

func reset(t *testing.T, db *sqlx.DB) *order.Service {
	t.Helper()
	execute(t, db, truncate)
	execute(t, db, restoreRates)
	addCustomer(t, db, "Acme Example")
	return order.NewService(db)
}

func customers(db *sqlx.DB) *customer.Service {
	return customer.NewService(db)
}

func addCustomer(t *testing.T, db *sqlx.DB, name string) int64 {
	t.Helper()
	created, err := customers(db).Create(t.Context(), customer.Details{
		Kind: customer.KindBusiness, Name: name, Address: check.Address{Country: "IT"},
	}, 0)
	require.NoError(t, err)
	return created.ID
}

func addProduct(t *testing.T, db *sqlx.DB, code string, kind product.Kind) int64 {
	t.Helper()
	created, err := product.NewService(db).Create(t.Context(), product.Draft{
		Code: code, Name: code, Unit: "pz", NetUnitPrice: "1", VatRateID: 1, Kind: kind,
	}, 0)
	require.NoError(t, err)
	return created.ID
}

func line(quantity, price string, rate int64) order.LineDraft {
	return order.LineDraft{
		Description: "Widget", Quantity: quantity, Unit: "pz", NetUnitPrice: price, VatRateID: rate,
	}
}

func of(productID int64, drafted order.LineDraft) order.LineDraft {
	drafted.ProductID = &productID
	return drafted
}

func keeping(id int64, drafted order.LineDraft) order.LineDraft {
	drafted.ID = &id
	return drafted
}

func draft(lines ...order.LineDraft) order.Draft {
	return order.Draft{CustomerID: 1, Date: today, Lines: lines}
}

func dated(date string) order.Draft {
	made := draft(line("1", "1", 1))
	made.Date = date
	return made
}

func create(t *testing.T, service *order.Service, made order.Draft) order.Order {
	t.Helper()
	created, err := service.Create(t.Context(), made, 0)
	require.NoError(t, err)
	return created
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

func lineIDs(made order.Order) []int64 {
	ids := make([]int64, 0, len(made.Lines))
	for _, saved := range made.Lines {
		ids = append(ids, saved.ID)
	}
	return ids
}

func TestCreate(t *testing.T) {
	db := testdb.New(t)

	t.Run("product and free lines with two rates, identical to the calculation", func(t *testing.T) {
		service := reset(t, db)
		widget := addProduct(t, db, "W-1", product.KindGoods)
		support := addProduct(t, db, "S-1", product.KindService)
		made := draft(of(widget, line("3", "0.335", 1)), line("2", "10", 2), of(support, line("1", "0.005", 1)))
		expected := "2026-04-01"
		made.ExpectedDeliveryDate, made.Notes = &expected, "  call first  "

		created := create(t, service, made)
		calculated, err := pricing.NewService(vatrate.NewService(db)).Calculate(t.Context(), []pricing.LineDraft{
			{Quantity: "3", NetUnitPrice: "0.335", VatRateID: 1},
			{Quantity: "2", NetUnitPrice: "10", VatRateID: 2},
			{Quantity: "1", NetUnitPrice: "0.005", VatRateID: 1},
		})

		require.NoError(t, err)
		assert.Equal(t, calculated.Totals, created.Totals)
		lineNets := []amount.Money{created.Lines[0].NetCents, created.Lines[1].NetCents, created.Lines[2].NetCents}
		assert.Equal(t, calculated.LineNetCents, lineNets)
		assert.Equal(t, amount.Money(2102), created.Totals.NetCents)
		assert.Equal(t, int64(1), created.Number)
		assert.Equal(t, int64(2026), created.Year)
		assert.Equal(t, "Acme Example", created.CustomerName)
		assert.Equal(t, order.StatusOpen, created.Status)
		assert.Equal(t, "call first", created.Notes)
		assert.Equal(t, &expected, created.ExpectedDeliveryDate)
		assert.Equal(t, int64(1), created.Version)
		assert.Equal(t, "W-1", created.Lines[0].ProductCode)
		assert.Empty(t, created.Lines[1].ProductCode)
		assert.Nil(t, created.Lines[1].ProductID)
	})

	t.Run("keeps its values when the product changes", func(t *testing.T) {
		service := reset(t, db)
		widget := addProduct(t, db, "W-1", product.KindGoods)
		created := create(t, service, draft(of(widget, line("1", "5", 1))))

		_, err := product.NewService(db).Update(t.Context(), widget, product.Draft{
			Code: "W-2", Name: "Other", NetUnitPrice: "100", VatRateID: 2, Kind: product.KindGoods,
		}, 1)
		require.NoError(t, err)
		found, err := service.Get(t.Context(), created.ID)

		require.NoError(t, err)
		assert.Equal(t, created.Totals, found.Totals)
		assert.Equal(t, "Widget", found.Lines[0].Description)
		assert.Equal(t, "W-2", found.Lines[0].ProductCode)
	})

	t.Run("numbers each year from one", func(t *testing.T) {
		service := reset(t, db)

		first := create(t, service, dated(today))
		next := create(t, service, dated("2027-01-01"))
		second := create(t, service, dated("2026-12-31"))

		assert.Equal(t, []int64{1, 1, 2}, []int64{first.Number, next.Number, second.Number})
	})

	t.Run("a failed store leaves no gap", func(t *testing.T) {
		service := reset(t, db)
		execute(t, db, breakLines)

		_, err := service.Create(t.Context(), dated(today), 0)
		execute(t, db, repairLines)

		require.Error(t, err)
		assert.Equal(t, int64(1), create(t, service, dated(today)).Number)
	})

	t.Run("simultaneous creates get different numbers", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		numbers := make([]int64, writers)
		failures := make([]error, writers)
		var group sync.WaitGroup
		for index := range writers {
			group.Go(func() {
				created, err := service.Create(t.Context(), dated(today), 0)
				numbers[index], failures[index] = created.Number, err
			})
		}
		group.Wait()

		for _, err := range failures {
			require.NoError(t, err)
		}
		assert.ElementsMatch(t, []int64{1, 2, 3, 4, 5, 6, 7, 8}, numbers)
	})

	t.Run("reports every field problem together", func(t *testing.T) {
		service := reset(t, db)
		made := draft(line("0", "1", 1), of(unknownID, line("1", "-1", unknownID)), keeping(unknownID, line("1", "1", 1)))
		made.Lines[0].Description = "   "
		before := "2026-03-09"
		made.CustomerID, made.ExpectedDeliveryDate = unknownID, &before

		_, err := service.Create(t.Context(), made, 1)

		assertFields(t, err,
			field("body.version", apperr.FieldInvalid),
			field("body.customer_id", apperr.FieldInvalid),
			field("body.expected_delivery_date", apperr.FieldInvalid),
			field("body.lines[0].description", apperr.FieldRequired),
			field("body.lines[0].quantity", apperr.FieldOutOfRange),
			field("body.lines[1].net_unit_price", apperr.FieldInvalid),
			field("body.lines[1].product_id", apperr.FieldInvalid),
			field("body.lines[1].vat_rate_id", apperr.FieldInvalid),
			field("body.lines[2].id", apperr.FieldInvalid),
		)
	})

	t.Run("a date before the first one", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), dated("1999-12-31"), 0)

		assertFields(t, err, field("body.date", apperr.FieldOutOfRange))
	})

	t.Run("a date after the last one", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), dated("2101-01-01"), 0)

		assertFields(t, err, field("body.date", apperr.FieldOutOfRange))
	})

	t.Run("a date that is none", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), dated("tomorrow"), 0)

		assertFields(t, err, field("body.date", apperr.FieldInvalid))
	})

	t.Run("archived customer, product and rate", func(t *testing.T) {
		service := reset(t, db)
		widget := addProduct(t, db, "W-1", product.KindGoods)
		_, err := customers(db).Archive(t.Context(), 1)
		require.NoError(t, err)
		_, err = product.NewService(db).Archive(t.Context(), widget)
		require.NoError(t, err)
		_, err = vatrate.NewService(db).Archive(t.Context(), 1)
		require.NoError(t, err)

		_, err = service.Create(t.Context(), draft(of(widget, line("1", "1", 1))), 0)

		assertFields(t, err,
			field("body.customer_id", apperr.FieldInvalid),
			field("body.lines[0].product_id", apperr.FieldInvalid),
			field("body.lines[0].vat_rate_id", apperr.FieldInvalid),
		)
	})

	t.Run("takes the percentage saved at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		holder, err := db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		_, err = holder.ExecContext(t.Context(), "UPDATE vat_rates SET percentage = 1000 WHERE id = 1")
		require.NoError(t, err)
		done := make(chan order.Order, 1)
		go func() {
			created, err := service.Create(t.Context(), draft(line("1", "1", 1)), 0)
			assert.NoError(t, err)
			done <- created
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assert.Equal(t, amount.Money(10), (<-done).Totals.VATCents)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := order.NewService(closed).Create(t.Context(), draft(), 0)

		require.Error(t, err)
	})
}

func TestUpdate(t *testing.T) {
	db := testdb.New(t)

	t.Run("keeps, adds, moves and removes lines", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("1", "1", 1), line("2", "2", 1), line("3", "3", 1)))
		ids := lineIDs(created)

		saved, err := service.Update(t.Context(), created.ID,
			draft(keeping(ids[2], line("5", "3", 2)), line("1", "7", 1), keeping(ids[0], line("1", "1", 1))), 1)

		require.NoError(t, err)
		assert.Equal(t, []int64{ids[2], ids[2] + 1, ids[0]}, lineIDs(saved))
		assert.Equal(t, "5", saved.Lines[0].Quantity.String())
		assert.Equal(t, amount.Money(2300), saved.Totals.NetCents)
		assert.Equal(t, int64(2), saved.Version)
		assert.Equal(t, created.Number, saved.Number)
	})

	t.Run("replaces every line", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("1", "1", 1)))

		saved, err := service.Update(t.Context(), created.ID, draft(line("2", "2", 1)), 1)

		require.NoError(t, err)
		require.Len(t, saved.Lines, 1)
		assert.NotEqual(t, created.Lines[0].ID, saved.Lines[0].ID)
	})

	t.Run("keeps what became archived", func(t *testing.T) {
		service := reset(t, db)
		widget := addProduct(t, db, "W-1", product.KindGoods)
		created := create(t, service, draft(of(widget, line("1", "1", 1))))
		_, err := customers(db).Archive(t.Context(), 1)
		require.NoError(t, err)
		_, err = product.NewService(db).Archive(t.Context(), widget)
		require.NoError(t, err)
		_, err = vatrate.NewService(db).Archive(t.Context(), 1)
		require.NoError(t, err)

		_, err = service.Update(t.Context(), created.ID,
			draft(keeping(created.Lines[0].ID, of(widget, line("2", "1", 1)))), 1)

		require.NoError(t, err)
	})

	t.Run("a new line cannot take what another line had", func(t *testing.T) {
		service := reset(t, db)
		widget := addProduct(t, db, "W-1", product.KindGoods)
		created := create(t, service, draft(of(widget, line("1", "1", 1))))
		_, err := product.NewService(db).Archive(t.Context(), widget)
		require.NoError(t, err)
		_, err = vatrate.NewService(db).Archive(t.Context(), 1)
		require.NoError(t, err)
		kept := keeping(created.Lines[0].ID, of(widget, line("1", "1", 1)))

		_, err = service.Update(t.Context(), created.ID, draft(kept, of(widget, line("1", "1", 1))), 1)

		assertFields(t, err,
			field("body.lines[1].product_id", apperr.FieldInvalid),
			field("body.lines[1].vat_rate_id", apperr.FieldInvalid),
		)
	})

	t.Run("a line twice or of another order", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(line("1", "1", 1)))
		other := create(t, service, draft(line("1", "1", 1)))
		kept := keeping(created.Lines[0].ID, line("1", "1", 1))

		_, err := service.Update(t.Context(), created.ID,
			draft(kept, kept, keeping(other.Lines[0].ID, line("1", "1", 1))), 1)

		assertFields(t, err,
			field("body.lines[1].id", apperr.FieldInvalid),
			field("body.lines[2].id", apperr.FieldInvalid),
		)
	})

	t.Run("a date in another year", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, dated(today))

		_, err := service.Update(t.Context(), created.ID, dated("2027-01-01"), 1)

		assertFields(t, err, field("body.date", apperr.FieldOtherYear))
	})

	t.Run("an outdated version", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, dated(today))

		_, err := service.Update(t.Context(), created.ID, dated(today), 2)

		require.ErrorIs(t, err, apperr.ErrOutdated)
	})

	t.Run("an unknown order", func(t *testing.T) {
		_, err := reset(t, db).Update(t.Context(), unknownID, dated(today), 1)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("cancelled at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		created := create(t, service, dated(today))
		holder, err := db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		_, err = holder.ExecContext(t.Context(), "UPDATE orders SET cancelled_at = now(), version = version + 1")
		require.NoError(t, err)
		done := make(chan error, 1)
		go func() {
			_, err := service.Update(t.Context(), created.ID, dated(today), 1)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrOrderNotOpen)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := order.NewService(closed).Update(t.Context(), 1, draft(), 1)

		require.Error(t, err)
	})
}

func TestCancel(t *testing.T) {
	db := testdb.New(t)

	t.Run("keeps number and lines, once", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, dated(today))

		cancelled, err := service.Cancel(t.Context(), created.ID)
		require.NoError(t, err)
		again, err := service.Cancel(t.Context(), created.ID)

		require.NoError(t, err)
		assert.Equal(t, order.StatusCancelled, cancelled.Status)
		assert.Equal(t, int64(2), cancelled.Version)
		assert.Equal(t, cancelled, again)
		assert.Equal(t, created.Number, again.Number)
		assert.Equal(t, created.Lines, again.Lines)
	})

	t.Run("an unknown order", func(t *testing.T) {
		_, err := reset(t, db).Cancel(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := order.NewService(closed).Cancel(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestGet(t *testing.T) {
	db := testdb.New(t)

	t.Run("an unknown order", func(t *testing.T) {
		_, err := reset(t, db).Get(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("stored amounts beyond the limit", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, dated(today))
		execute(t, db, "UPDATE order_lines SET quantity = 9000000000000000000, net_unit_price = 99999999999")

		_, err := service.Get(t.Context(), created.ID)

		require.ErrorIs(t, err, apperr.ErrInternal)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := order.NewService(closed).Get(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestExists(t *testing.T) {
	db := testdb.New(t)

	t.Run("after the first order", func(t *testing.T) {
		service := reset(t, db)
		before, err := service.Exists(t.Context())
		require.NoError(t, err)
		_, err = service.Create(t.Context(), draft(order.LineDraft{
			Description: "Widget", Quantity: "1", NetUnitPrice: "1", VatRateID: 1,
		}), 0)
		require.NoError(t, err)

		after, err := service.Exists(t.Context())

		require.NoError(t, err)
		assert.False(t, before)
		assert.True(t, after)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := order.NewService(closed).Exists(t.Context())

		require.Error(t, err)
	})
}
