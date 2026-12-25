package cashreceipt_test

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/cashreceipt"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/paymentterm"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	today     = "2026-03-10"
	yesterday = "2026-03-09"
	tomorrow  = "2026-03-11"
	gross     = amount.Money(999)
	rateID    = int64(1)
	unknownID = int64(999)

	restoreRates = "UPDATE vat_rates SET archived_at = NULL, is_default = false, percentage = 2200, description = 'Aliquota ordinaria' " +
		"WHERE id = 1"
	issuedInvoice = `
		INSERT INTO customers (kind, name) VALUES ('business', 'Acme Example');
		INSERT INTO products (code, name, net_unit_price, vat_rate_id, kind, track_stock)
			VALUES ('W-1', 'Widget', 100, 1, 'goods', true);
		INSERT INTO stock_movements (product_id, kind, movement_date, quantity)
			VALUES (1, 'load', DATE '2026-03-10', 5000);
		INSERT INTO invoices (customer_id, invoice_date, due_date, gross_cents,
				number, year, issued_at, document)
			VALUES (1, DATE '2026-03-10', DATE '2026-03-10', 122, 1, 2026, now(), '{}');`
	holdCancel = "UPDATE cash_receipts SET cancelled_at = now(), cancel_reason = 'held'"
	stockRows  = `SELECT concat_ws(' ', product_id, kind, quantity) FROM stock_movements ORDER BY id`
)

func execute(t *testing.T, db *sqlx.DB, statement string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), statement)
	require.NoError(t, err)
}

func clock() time.Time {
	return time.Date(2026, time.March, 10, 12, 0, 0, 0, time.UTC)
}

func stocks(db *sqlx.DB) *stock.Service {
	return stock.NewService(db, settings.NewService(db), clock)
}

func reset(t *testing.T, db *sqlx.DB) *cashreceipt.Service {
	t.Helper()
	execute(t, db, "TRUNCATE cash_receipts RESTART IDENTITY")
	execute(t, db, restoreRates)
	return cashreceipt.NewService(db, stocks(db))
}

func taking() cashreceipt.Draft {
	return cashreceipt.Draft{Date: today, GrossCents: gross, Method: invoice.MethodCash}
}

func taxed() cashreceipt.Draft {
	draft := taking()
	id := rateID
	draft.VatRateID = &id
	return draft
}

func dated(date string, cents amount.Money, note string) cashreceipt.Draft {
	draft := taking()
	draft.Date, draft.GrossCents, draft.Note = date, cents, note
	return draft
}

func record(t *testing.T, service *cashreceipt.Service, draft cashreceipt.Draft) cashreceipt.CashReceipt {
	t.Helper()
	recorded, err := service.Record(t.Context(), draft)
	require.NoError(t, err)
	return recorded
}

func everything() cashreceipt.Filter {
	return cashreceipt.Filter{
		Status:    cashreceipt.StatusAll,
		Sort:      cashreceipt.SortDate,
		Direction: httpapi.Descending,
		Paging:    httpapi.Paging{Page: 1, PageSize: 20},
	}
}

func list(t *testing.T, service *cashreceipt.Service, filter cashreceipt.Filter) cashreceipt.Page {
	t.Helper()
	page, err := service.List(t.Context(), filter)
	require.NoError(t, err)
	return page
}

func ids(page cashreceipt.Page) []int64 {
	found := make([]int64, 0, len(page.Items))
	for _, item := range page.Items {
		found = append(found, item.ID)
	}
	return found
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

func assertSplit(t *testing.T, found cashreceipt.CashReceipt, net, vat amount.Money) {
	t.Helper()
	require.NotNil(t, found.NetCents)
	require.NotNil(t, found.VATCents)
	require.NotNil(t, found.VatRate)
	assert.Equal(t, net, *found.NetCents)
	assert.Equal(t, vat, *found.VATCents)
}

func TestRecord(t *testing.T) {
	db := testdb.New(t)

	t.Run("without a rate", func(t *testing.T) {
		service := reset(t, db)
		draft := taking()
		draft.Note = "  counter sales  "

		found := record(t, service, draft)

		assert.Equal(t, today, found.Date)
		assert.Equal(t, gross, found.GrossCents)
		assert.Nil(t, found.NetCents)
		assert.Nil(t, found.VATCents)
		assert.Nil(t, found.VatRate)
		assert.Equal(t, invoice.MethodCash, found.Method)
		assert.Equal(t, "counter sales", found.Note)
		assert.Equal(t, time.UTC, found.RecordedAt.Location())
		assert.Nil(t, found.CancelledAt)
		assert.Empty(t, found.CancelReason)
	})

	t.Run("paid by bank receipt", func(t *testing.T) {
		draft := taking()
		draft.Method = invoice.MethodBankReceipt

		assert.Equal(t, invoice.MethodBankReceipt, record(t, reset(t, db), draft).Method)
	})

	t.Run("with a rate takes the vat out of the gross amount", func(t *testing.T) {
		found := record(t, reset(t, db), taxed())

		assertSplit(t, found, 819, 180)
		assert.Equal(t, rateID, found.VatRate.ID)
		assert.Equal(t, amount.Percentage(2200), found.VatRate.Percentage)
		assert.Equal(t, "Aliquota ordinaria", found.VatRate.Description)
		assert.False(t, found.VatRate.Archived)
	})

	t.Run("a rate changed and archived afterwards changes no amount", func(t *testing.T) {
		service := reset(t, db)
		record(t, service, taxed())
		execute(t, db, "UPDATE vat_rates SET percentage = 1000, description = 'Renamed', archived_at = now() "+
			"WHERE id = 1")

		found := list(t, service, everything()).Items[0]

		assertSplit(t, found, 819, 180)
		assert.Equal(t, amount.Percentage(2200), found.VatRate.Percentage)
		assert.Equal(t, "Renamed", found.VatRate.Description)
		assert.True(t, found.VatRate.Archived)
	})

	t.Run("an archived rate", func(t *testing.T) {
		service := reset(t, db)
		execute(t, db, "UPDATE vat_rates SET archived_at = now() WHERE id = 1")

		_, err := service.Record(t.Context(), taxed())

		assertFields(t, err, field("body.vat_rate_id", apperr.FieldInvalid))
		assert.Zero(t, list(t, service, everything()).Total)
	})

	t.Run("an unknown rate", func(t *testing.T) {
		draft := taxed()
		*draft.VatRateID = unknownID

		_, err := reset(t, db).Record(t.Context(), draft)

		assertFields(t, err, field("body.vat_rate_id", apperr.FieldInvalid))
	})

	t.Run("a rate archived at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		holder, err := db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		_, err = holder.ExecContext(t.Context(), "UPDATE vat_rates SET archived_at = now() WHERE id = 1")
		require.NoError(t, err)
		done := make(chan error, 1)
		go func() {
			_, err := service.Record(t.Context(), taxed())
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.vat_rate_id", apperr.FieldInvalid))
	})

	t.Run("the first date", func(t *testing.T) {
		found := record(t, reset(t, db), dated("2000-01-01", gross, ""))

		assert.Equal(t, "2000-01-01", found.Date)
	})

	t.Run("a date after today", func(t *testing.T) {
		_, err := reset(t, db).Record(t.Context(), dated(tomorrow, gross, ""))

		assertFields(t, err, field("body.date", apperr.FieldOutOfRange))
	})

	t.Run("a date before 2000", func(t *testing.T) {
		_, err := reset(t, db).Record(t.Context(), dated("1999-12-31", gross, ""))

		assertFields(t, err, field("body.date", apperr.FieldOutOfRange))
	})

	t.Run("not a date", func(t *testing.T) {
		_, err := reset(t, db).Record(t.Context(), dated("soon", gross, ""))

		assertFields(t, err, field("body.date", apperr.FieldInvalid))
	})

	t.Run("leaves balance, invoice numbering and stock unchanged", func(t *testing.T) {
		service := reset(t, db)
		execute(t, db, issuedInvoice)
		invoices := invoice.NewService(db, customer.NewService(db), paymentterm.NewService(db), stocks(db))
		balance, err := invoices.CustomerBalance(t.Context(), 1)
		require.NoError(t, err)
		next, err := invoices.ListNumberings(t.Context(), httpapi.StatusAll, 2026)
		require.NoError(t, err)
		var movements []string
		require.NoError(t, db.SelectContext(t.Context(), &movements, stockRows))

		record(t, service, taxed())

		balanceAfter, err := invoices.CustomerBalance(t.Context(), 1)
		require.NoError(t, err)
		nextAfter, err := invoices.ListNumberings(t.Context(), httpapi.StatusAll, 2026)
		require.NoError(t, err)
		var movementsAfter []string
		require.NoError(t, db.SelectContext(t.Context(), &movementsAfter, stockRows))
		assert.Equal(t, balance, balanceAfter)
		assert.Equal(t, next, nextAfter)
		assert.Equal(t, movements, movementsAfter)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := cashreceipt.NewService(closed, stocks(closed)).Record(t.Context(), taking())

		require.Error(t, err)
	})
}

func TestCancel(t *testing.T) {
	db := testdb.New(t)

	t.Run("keeps the receipt with its reason", func(t *testing.T) {
		service := reset(t, db)
		made := record(t, service, taxed())

		found, err := service.Cancel(t.Context(), made.ID, "  typed twice  ")

		require.NoError(t, err)
		assert.Equal(t, "typed twice", found.CancelReason)
		require.NotNil(t, found.CancelledAt)
		assert.Equal(t, time.UTC, found.CancelledAt.Location())
		assertSplit(t, found, 819, 180)
		assert.Equal(t, int64(1), list(t, service, everything()).Total)
	})

	t.Run("a blank reason", func(t *testing.T) {
		service := reset(t, db)
		made := record(t, service, taking())

		_, err := service.Cancel(t.Context(), made.ID, "   ")

		assertFields(t, err, field("body.reason", apperr.FieldRequired))
		assert.Nil(t, list(t, service, everything()).Items[0].CancelledAt)
	})

	t.Run("only once", func(t *testing.T) {
		service := reset(t, db)
		made := record(t, service, taking())
		_, err := service.Cancel(t.Context(), made.ID, "first")
		require.NoError(t, err)

		_, err = service.Cancel(t.Context(), made.ID, "second")

		require.ErrorIs(t, err, apperr.ErrReceiptCancelled)
		assert.Equal(t, "first", list(t, service, everything()).Items[0].CancelReason)
	})

	t.Run("waits for another cancel", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		made := record(t, service, taking())
		holder, err := db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		_, err = holder.ExecContext(t.Context(), holdCancel)
		require.NoError(t, err)
		done := make(chan error, 1)
		go func() {
			_, err := service.Cancel(t.Context(), made.ID, "late")
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrReceiptCancelled)
	})

	t.Run("an unknown receipt", func(t *testing.T) {
		_, err := reset(t, db).Cancel(t.Context(), unknownID, "no")

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("the database refuses a change", func(t *testing.T) {
		record(t, reset(t, db), taking())

		_, err := db.ExecContext(t.Context(), "UPDATE cash_receipts SET gross_cents = 1")

		require.ErrorContains(t, err, "cash_receipts can only be cancelled once")
	})

	t.Run("the database refuses a change along with the cancel", func(t *testing.T) {
		record(t, reset(t, db), taking())

		_, err := db.ExecContext(t.Context(), holdCancel+", note = 'changed'")

		require.ErrorContains(t, err, "cash_receipts can only be cancelled once")
	})

	t.Run("the database refuses to take a cancel back", func(t *testing.T) {
		record(t, reset(t, db), taking())
		execute(t, db, holdCancel)

		_, err := db.ExecContext(t.Context(), "UPDATE cash_receipts SET cancelled_at = NULL, cancel_reason = ''")

		require.ErrorContains(t, err, "cash_receipts can only be cancelled once")
	})

	t.Run("the database refuses a delete", func(t *testing.T) {
		record(t, reset(t, db), taking())

		_, err := db.ExecContext(t.Context(), "DELETE FROM cash_receipts")

		require.ErrorContains(t, err, "cash_receipts can only be cancelled once")
	})
}

func TestList(t *testing.T) {
	db := testdb.New(t)
	service := reset(t, db)
	record(t, service, dated(yesterday, 300, "Caffè al banco"))
	record(t, service, dated(today, 100, "market stall"))
	record(t, service, dated(today, 200, "market"))
	record(t, service, dated("2026-01-01", 400, ""))
	_, err := service.Cancel(t.Context(), 4, "wrong day")
	require.NoError(t, err)

	t.Run("newest date then newest id with the sum of what is not cancelled", func(t *testing.T) {
		page := list(t, service, everything())

		assert.Equal(t, []int64{3, 2, 1, 4}, ids(page))
		assert.Equal(t, int64(4), page.Total)
		assert.Equal(t, amount.Money(600), page.GrossCents)
	})

	t.Run("oldest first", func(t *testing.T) {
		filter := everything()
		filter.Direction = httpapi.Ascending

		assert.Equal(t, []int64{4, 1, 2, 3}, ids(list(t, service, filter)))
	})

	t.Run("by gross ascending", func(t *testing.T) {
		filter := everything()
		filter.Sort, filter.Direction = cashreceipt.SortGross, httpapi.Ascending

		assert.Equal(t, []int64{2, 3, 1, 4}, ids(list(t, service, filter)))
	})

	t.Run("by gross descending", func(t *testing.T) {
		filter := everything()
		filter.Sort = cashreceipt.SortGross

		assert.Equal(t, []int64{4, 1, 3, 2}, ids(list(t, service, filter)))
	})

	t.Run("the sum covers every page", func(t *testing.T) {
		filter := everything()
		filter.Paging = httpapi.Paging{Page: 2, PageSize: 1}

		page := list(t, service, filter)

		assert.Equal(t, []int64{2}, ids(page))
		assert.Equal(t, int64(4), page.Total)
		assert.Equal(t, amount.Money(600), page.GrossCents)
	})

	t.Run("active only", func(t *testing.T) {
		filter := everything()
		filter.Status = cashreceipt.StatusActive

		page := list(t, service, filter)

		assert.Equal(t, []int64{3, 2, 1}, ids(page))
		assert.Equal(t, amount.Money(600), page.GrossCents)
	})

	t.Run("cancelled only sums to nothing", func(t *testing.T) {
		filter := everything()
		filter.Status = cashreceipt.StatusCancelled

		page := list(t, service, filter)

		assert.Equal(t, []int64{4}, ids(page))
		assert.Equal(t, int64(1), page.Total)
		assert.Zero(t, page.GrossCents)
	})

	t.Run("every word of the note without case or accents", func(t *testing.T) {
		filter := everything()
		filter.Search = "BANCO caffe"

		page := list(t, service, filter)

		assert.Equal(t, []int64{1}, ids(page))
		assert.Equal(t, amount.Money(300), page.GrossCents)
	})

	t.Run("a date range including its ends", func(t *testing.T) {
		filter := everything()
		filter.From, filter.To = yesterday, yesterday

		page := list(t, service, filter)

		assert.Equal(t, []int64{1}, ids(page))
		assert.Equal(t, amount.Money(300), page.GrossCents)
	})

	t.Run("a range before every receipt", func(t *testing.T) {
		filter := everything()
		filter.From, filter.To = "0000-01-01", "0000-01-02"

		page := list(t, service, filter)

		assert.Empty(t, page.Items)
		assert.NotNil(t, page.Items)
		assert.Zero(t, page.Total)
		assert.Zero(t, page.GrossCents)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := cashreceipt.NewService(closed, stocks(closed)).List(t.Context(), everything())

		require.Error(t, err)
	})
}

func TestMonthlyTotals(t *testing.T) {
	db := testdb.New(t)

	t.Run("sums by month what is not cancelled within the range", func(t *testing.T) {
		service := reset(t, db)
		record(t, service, dated(yesterday, 300, ""))
		record(t, service, dated(today, 100, ""))
		record(t, service, dated("2026-01-31", 400, ""))
		record(t, service, dated("2025-12-31", 500, ""))
		record(t, service, dated(today, 200, ""))
		_, err := service.Cancel(t.Context(), 5, "wrong day")
		require.NoError(t, err)

		found, err := service.MonthlyTotals(t.Context(), "2026-01-01", "2026-12-31")

		require.NoError(t, err)
		assert.Equal(t, []cashreceipt.MonthlyTotal{
			{FirstDay: "2026-01-01", GrossCents: 400}, {FirstDay: "2026-03-01", GrossCents: 400},
		}, found)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := cashreceipt.NewService(closed, stocks(closed)).MonthlyTotals(t.Context(), today, today)

		require.Error(t, err)
	})
}

func TestHasActive(t *testing.T) {
	db := testdb.New(t)

	t.Run("only a receipt that is not cancelled counts", func(t *testing.T) {
		service := reset(t, db)
		none, err := service.HasActive(t.Context())
		require.NoError(t, err)
		record(t, service, taking())
		one, err := service.HasActive(t.Context())
		require.NoError(t, err)
		_, err = service.Cancel(t.Context(), 1, "wrong day")
		require.NoError(t, err)

		cancelled, err := service.HasActive(t.Context())

		require.NoError(t, err)
		assert.False(t, none)
		assert.True(t, one)
		assert.False(t, cancelled)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := cashreceipt.NewService(closed, stocks(closed)).HasActive(t.Context())

		require.Error(t, err)
	})
}
