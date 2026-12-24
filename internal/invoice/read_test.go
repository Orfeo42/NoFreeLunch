package invoice_test

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const pageSize = 20

func filter() invoice.Filter {
	return invoice.Filter{
		Status: invoice.StatusAll, Sort: invoice.SortDate, Direction: httpapi.Descending,
		Paging: httpapi.Paging{Page: 1, PageSize: pageSize}, PaymentStatus: invoice.PaymentStatusAll,
	}
}

func seed(t *testing.T, db *sqlx.DB) *invoice.Service {
	t.Helper()
	service := reset(t, db)
	other := addCustomer(t, db, "Zeta Example")
	source := place(t, db, ordered("10"))

	first := from(source, free("15"))
	first.Date, first.DueDate, first.Notes = "2026-02-01", new("2026-05-01"), "urgent delivery"
	second := draft(free("5"))
	second.CustomerID, second.Date, second.DueDate = other, "2026-03-01", new("2026-03-02")
	third := draft(free("10"))
	third.Date, third.DueDate = "2025-05-01", new("2025-06-01")
	for _, made := range []invoice.Draft{first, second, third} {
		create(t, service, made)
	}
	return service
}

func seedNumbered(t *testing.T, db *sqlx.DB) *invoice.Service {
	t.Helper()
	service := ready(t, db)
	for range 4 {
		create(t, service, draft(free("1")))
	}
	execute(t, db, "UPDATE invoices SET invoice_date = DATE '2025-03-10' WHERE id = 3")
	issue(t, service, 1, 12)
	issue(t, service, 2, 3)
	issue(t, service, 3, 90)
	cancel(t, service, 2)
	return service
}

func assertListed(t *testing.T, service *invoice.Service, asked invoice.Filter, total int64, ids ...int64) {
	t.Helper()
	page, err := service.List(t.Context(), asked)
	require.NoError(t, err)
	listed := make([]int64, 0, len(page.Items))
	for _, item := range page.Items {
		listed = append(listed, item.ID)
	}
	assert.Equal(t, total, page.Total)
	assert.Equal(t, append([]int64{}, ids...), listed)
}

func TestList(t *testing.T) {
	db := testdb.New(t)
	service := seed(t, db)

	t.Run("newest date first", func(t *testing.T) {
		assertListed(t, service, filter(), 3, 2, 1, 3)
	})

	t.Run("by date ascending", func(t *testing.T) {
		asked := filter()
		asked.Direction = httpapi.Ascending

		assertListed(t, service, asked, 3, 3, 1, 2)
	})

	t.Run("by due date", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortDueDate, httpapi.Ascending

		assertListed(t, service, asked, 3, 3, 2, 1)
	})

	t.Run("by due date descending", func(t *testing.T) {
		asked := filter()
		asked.Sort = invoice.SortDueDate

		assertListed(t, service, asked, 3, 1, 2, 3)
	})

	t.Run("by customer", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortCustomer, httpapi.Ascending

		assertListed(t, service, asked, 3, 1, 3, 2)
	})

	t.Run("by customer descending", func(t *testing.T) {
		asked := filter()
		asked.Sort = invoice.SortCustomer

		assertListed(t, service, asked, 3, 2, 3, 1)
	})

	t.Run("by gross", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortGross, httpapi.Ascending

		assertListed(t, service, asked, 3, 2, 3, 1)
	})

	t.Run("by gross descending", func(t *testing.T) {
		asked := filter()
		asked.Sort = invoice.SortGross

		assertListed(t, service, asked, 3, 1, 3, 2)
	})

	t.Run("order number with year", func(t *testing.T) {
		asked := filter()
		asked.Search = "1/2026"

		assertListed(t, service, asked, 1, 1)
	})

	t.Run("customer name and notes", func(t *testing.T) {
		asked := filter()
		asked.Search = "acme URGENT"

		assertListed(t, service, asked, 1, 1)
	})

	t.Run("one customer", func(t *testing.T) {
		asked := filter()
		asked.CustomerID = 2

		assertListed(t, service, asked, 1, 2)
	})

	t.Run("one order", func(t *testing.T) {
		asked := filter()
		asked.OrderID = 1

		assertListed(t, service, asked, 1, 1)
	})

	t.Run("drafts", func(t *testing.T) {
		asked := filter()
		asked.Status = invoice.StatusDraft

		assertListed(t, service, asked, 3, 2, 1, 3)
	})

	t.Run("from and to are inclusive", func(t *testing.T) {
		asked := filter()
		asked.From, asked.To = "2026-02-01", "2026-03-01"

		assertListed(t, service, asked, 2, 2, 1)
	})

	t.Run("dates the database has no name for", func(t *testing.T) {
		asked := filter()
		asked.From, asked.To = "0000-01-01", "0000-01-01"

		assertListed(t, service, asked, 0)
	})

	t.Run("second page", func(t *testing.T) {
		asked := filter()
		asked.Paging = httpapi.Paging{Page: 2, PageSize: 2}

		assertListed(t, service, asked, 3, 3)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).List(t.Context(), filter())

		require.Error(t, err)
	})
}

func TestListTieBreak(t *testing.T) {
	db := testdb.New(t)
	service := reset(t, db)
	for range 3 {
		create(t, service, draft(free("1")))
	}

	t.Run("same date by date ascending", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortDate, httpapi.Ascending

		assertListed(t, service, asked, 3, 1, 2, 3)
	})

	t.Run("same date by date descending", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortDate, httpapi.Descending

		assertListed(t, service, asked, 3, 3, 2, 1)
	})

	t.Run("same date by due date ascending", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortDueDate, httpapi.Ascending

		assertListed(t, service, asked, 3, 1, 2, 3)
	})

	t.Run("same date by due date descending", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortDueDate, httpapi.Descending

		assertListed(t, service, asked, 3, 3, 2, 1)
	})

	t.Run("same date by customer ascending", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortCustomer, httpapi.Ascending

		assertListed(t, service, asked, 3, 1, 2, 3)
	})

	t.Run("same date by customer descending", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortCustomer, httpapi.Descending

		assertListed(t, service, asked, 3, 3, 2, 1)
	})

	t.Run("same date by gross ascending", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortGross, httpapi.Ascending

		assertListed(t, service, asked, 3, 1, 2, 3)
	})

	t.Run("same date by gross descending", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortGross, httpapi.Descending

		assertListed(t, service, asked, 3, 3, 2, 1)
	})
}

func TestListIssued(t *testing.T) {
	db := testdb.New(t)

	t.Run("by number with drafts last", func(t *testing.T) {
		numbered := seedNumbered(t, db)
		asked := filter()
		asked.Sort, asked.Direction = invoice.SortNumber, httpapi.Ascending

		assertListed(t, numbered, asked, 4, 3, 2, 1, 4)
	})

	t.Run("by number descending with drafts last", func(t *testing.T) {
		numbered := seedNumbered(t, db)
		asked := filter()
		asked.Sort = invoice.SortNumber

		assertListed(t, numbered, asked, 4, 1, 2, 3, 4)
	})

	t.Run("by status", func(t *testing.T) {
		numbered := seedNumbered(t, db)
		asked := filter()
		asked.Status = invoice.StatusIssued
		assertListed(t, numbered, asked, 2, 1, 3)
		asked.Status = invoice.StatusCancelled
		assertListed(t, numbered, asked, 1, 2)
		asked.Status = invoice.StatusDraft
		assertListed(t, numbered, asked, 1, 4)
	})

	t.Run("invoice number with year", func(t *testing.T) {
		numbered := seedNumbered(t, db)
		asked := filter()
		asked.Search = "12/2026"

		assertListed(t, numbered, asked, 1, 1)
	})
}
