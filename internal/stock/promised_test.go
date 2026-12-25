package stock_test

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func promise(t *testing.T, db *sqlx.DB, productID int64, quantities ...string) int64 {
	t.Helper()
	buyer, err := customer.NewService(db).Create(t.Context(),
		customer.Details{
			Kind: customer.KindBusiness, Name: "Acme Example", Address: check.Address{Country: "IT"},
		}, 0)
	require.NoError(t, err)
	draft := order.Draft{CustomerID: buyer.ID, Date: today}
	for _, quantity := range quantities {
		draft.Lines = append(draft.Lines, order.LineDraft{
			ProductID: &productID, Description: "Widget", Quantity: quantity, NetUnitPrice: "1", VatRateID: 1,
		})
	}
	created, err := order.NewService(db).Create(t.Context(), draft, 0)
	require.NoError(t, err)
	return created.ID
}

func TestPromised(t *testing.T) {
	db := testdb.New(t)

	t.Run("sums open orders and leaves cancelled ones out", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "4")
		move(t, service, id, load("5"))
		promise(t, db, id, "2", "1.5")
		promise(t, db, id, "3")
		cancelled := promise(t, db, id, "100")
		_, err := order.NewService(db).Cancel(t.Context(), cancelled)
		require.NoError(t, err)

		level, err := service.Level(t.Context(), id)
		require.NoError(t, err)
		page, err := service.List(t.Context(), stock.Filter{
			Status: httpapi.StatusActive, Sort: stock.SortName, Direction: httpapi.Ascending,
			Paging: httpapi.Paging{Page: 1, PageSize: pageSize},
		})

		require.NoError(t, err)
		assert.Equal(t, "6.5", level.Promised.String())
		assert.Equal(t, "-1.5", level.Available.String())
		assert.False(t, level.BelowMinimum)
		assert.Equal(t, []stock.Level{level}, page.Items)
	})
}

func TestPromisedInvoiced(t *testing.T) {
	db := testdb.New(t)

	t.Run("a draft does not reduce it and a closed order keeps the invoiced part", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "0")
		orderID := promise(t, db, id, "10")
		source, err := order.NewService(db).Get(t.Context(), orderID)
		require.NoError(t, err)
		drafts := invoice.NewService(db, customer.NewService(db), settings.NewService(db), service)
		_, err = drafts.Create(t.Context(), billed(source.CustomerID, &source.ID, &source.Lines[0].ID, id), 0)
		require.NoError(t, err)
		_, err = drafts.Create(t.Context(), billed(source.CustomerID, nil, nil, id), 0)
		require.NoError(t, err)

		open, err := service.Level(t.Context(), id)
		require.NoError(t, err)
		_, err = order.NewService(db).Close(t.Context(), orderID)
		require.NoError(t, err)
		closed, err := service.Level(t.Context(), id)

		require.NoError(t, err)
		assert.Equal(t, "10", open.Promised.String())
		assert.Equal(t, "4", closed.Promised.String())
	})
}

func TestPromisedIssued(t *testing.T) {
	db := testdb.New(t)

	t.Run("open, closed and cancelled orders with draft, issued and cancelled invoices", func(t *testing.T) {
		service := reset(t, db)
		execute(t, db, "TRUNCATE company_profile, company_logo")
		require.NoError(t, company.NewService(db, nil).Update(t.Context(), company.Profile{
			Name: "Example Seller", VATNumber: "12345678903",
			Address: check.Address{Street: "Via Esempio 1", PostalCode: "00100", City: "Roma", Country: "IT"},
		}, 0))
		id := add(t, db, "A", "Alpha", "0")
		orderID := promise(t, db, id, "20")
		execute(t, db, "UPDATE customers SET street = 'Via Prova 2', postal_code = '00100', city = 'Roma', vat_number = '12345678903'")
		source, err := order.NewService(db).Get(t.Context(), orderID)
		require.NoError(t, err)
		invoices := invoice.NewService(db, customer.NewService(db), settings.NewService(db), service)
		bill := billed(source.CustomerID, &source.ID, &source.Lines[0].ID, id)
		_, err = invoices.Create(t.Context(), bill, 0)
		require.NoError(t, err)
		issued, err := invoices.Create(t.Context(), bill, 0)
		require.NoError(t, err)
		cancelled, err := invoices.Create(t.Context(), bill, 0)
		require.NoError(t, err)
		_, err = invoices.Issue(t.Context(), issued.ID, invoice.IssueNumber{Number: 1, NumberingID: 1}, 1)
		require.NoError(t, err)
		_, err = invoices.Issue(t.Context(), cancelled.ID, invoice.IssueNumber{Number: 2, NumberingID: 1}, 1)
		require.NoError(t, err)
		_, err = invoices.Cancel(t.Context(), cancelled.ID, "no", 2)
		require.NoError(t, err)
		dropped := promise(t, db, add(t, db, "B", "Beta", "0"), "5")

		open, err := service.Level(t.Context(), id)
		require.NoError(t, err)
		_, err = order.NewService(db).Close(t.Context(), orderID)
		require.NoError(t, err)
		closed, err := service.Level(t.Context(), id)
		require.NoError(t, err)
		_, err = order.NewService(db).Cancel(t.Context(), dropped)
		require.NoError(t, err)
		gone, err := service.Level(t.Context(), id+1)

		require.NoError(t, err)
		assert.Equal(t, "16", open.Promised.String())
		assert.Equal(t, "4", closed.Promised.String())
		assert.Equal(t, "0", gone.Promised.String())
		assert.Equal(t, "-4", closed.OnHand.String())
	})
}

func billed(customerID int64, orderID, orderLineID *int64, productID int64) invoice.Draft {
	return invoice.Draft{
		Kind: invoice.KindInvoice, OrderID: orderID, CustomerID: customerID, Date: today, DueDate: new(today),
		Lines: []invoice.LineDraft{{OrderLineID: orderLineID, Draft: documentline.Draft{
			ProductID: &productID, Description: "Widget", Quantity: "4", NetUnitPrice: "1", VatRateID: 1,
		}}},
	}
}
