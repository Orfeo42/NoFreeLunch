package stock_test

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func saleInvoice(t *testing.T, db *sqlx.DB, service *stock.Service, productID int64) int64 {
	t.Helper()
	customers := customer.NewService(db)
	buyer, err := customers.Create(t.Context(), customer.Details{
		Kind: customer.KindBusiness, Name: "Buyer Example", Address: check.Address{Country: "IT"},
	}, 0)
	require.NoError(t, err)
	created, err := invoice.NewService(db, customers, settings.NewService(db), service).
		Create(t.Context(), billed(buyer.ID, nil, nil, productID), 0)
	require.NoError(t, err)
	return created.ID
}

func issueNumbered(t *testing.T, db *sqlx.DB, service *stock.Service, made invoice.Draft, number,
	numberingID int64,
) {
	t.Helper()
	address := check.Address{Street: "Via Esempio 1", PostalCode: "00100", City: "Roma", Country: "IT"}
	execute(t, db, "TRUNCATE company_profile, company_logo")
	require.NoError(t, company.NewService(db, nil).Update(t.Context(), company.Profile{
		Name: "Example Seller", VATNumber: "12345678903", Address: address,
	}, 0))
	customers := customer.NewService(db)
	buyer, err := customers.Create(t.Context(), customer.Details{
		Kind: customer.KindPerson, Name: "Buyer Example", TaxCode: "RSSMRA80A01H501U", Address: address,
	}, 0)
	require.NoError(t, err)
	made.CustomerID = buyer.ID
	invoices := invoice.NewService(db, customers, settings.NewService(db), service)
	created, err := invoices.Create(t.Context(), made, 0)
	require.NoError(t, err)
	_, err = invoices.Issue(t.Context(), created.ID, invoice.IssueNumber{Number: number, NumberingID: numberingID}, 1)
	require.NoError(t, err)
}

func sell(t *testing.T, db *sqlx.DB, service *stock.Service, invoiceID int64, lines ...stock.SaleLine) error {
	t.Helper()
	tx := begin(t, db)
	if err := service.RecordSale(t.Context(), tx, invoiceID, now(), lines); err != nil {
		require.NoError(t, tx.Rollback())
		return err
	}
	return tx.Commit()
}

func reverse(t *testing.T, db *sqlx.DB, service *stock.Service, invoiceID int64) {
	t.Helper()
	tx := begin(t, db)
	require.NoError(t, service.ReverseSale(t.Context(), tx, invoiceID))
	require.NoError(t, tx.Commit())
}

func TestSale(t *testing.T) {
	db := testdb.New(t)

	t.Run("records tracked products only", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		untracked := addUntracked(t, db, product.KindService)
		invoiceID := saleInvoice(t, db, service, id)

		require.NoError(t, sell(t, db, service, invoiceID,
			stock.SaleLine{ProductID: untracked, Quantity: unit},
			stock.SaleLine{ProductID: id, Quantity: 3 * unit}))

		assert.Equal(t, "-3", onHand(t, service, id))
		assert.Equal(t, 1, stored(t, db))
	})

	t.Run("nothing to sell", func(t *testing.T) {
		service := reset(t, db)
		untracked := addUntracked(t, db, product.KindService)

		require.NoError(t, sell(t, db, service, unknownID))
		require.NoError(t, sell(t, db, service, unknownID, stock.SaleLine{ProductID: untracked, Quantity: unit}))

		assert.Zero(t, stored(t, db))
	})

	t.Run("refuses a sale beyond the stock at its line", func(t *testing.T) {
		service := reset(t, db)
		execute(t, db, forbidNegative)
		id := add(t, db, "A", "Alpha", "")
		invoiceID := saleInvoice(t, db, service, id)

		err := sell(t, db, service, invoiceID,
			stock.SaleLine{ProductID: id, Quantity: unit, Location: "lines[0].quantity"})

		assertFields(t, err, field("lines[0].quantity", apperr.FieldStockTooLow))
		assert.Zero(t, stored(t, db))
	})

	t.Run("reverses the sale of one invoice today", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		move(t, service, id, load("10"))
		first, second := saleInvoice(t, db, service, id), saleInvoice(t, db, service, id)
		require.NoError(t, sell(t, db, service, first, stock.SaleLine{ProductID: id, Quantity: 3 * unit}))
		require.NoError(t, sell(t, db, service, second, stock.SaleLine{ProductID: id, Quantity: 2 * unit}))

		reverse(t, db, service, first)

		page, err := service.Movements(t.Context(), id, httpapi.Paging{Page: 1, PageSize: pageSize})
		require.NoError(t, err)
		assert.Equal(t, "8", onHand(t, service, id))
		assert.Equal(t, stock.KindSaleCancelled, page.Items[0].Kind)
		assert.Equal(t, "3", page.Items[0].Quantity.String())
		assert.Equal(t, today, page.Items[0].Date)
		assert.Equal(t, &first, page.Items[0].InvoiceID)
	})

	t.Run("shows the mark of the invoice", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		issueNumbered(t, db, service, billed(0, nil, nil, id), 12, 1)
		issueNumbered(t, db, service, billed(0, nil, nil, id), 12, 3)

		page, err := service.Movements(t.Context(), id, httpapi.Paging{Page: 1, PageSize: pageSize})

		require.NoError(t, err)
		assert.Equal(t, stock.KindSale, page.Items[0].Kind)
		assert.Equal(t, new(int64(12)), page.Items[0].InvoiceNumber)
		assert.Equal(t, "bis", page.Items[0].InvoiceNumberMark)
		assert.Empty(t, page.Items[1].InvoiceNumberMark)
	})

	t.Run("reversing an invoice without sales records nothing", func(t *testing.T) {
		service := reset(t, db)

		reverse(t, db, service, unknownID)

		assert.Zero(t, stored(t, db))
	})

	t.Run("fails on a finished transaction", func(t *testing.T) {
		service := reset(t, db)
		tx := begin(t, db)
		require.NoError(t, tx.Rollback())

		sold := service.RecordSale(t.Context(), tx, 1, time.Now(), []stock.SaleLine{{ProductID: 1, Quantity: unit}})
		reversed := service.ReverseSale(t.Context(), tx, 1)

		require.Error(t, sold)
		require.Error(t, reversed)
	})
}

func TestReturn(t *testing.T) {
	db := testdb.New(t)
	returned := func(t *testing.T, service *stock.Service, noteID int64, lines ...stock.SaleLine) {
		t.Helper()
		tx := begin(t, db)
		require.NoError(t, service.RecordReturn(t.Context(), tx, noteID, now(), lines))
		require.NoError(t, tx.Commit())
	}
	undo := func(t *testing.T, service *stock.Service, noteID int64) error {
		t.Helper()
		tx := begin(t, db)
		if err := service.ReverseReturn(t.Context(), tx, noteID); err != nil {
			require.NoError(t, tx.Rollback())
			return err
		}
		return tx.Commit()
	}

	t.Run("adds tracked goods and takes them out again today", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		untracked := addUntracked(t, db, product.KindService)
		noteID := saleInvoice(t, db, service, id)

		returned(t, service, noteID, stock.SaleLine{ProductID: id, Quantity: 2 * unit},
			stock.SaleLine{ProductID: untracked, Quantity: unit})
		added := onHand(t, service, id)
		require.NoError(t, undo(t, service, noteID))

		page, err := service.Movements(t.Context(), id, httpapi.Paging{Page: 1, PageSize: pageSize})
		require.NoError(t, err)
		assert.Equal(t, "2", added)
		assert.Equal(t, "0", onHand(t, service, id))
		assert.Equal(t, stock.KindReturnCancelled, page.Items[0].Kind)
		assert.Equal(t, "-2", page.Items[0].Quantity.String())
		assert.Equal(t, today, page.Items[0].Date)
		assert.Equal(t, stock.KindReturn, page.Items[1].Kind)
	})

	t.Run("shows the mark of the credit note", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		note := billed(0, nil, nil, id)
		note.Kind, note.DueDate = invoice.KindCreditNote, nil
		note.Lines[0].Returned = true

		issueNumbered(t, db, service, note, 1, 2)

		page, err := service.Movements(t.Context(), id, httpapi.Paging{Page: 1, PageSize: pageSize})
		require.NoError(t, err)
		assert.Equal(t, stock.KindReturn, page.Items[0].Kind)
		assert.Equal(t, new(int64(1)), page.Items[0].InvoiceNumber)
		assert.Equal(t, "E", page.Items[0].InvoiceNumberMark)
	})

	t.Run("refuses to take out what is gone", func(t *testing.T) {
		service := reset(t, db)
		id := add(t, db, "A", "Alpha", "")
		noteID := saleInvoice(t, db, service, id)
		returned(t, service, noteID, stock.SaleLine{ProductID: id, Quantity: unit})
		require.NoError(t, sell(t, db, service, saleInvoice(t, db, service, id),
			stock.SaleLine{ProductID: id, Quantity: unit}))
		execute(t, db, forbidNegative)

		err := undo(t, service, noteID)

		assertFields(t, err, field("lines", apperr.FieldStockTooLow))
		assert.Equal(t, "0", onHand(t, service, id))
	})

	t.Run("fails on a finished transaction", func(t *testing.T) {
		service := reset(t, db)
		tx := begin(t, db)
		require.NoError(t, tx.Rollback())

		recorded := service.RecordReturn(t.Context(), tx, 1, time.Now(), []stock.SaleLine{{ProductID: 1, Quantity: unit}})
		reversed := service.ReverseReturn(t.Context(), tx, 1)

		require.Error(t, recorded)
		require.Error(t, reversed)
	})
}
