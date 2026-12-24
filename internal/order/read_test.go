package order_test

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const pageSize = 20

func filter() order.Filter {
	return order.Filter{
		Status: order.StatusAll, Sort: order.SortDate, Direction: httpapi.Descending,
		Paging: httpapi.Paging{Page: 1, PageSize: pageSize},
	}
}

func seed(t *testing.T, db *sqlx.DB) *order.Service {
	t.Helper()
	service := reset(t, db)
	other := addCustomer(t, db, "Zeta Example")
	first := draft(line("1", "30", 1))
	first.Date, first.Notes = "2026-02-01", "urgent delivery"
	second := draft(line("1", "10", 1))
	second.CustomerID, second.Date = other, "2026-03-01"
	third := draft(line("1", "20", 1))
	third.Date = "2025-05-01"
	for _, made := range []order.Draft{first, second, third} {
		create(t, service, made)
	}
	_, err := service.Cancel(t.Context(), 3)
	require.NoError(t, err)
	return service
}

func assertListed(t *testing.T, service *order.Service, asked order.Filter, total int64, ids ...int64) {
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

	t.Run("by number, year first", func(t *testing.T) {
		asked := filter()
		asked.Sort = order.SortNumber

		assertListed(t, service, asked, 3, 2, 1, 3)
	})

	t.Run("by number ascending", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = order.SortNumber, httpapi.Ascending

		assertListed(t, service, asked, 3, 3, 1, 2)
	})

	t.Run("by customer", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = order.SortCustomer, httpapi.Ascending

		assertListed(t, service, asked, 3, 1, 3, 2)
	})

	t.Run("by customer descending", func(t *testing.T) {
		asked := filter()
		asked.Sort = order.SortCustomer

		assertListed(t, service, asked, 3, 2, 3, 1)
	})

	t.Run("by gross", func(t *testing.T) {
		asked := filter()
		asked.Sort, asked.Direction = order.SortGross, httpapi.Ascending

		assertListed(t, service, asked, 3, 2, 3, 1)
	})

	t.Run("by gross descending", func(t *testing.T) {
		asked := filter()
		asked.Sort = order.SortGross

		assertListed(t, service, asked, 3, 1, 3, 2)
	})

	t.Run("number with year", func(t *testing.T) {
		asked := filter()
		asked.Search = "2/2026"

		assertListed(t, service, asked, 1, 2)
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

	t.Run("a customer id beyond 32 bits", func(t *testing.T) {
		asked := filter()
		asked.CustomerID = 1 << 40

		assertListed(t, service, asked, 0)
	})

	t.Run("open", func(t *testing.T) {
		asked := filter()
		asked.Status = order.StatusOpen

		assertListed(t, service, asked, 2, 2, 1)
	})

	t.Run("cancelled", func(t *testing.T) {
		asked := filter()
		asked.Status = order.StatusCancelled

		assertListed(t, service, asked, 1, 3)
	})

	t.Run("from and to are inclusive", func(t *testing.T) {
		asked := filter()
		asked.From, asked.To = "2026-02-01", "2026-03-01"

		assertListed(t, service, asked, 2, 2, 1)
	})

	t.Run("from after to", func(t *testing.T) {
		asked := filter()
		asked.From, asked.To = "2026-03-01", "2026-02-01"

		assertListed(t, service, asked, 0)
	})

	t.Run("dates the database has no name for", func(t *testing.T) {
		asked := filter()
		asked.To = "0000-01-01"

		assertListed(t, service, asked, 0)
	})

	t.Run("second page", func(t *testing.T) {
		asked := filter()
		asked.Paging = httpapi.Paging{Page: 2, PageSize: 2}

		assertListed(t, service, asked, 3, 3)
	})

	t.Run("breaks ties of date, customer and amount in the direction asked", func(t *testing.T) {
		equal := testdb.New(t)
		tied := reset(t, equal)
		create(t, tied, dated(today))
		create(t, tied, dated(today))
		descending, ascending := filter(), filter()
		ascending.Direction = httpapi.Ascending

		assertListed(t, tied, descending, 2, 2, 1)
		assertListed(t, tied, ascending, 2, 1, 2)
		descending.Sort, ascending.Sort = order.SortCustomer, order.SortCustomer
		assertListed(t, tied, descending, 2, 2, 1)
		assertListed(t, tied, ascending, 2, 1, 2)
		descending.Sort, ascending.Sort = order.SortGross, order.SortGross
		assertListed(t, tied, descending, 2, 2, 1)
		assertListed(t, tied, ascending, 2, 1, 2)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := order.NewService(closed).List(t.Context(), filter())

		require.Error(t, err)
	})
}
