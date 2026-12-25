package invoice_test

import (
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/paymentterm"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil/testparty"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	unknownID   = int64(999)
	today       = "2026-03-10"
	dueDay      = "2026-04-09"
	productCode = "W-1"

	truncate = `TRUNCATE credit_uses, payments, invoice_lines, invoices, order_lines, orders, document_numbers, stock_movements, products,
		customers RESTART IDENTITY`
	restoreRates = "UPDATE vat_rates SET archived_at = NULL, is_default = false, percentage = 2200 WHERE id = 1"
)

func execute(t *testing.T, db *sqlx.DB, statement string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), statement)
	require.NoError(t, err)
}

func reset(t *testing.T, db *sqlx.DB) *invoice.Service {
	t.Helper()
	execute(t, db, truncate)
	execute(t, db, restoreRates)
	addCustomer(t, db, "Acme Example")
	return newService(db)
}

func now() time.Time {
	return time.Date(2026, time.March, 9, 23, 30, 0, 0, time.UTC)
}

func newService(db *sqlx.DB) *invoice.Service {
	config := settings.NewService(db)
	return invoice.NewService(db, customers(db), paymentterm.NewService(db), stock.NewService(db, config, now))
}

func customers(db *sqlx.DB) *customer.Service {
	return customer.NewService(db)
}

func addCustomer(t *testing.T, db *sqlx.DB, name string) int64 {
	t.Helper()
	created, err := customers(db).Create(t.Context(), testparty.Customer(name), 0)
	require.NoError(t, err)
	return created.ID
}

func addProduct(t *testing.T, db *sqlx.DB) int64 {
	t.Helper()
	created, err := product.NewService(db).Create(t.Context(), product.Draft{
		Code: productCode, Name: productCode, Unit: "pz", NetUnitPrice: "1", VatRateID: 1, Kind: product.KindGoods,
	}, 0)
	require.NoError(t, err)
	return created.ID
}

func ordered(quantity string) order.LineDraft {
	return order.LineDraft{Description: "Widget", Quantity: quantity, Unit: "pz", NetUnitPrice: "2", VatRateID: 1}
}

func orderDraft(lines ...order.LineDraft) order.Draft {
	return order.Draft{CustomerID: 1, Date: today, Lines: lines}
}

func place(t *testing.T, db *sqlx.DB, lines ...order.LineDraft) order.Order {
	t.Helper()
	created, err := order.NewService(db).Create(t.Context(), orderDraft(lines...), 0)
	require.NoError(t, err)
	return created
}

func reread(t *testing.T, db *sqlx.DB, id int64) order.Order {
	t.Helper()
	found, err := order.NewService(db).Get(t.Context(), id)
	require.NoError(t, err)
	return found
}

func free(quantity string) invoice.LineDraft {
	return invoice.LineDraft{Draft: documentline.Draft{
		Description: "Widget", Quantity: quantity, Unit: "pz", NetUnitPrice: "2", VatRateID: 1,
	}}
}

func linked(line order.OrderLine, quantity string) invoice.LineDraft {
	made := free(quantity)
	made.OrderLineID, made.ProductID = &line.ID, line.ProductID
	return made
}

func keeping(id int64, line invoice.LineDraft) invoice.LineDraft {
	line.ID = &id
	return line
}

func draft(lines ...invoice.LineDraft) invoice.Draft {
	return invoice.Draft{
		Kind: invoice.KindInvoice, CustomerID: 1, Date: today, DueDate: new(dueDay), Lines: lines,
	}
}

func from(source order.Order, lines ...invoice.LineDraft) invoice.Draft {
	made := draft(lines...)
	made.OrderID, made.CustomerID = &source.ID, source.CustomerID
	return made
}

func create(t *testing.T, service *invoice.Service, made invoice.Draft) invoice.Invoice {
	t.Helper()
	created, err := service.Create(t.Context(), made, 0)
	require.NoError(t, err)
	return created
}

func closeOrder(t *testing.T, db *sqlx.DB, id int64) {
	t.Helper()
	_, err := order.NewService(db).Close(t.Context(), id)
	require.NoError(t, err)
}

func archiveAll(t *testing.T, db *sqlx.DB, productID int64) {
	t.Helper()
	_, err := customers(db).Archive(t.Context(), 1)
	require.NoError(t, err)
	_, err = product.NewService(db).Archive(t.Context(), productID)
	require.NoError(t, err)
	_, err = vatrate.NewService(db).Archive(t.Context(), 1)
	require.NoError(t, err)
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

func TestCreate(t *testing.T) {
	db := testdb.New(t)

	t.Run("ten pieces as four and then six", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("10"))

		first := create(t, service, from(source, linked(source.Lines[0], "4")))
		partly := reread(t, db, source.ID)
		create(t, service, from(source, linked(source.Lines[0], "6")))
		complete := reread(t, db, source.ID)

		assert.Equal(t, order.StatusPartlyInvoiced, partly.Status)
		assert.Equal(t, "4", partly.Lines[0].InvoicedQuantity.String())
		assert.Equal(t, "6", partly.Lines[0].RemainingQuantity.String())
		assert.Equal(t, order.StatusInvoiced, complete.Status)
		assert.Equal(t, "0", complete.Lines[0].RemainingQuantity.String())
		assert.Equal(t, invoice.StatusDraft, first.Status)
		assert.Equal(t, &source.ID, first.OrderID)
		assert.Equal(t, &source.Number, first.OrderNumber)
		assert.Equal(t, &source.Year, first.OrderYear)
		assert.Equal(t, &source.Lines[0].ID, first.Lines[0].OrderLineID)
	})

	t.Run("without an order, identical to the calculation", func(t *testing.T) {
		service := reset(t, db)
		widget := addProduct(t, db)
		first := free("3")
		first.ProductID = &widget
		made := draft(first, free("1.5"))
		made.Notes, made.DueDate = "  thanks  ", new(today)

		created := create(t, service, made)
		calculated, err := pricing.NewService(vatrate.NewService(db)).Calculate(t.Context(), []pricing.LineDraft{
			{Quantity: "3", NetUnitPrice: "2", VatRateID: 1},
			{Quantity: "1.5", NetUnitPrice: "2", VatRateID: 1},
		})

		require.NoError(t, err)
		assert.Equal(t, &calculated.Totals, created.Totals)
		assert.Equal(t, calculated.Totals.GrossCents, created.GrossCents)
		assert.Nil(t, created.OrderID)
		assert.Nil(t, created.OrderNumber)
		assert.Equal(t, "Acme Example", created.CustomerName)
		assert.Equal(t, "thanks", created.Notes)
		assert.Equal(t, new(today), created.DueDate)
		assert.Equal(t, productCode, created.Lines[0].ProductCode)
		assert.Nil(t, created.Lines[0].OrderLineID)
		assert.Equal(t, int64(1), created.Version)
	})

	t.Run("other values than the order and a free line", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("2"))
		changed := linked(source.Lines[0], "2")
		changed.Description, changed.Unit, changed.NetUnitPrice, changed.VatRateID = "Other", "kg", "9", 2

		created := create(t, service, from(source, changed, free("100")))

		assert.Equal(t, "Other", created.Lines[0].Description)
		assert.Equal(t, int64(2), created.Lines[0].VatRate.ID)
		assert.Equal(t, order.StatusInvoiced, reread(t, db, source.ID).Status)
	})

	t.Run("only free lines leave the order open", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("2"))

		create(t, service, from(source, free("1")))

		assert.Equal(t, order.StatusOpen, reread(t, db, source.ID).Status)
	})

	t.Run("a saved line keeps its link to the order", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		made := create(t, service, from(source, linked(source.Lines[0], "6")))
		unlinked := linked(source.Lines[0], "6")
		unlinked.ID, unlinked.OrderLineID = &made.Lines[0].ID, nil

		_, err := service.Update(t.Context(), made.ID, from(source, unlinked), 1)

		assertFields(t, err, field("body.lines[0].order_line_id", apperr.FieldInvalid))
	})

	t.Run("only a free line when nothing is left", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		made := create(t, service, from(source, linked(source.Lines[0], "10")))

		_, err := service.Create(t.Context(), from(source, free("1")), 0)
		assertFields(t, err, field("body.lines", apperr.FieldMoreThanRemaining))

		require.NoError(t, service.Delete(t.Context(), made.ID))
		create(t, service, from(source, free("1")))
	})

	t.Run("more than remaining over two drafts", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		create(t, service, from(source, linked(source.Lines[0], "4")))

		_, err := service.Create(t.Context(), from(source, linked(source.Lines[0], "6.001")), 0)

		assertFields(t, err, field("body.lines[0].quantity", apperr.FieldMoreThanRemaining))
	})

	t.Run("reports every field problem together", func(t *testing.T) {
		service := reset(t, db)
		broken := free("0")
		broken.Description, broken.NetUnitPrice, broken.VatRateID = "  ", "-1", unknownID
		missing := unknownID
		broken.ProductID, broken.OrderLineID = &missing, &missing
		made := draft(broken, keeping(unknownID, free("1")))
		made.CustomerID, made.DueDate = unknownID, new("2026-03-09")

		_, err := service.Create(t.Context(), made, 1)

		assertFields(t, err,
			field("body.version", apperr.FieldInvalid),
			field("body.customer_id", apperr.FieldInvalid),
			field("body.due_date", apperr.FieldInvalid),
			field("body.lines[0].description", apperr.FieldRequired),
			field("body.lines[0].quantity", apperr.FieldOutOfRange),
			field("body.lines[0].net_unit_price", apperr.FieldInvalid),
			field("body.lines[0].product_id", apperr.FieldInvalid),
			field("body.lines[0].vat_rate_id", apperr.FieldInvalid),
			field("body.lines[0].order_line_id", apperr.FieldInvalid),
			field("body.lines[1].id", apperr.FieldInvalid),
		)
	})

	t.Run("an unknown order", func(t *testing.T) {
		made := draft(free("1"))
		missing := unknownID
		made.OrderID = &missing

		_, err := reset(t, db).Create(t.Context(), made, 0)

		assertFields(t, err, field("body.order_id", apperr.FieldInvalid))
	})

	t.Run("another customer than the order's", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("1"))
		made := from(source, linked(source.Lines[0], "1"))
		made.CustomerID = addCustomer(t, db, "Zeta Example")

		_, err := service.Create(t.Context(), made, 0)

		assertFields(t, err, field("body.customer_id", apperr.FieldInvalid))
	})

	t.Run("an order line of another order, twice, with another product", func(t *testing.T) {
		service := reset(t, db)
		source, other := place(t, db, ordered("5"), ordered("5")), place(t, db, ordered("5"))
		widget := addProduct(t, db)
		changed := linked(source.Lines[1], "1")
		changed.ProductID = &widget

		_, err := service.Create(t.Context(), from(source,
			linked(source.Lines[0], "1"), linked(source.Lines[0], "1"), linked(other.Lines[0], "1"), changed), 0)

		assertFields(t, err,
			field("body.lines[1].order_line_id", apperr.FieldInvalid),
			field("body.lines[2].order_line_id", apperr.FieldInvalid),
			field("body.lines[3].product_id", apperr.FieldInvalid),
		)
	})

	t.Run("a cancelled order", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("5"))
		_, err := order.NewService(db).Cancel(t.Context(), source.ID)
		require.NoError(t, err)

		_, err = service.Create(t.Context(), from(source, free("1")), 0)

		require.ErrorIs(t, err, apperr.ErrOrderNotOpen)
	})

	t.Run("a closed order", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("5"))
		create(t, service, from(source, linked(source.Lines[0], "1")))
		closeOrder(t, db, source.ID)

		_, err := service.Create(t.Context(), from(source, free("1")), 0)

		require.ErrorIs(t, err, apperr.ErrOrderNotOpen)
	})

	t.Run("what the order has may be archived", func(t *testing.T) {
		service := reset(t, db)
		widget := addProduct(t, db)
		line := ordered("5")
		line.ProductID = &widget
		source := place(t, db, line)
		archiveAll(t, db, widget)

		created := create(t, service, from(source, linked(source.Lines[0], "1")))

		assert.Equal(t, &widget, created.Lines[0].ProductID)
	})

	t.Run("a free line takes nothing archived from the order", func(t *testing.T) {
		service := reset(t, db)
		widget := addProduct(t, db)
		line := ordered("5")
		line.ProductID = &widget
		source := place(t, db, line)
		archiveAll(t, db, widget)
		made := free("1")
		made.ProductID = &widget

		_, err := service.Create(t.Context(), from(source, made), 0)

		assertFields(t, err,
			field("body.lines[0].product_id", apperr.FieldInvalid),
			field("body.lines[0].vat_rate_id", apperr.FieldInvalid),
		)
	})

	t.Run("archived customer without an order", func(t *testing.T) {
		service := reset(t, db)
		_, err := customers(db).Archive(t.Context(), 1)
		require.NoError(t, err)

		_, err = service.Create(t.Context(), draft(free("1")), 0)

		assertFields(t, err, field("body.customer_id", apperr.FieldInvalid))
	})

	t.Run("dates that are none", func(t *testing.T) {
		made := draft(free("1"))
		made.Date, made.DueDate = "today", new("later")

		_, err := reset(t, db).Create(t.Context(), made, 0)

		assertFields(t, err,
			field("body.date", apperr.FieldInvalid), field("body.due_date", apperr.FieldInvalid))
	})

	t.Run("dates beyond the limits", func(t *testing.T) {
		made := draft(free("1"))
		made.Date, made.DueDate = "1999-12-31", new("2101-01-01")

		_, err := reset(t, db).Create(t.Context(), made, 0)

		assertFields(t, err,
			field("body.date", apperr.FieldOutOfRange), field("body.due_date", apperr.FieldOutOfRange))
	})

	t.Run("simultaneous creates never exceed the ordered quantity", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		made := from(source, linked(source.Lines[0], "6"))
		failures := make([]error, 2)
		var group sync.WaitGroup
		for index := range failures {
			group.Go(func() {
				_, failures[index] = service.Create(t.Context(), made, 0)
			})
		}
		group.Wait()

		if failures[0] == nil {
			failures[0], failures[1] = failures[1], failures[0]
		}
		require.NoError(t, failures[1])
		assertFields(t, failures[0], field("body.lines[0].quantity", apperr.FieldMoreThanRemaining))
		assert.Equal(t, "6", reread(t, db, source.ID).Lines[0].InvoicedQuantity.String())
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).Create(t.Context(), draft(), 0)

		require.Error(t, err)
	})
}

func TestUpdate(t *testing.T) {
	db := testdb.New(t)

	t.Run("keeps, adds, moves and removes lines", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(free("1"), free("2")))

		saved, err := service.Update(t.Context(), created.ID,
			draft(free("5"), keeping(created.Lines[0].ID, free("3"))), 1)

		require.NoError(t, err)
		require.Len(t, saved.Lines, 2)
		assert.Equal(t, created.Lines[0].ID, saved.Lines[1].ID)
		assert.Equal(t, "3", saved.Lines[1].Quantity.String())
		assert.Equal(t, amount.Money(1600), saved.Totals.NetCents)
		assert.Equal(t, int64(2), saved.Version)
	})

	t.Run("two lines exchange their order lines", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("5"), ordered("5"))
		created := create(t, service, from(source, linked(source.Lines[0], "1"), linked(source.Lines[1], "2")))

		saved, err := service.Update(t.Context(), created.ID, from(source,
			keeping(created.Lines[0].ID, linked(source.Lines[1], "1")),
			keeping(created.Lines[1].ID, linked(source.Lines[0], "2"))), 1)

		require.NoError(t, err)
		assert.Equal(t, &source.Lines[1].ID, saved.Lines[0].OrderLineID)
		assert.Equal(t, &source.Lines[0].ID, saved.Lines[1].OrderLineID)
	})

	t.Run("its own quantity counts as remaining", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		created := create(t, service, from(source, linked(source.Lines[0], "4")))
		create(t, service, from(source, linked(source.Lines[0], "3")))

		_, err := service.Update(t.Context(), created.ID, from(source, linked(source.Lines[0], "7")), 1)
		require.NoError(t, err)
		_, err = service.Update(t.Context(), created.ID, from(source, linked(source.Lines[0], "7.001")), 2)

		assertFields(t, err, field("body.lines[0].quantity", apperr.FieldMoreThanRemaining))
	})

	t.Run("a closed order lets quantities only shrink", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("10"), ordered("10"))
		created := create(t, service, from(source, linked(source.Lines[0], "4")))
		closeOrder(t, db, source.ID)

		_, grown := service.Update(t.Context(), created.ID, from(source, linked(source.Lines[0], "5")), 1)
		_, added := service.Update(t.Context(), created.ID,
			from(source, linked(source.Lines[0], "4"), linked(source.Lines[1], "1")), 1)
		lowered, err := service.Update(t.Context(), created.ID,
			from(source, linked(source.Lines[0], "2"), free("50")), 1)
		require.NoError(t, err)
		removed, err := service.Update(t.Context(), created.ID, from(source, free("1")), lowered.Version)

		require.NoError(t, err)
		require.ErrorIs(t, grown, apperr.ErrOrderNotOpen)
		require.ErrorIs(t, added, apperr.ErrOrderNotOpen)
		assert.Nil(t, removed.Lines[0].OrderLineID)
	})

	t.Run("keeps what became archived", func(t *testing.T) {
		service := reset(t, db)
		widget := addProduct(t, db)
		made := free("1")
		made.ProductID = &widget
		created := create(t, service, draft(made))
		archiveAll(t, db, widget)

		_, err := service.Update(t.Context(), created.ID, draft(keeping(created.Lines[0].ID, made)), 1)

		require.NoError(t, err)
	})

	t.Run("another order", func(t *testing.T) {
		service := reset(t, db)
		source, other := place(t, db, ordered("5")), place(t, db, ordered("5"))
		created := create(t, service, from(source, free("1")))

		_, err := service.Update(t.Context(), created.ID, from(other, free("1")), 1)

		assertFields(t, err, field("body.order_id", apperr.FieldInvalid))
	})

	t.Run("the order left out", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("5"))
		created := create(t, service, from(source, free("1")))

		_, err := service.Update(t.Context(), created.ID, draft(free("1")), 1)

		assertFields(t, err, field("body.order_id", apperr.FieldInvalid))
	})

	t.Run("a link without an order", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("5"))
		created := create(t, service, draft(free("1")))

		_, err := service.Update(t.Context(), created.ID, draft(linked(source.Lines[0], "1")), 1)

		assertFields(t, err, field("body.lines[0].order_line_id", apperr.FieldInvalid))
	})

	t.Run("an outdated version", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(free("1")))

		_, err := service.Update(t.Context(), created.ID, draft(free("1")), 2)

		require.ErrorIs(t, err, apperr.ErrOutdated)
	})

	t.Run("an unknown invoice", func(t *testing.T) {
		_, err := reset(t, db).Update(t.Context(), unknownID, draft(free("1")), 1)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).Update(t.Context(), 1, draft(), 1)

		require.Error(t, err)
	})
}

func TestDelete(t *testing.T) {
	db := testdb.New(t)

	t.Run("makes the quantities available again", func(t *testing.T) {
		service := reset(t, db)
		source := place(t, db, ordered("10"))
		created := create(t, service, from(source, linked(source.Lines[0], "10")))

		require.NoError(t, service.Delete(t.Context(), created.ID))

		_, err := service.Get(t.Context(), created.ID)
		require.ErrorIs(t, err, apperr.ErrNotFound)
		assert.Equal(t, order.StatusOpen, reread(t, db, source.ID).Status)
		create(t, service, from(source, linked(source.Lines[0], "10")))
	})

	t.Run("without an order", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(free("1")))

		require.NoError(t, service.Delete(t.Context(), created.ID))
	})

	t.Run("an unknown invoice", func(t *testing.T) {
		require.ErrorIs(t, reset(t, db).Delete(t.Context(), unknownID), apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		require.Error(t, newService(closed).Delete(t.Context(), 1))
	})
}

func TestGet(t *testing.T) {
	db := testdb.New(t)

	t.Run("an unknown invoice", func(t *testing.T) {
		_, err := reset(t, db).Get(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("stored amounts beyond the limit", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, draft(free("1")))
		execute(t, db, "UPDATE invoice_lines SET quantity = 9000000000000000000, net_unit_price = 99999999999")

		_, err := service.Get(t.Context(), created.ID)

		require.ErrorIs(t, err, apperr.ErrInternal)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).Get(t.Context(), 1)

		require.Error(t, err)
	})
}
