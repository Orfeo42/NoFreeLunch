package invoice_test

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	tenGross   = amount.Money(2440)
	beforeDate = "2026-03-09"
)

func noteLine(line invoice.InvoiceLine, quantity string) invoice.LineDraft {
	made := free(quantity)
	made.CreditedLineID, made.ProductID = &line.ID, line.ProductID
	return made
}

func returning(line invoice.LineDraft) invoice.LineDraft {
	line.Returned = true
	return line
}

func priced(line invoice.LineDraft, price string) invoice.LineDraft {
	line.NetUnitPrice = price
	return line
}

func freeNote(lines ...invoice.LineDraft) invoice.Draft {
	return invoice.Draft{Kind: invoice.KindCreditNote, CustomerID: 1, Date: today, Lines: lines}
}

func noteOf(source invoice.Invoice, lines ...invoice.LineDraft) invoice.Draft {
	made := freeNote(lines...)
	made.CreditedInvoiceID, made.CustomerID = &source.ID, source.CustomerID
	return made
}

func billedInvoice(t *testing.T, service *invoice.Service, number int64, lines ...invoice.LineDraft) invoice.Invoice {
	t.Helper()
	return issue(t, service, create(t, service, draft(lines...)).ID, number)
}

func issuedNote(t *testing.T, service *invoice.Service, made invoice.Draft, number int64) invoice.Invoice {
	t.Helper()
	return issue(t, service, create(t, service, made).ID, number)
}

func get(t *testing.T, service *invoice.Service, id int64) invoice.Invoice {
	t.Helper()
	found, err := service.Get(t.Context(), id)
	require.NoError(t, err)
	return found
}

func refused(t *testing.T, service *invoice.Service, made invoice.Draft, want ...apperr.FieldError) {
	t.Helper()
	_, err := service.Create(t.Context(), made, 0)
	assertFields(t, err, want...)
}

func stockedSale(t *testing.T, db *sqlx.DB, service *invoice.Service, quantity string) (int64, invoice.Invoice) {
	t.Helper()
	stocked := addStocked(t, db, "10")
	return stocked, billedInvoice(t, service, 1, selling(stocked, quantity))
}

func TestCreditNoteDraft(t *testing.T) {
	db := testdb.New(t)

	t.Run("linked to its invoice with negative amounts", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("10"))

		created := create(t, service, noteOf(source, noteLine(source.Lines[0], "1")))
		listed, err := service.List(t.Context(), filter())

		require.NoError(t, err)
		assert.Equal(t, invoice.KindCreditNote, created.Kind)
		assert.Equal(t, &invoice.CreditedInvoice{ID: source.ID, Number: 1, Year: issuedYear, Date: today},
			created.CreditedInvoice)
		assert.Equal(t, new(today), created.DueDate)
		assert.Equal(t, gross, created.Totals.GrossCents)
		assert.Equal(t, &source.Lines[0].ID, created.Lines[0].CreditedLineID)
		assert.Nil(t, created.PaymentStatus)
		assert.Empty(t, created.CreditNotes)
		assert.Equal(t, invoice.KindCreditNote, listed.Items[0].Kind)
		assert.Equal(t, -gross, listed.Items[0].GrossCents)
		assert.Equal(t, []invoice.CreditNoteSummary{{
			ID: created.ID, Date: today, Status: invoice.StatusDraft, GrossCents: -gross,
		}}, get(t, service, source.ID).CreditNotes)
		assert.Equal(t, tenGross, get(t, service, source.ID).OwedCents)
	})

	t.Run("a due date and an order", func(t *testing.T) {
		service := ready(t, db)
		made := freeNote(free("1"))
		made.DueDate, made.OrderID = new(dueDay), new(unknownID)

		refused(t, service, made,
			field("body.due_date", apperr.FieldInvalid), field("body.order_id", apperr.FieldInvalid))
	})

	t.Run("an invoice with what only a credit note has", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))
		made := draft(returning(noteLine(source.Lines[0], "1")))
		made.CreditedInvoiceID = &source.ID

		refused(t, service, made,
			field("body.credited_invoice_id", apperr.FieldInvalid),
			field("body.lines[0].credited_line_id", apperr.FieldInvalid),
			field("body.lines[0].returned", apperr.FieldInvalid))
	})

	t.Run("an unknown credited invoice", func(t *testing.T) {
		service := ready(t, db)
		made := freeNote(free("1"))
		made.CreditedInvoiceID = new(unknownID)

		refused(t, service, made, field("body.credited_invoice_id", apperr.FieldInvalid))
	})

	t.Run("a draft as credited invoice", func(t *testing.T) {
		service := ready(t, db)
		source := create(t, service, draft(free("1")))

		refused(t, service, noteOf(source, noteLine(source.Lines[0], "1")),
			field("body.credited_invoice_id", apperr.FieldInvalid))
	})

	t.Run("a cancelled invoice as credited invoice", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))
		cancel(t, service, source.ID)

		refused(t, service, noteOf(source, noteLine(source.Lines[0], "1")),
			field("body.credited_invoice_id", apperr.FieldInvalid))
	})

	t.Run("a credit note as credited invoice", func(t *testing.T) {
		service := ready(t, db)
		other := issuedNote(t, service, freeNote(free("1")), 1)

		refused(t, service, noteOf(other, noteLine(other.Lines[0], "1")),
			field("body.credited_invoice_id", apperr.FieldInvalid))
	})

	t.Run("another customer and a date before the invoice", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))
		made := noteOf(source, noteLine(source.Lines[0], "1"))
		made.CustomerID, made.Date = addCustomer(t, db, "Zeta Example"), beforeDate

		refused(t, service, made,
			field("body.customer_id", apperr.FieldInvalid), field("body.date", apperr.FieldOutOfRange))
	})

	t.Run("lines that do not fit the credited ones", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("2"), free("2"), free("2"), free("2"))
		other := billedInvoice(t, service, 2, free("2"))
		widget := addProduct(t, db)
		changed := noteLine(source.Lines[1], "3")
		changed.ProductID, changed.VatRateID, changed.NetUnitPrice = &widget, 2, "2.01"

		refused(t, service, noteOf(source,
			noteLine(source.Lines[0], "1"), changed, noteLine(source.Lines[0], "1"), free("1"),
			noteLine(other.Lines[0], "1")),
			field("body.lines[1].product_id", apperr.FieldInvalid),
			field("body.lines[1].vat_rate_id", apperr.FieldInvalid),
			field("body.lines[1].quantity", apperr.FieldMoreThanRemaining),
			field("body.lines[1].net_unit_price", apperr.FieldOutOfRange),
			field("body.lines[3].credited_line_id", apperr.FieldRequired),
			field("body.lines[4].credited_line_id", apperr.FieldInvalid),
		)
	})

	t.Run("without an invoice free lines only", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))

		created := create(t, service, freeNote(free("100")))

		assert.Nil(t, created.CreditedInvoice)
		refused(t, service, freeNote(noteLine(source.Lines[0], "1"), returning(free("1"))),
			field("body.lines[0].credited_line_id", apperr.FieldInvalid),
			field("body.lines[1].returned", apperr.FieldInvalid))
	})

	t.Run("goods come back without an invoice", func(t *testing.T) {
		service := ready(t, db)
		widget := addProduct(t, db)
		line := free("1")
		line.ProductID = &widget

		created := create(t, service, freeNote(returning(line)))

		assert.True(t, created.Lines[0].Returned)
	})

	t.Run("more than the issued credit notes leave", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("2"))
		issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1.5")), 2)

		refused(t, service, noteOf(source, noteLine(source.Lines[0], "1")),
			field("body.lines[0].quantity", apperr.FieldMoreThanRemaining))
		create(t, service, noteOf(source, noteLine(source.Lines[0], "0.5")))
	})

	t.Run("more goods back than were sold", func(t *testing.T) {
		service := ready(t, db)
		_, source := stockedSale(t, db, service, "3")
		issuedNote(t, service, noteOf(source, returning(priced(noteLine(source.Lines[0], "2"), "0"))), 2)

		refused(t, service, noteOf(source, returning(noteLine(source.Lines[0], "2"))),
			field("body.lines[0].quantity", apperr.FieldMoreThanRemaining))
		create(t, service, noteOf(source, returning(noteLine(source.Lines[0], "1"))))
	})

	t.Run("takes what became archived", func(t *testing.T) {
		service := ready(t, db)
		widget := addProduct(t, db)
		line := free("1")
		line.ProductID = &widget
		source := billedInvoice(t, service, 1, line)
		archiveAll(t, db, widget)

		created := create(t, service, noteOf(source, noteLine(source.Lines[0], "1")))
		issued := issue(t, service, created.ID, 2)

		assert.Equal(t, &widget, issued.Lines[0].ProductID)
		assert.Equal(t, int64(1), issued.Lines[0].VatRate.ID)
	})

	t.Run("without an invoice nothing archived", func(t *testing.T) {
		service := ready(t, db)
		_, err := vatrate.NewService(db).Archive(t.Context(), 1)
		require.NoError(t, err)

		refused(t, service, freeNote(free("1")), field("body.lines[0].vat_rate_id", apperr.FieldInvalid))
	})

	t.Run("kind and credited invoice stay", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))
		note := create(t, service, noteOf(source, noteLine(source.Lines[0], "1")))
		plain := create(t, service, draft(free("1")))

		_, toInvoice := service.Update(t.Context(), note.ID, draft(free("1")), 1)
		_, toNote := service.Update(t.Context(), plain.ID, freeNote(free("1")), 1)

		assertFields(t, toInvoice,
			field("body.kind", apperr.FieldInvalid), field("body.credited_invoice_id", apperr.FieldInvalid),
			field("body.due_date", apperr.FieldInvalid),
			field("body.lines[0].credited_line_id", apperr.FieldRequired))
		assertFields(t, toNote, field("body.kind", apperr.FieldInvalid))
	})

	t.Run("saves and deletes a draft", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("2"))
		created := create(t, service, noteOf(source, noteLine(source.Lines[0], "1")))

		saved, err := service.Update(t.Context(), created.ID,
			noteOf(source, keeping(created.Lines[0].ID, noteLine(source.Lines[0], "2"))), 1)
		require.NoError(t, err)

		assert.Equal(t, "2", saved.Lines[0].Quantity.String())
		require.NoError(t, service.Delete(t.Context(), created.ID))
		assert.Empty(t, get(t, service, source.ID).CreditNotes)
	})

	t.Run("a draft whose invoice got cancelled", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))
		created := create(t, service, noteOf(source, noteLine(source.Lines[0], "1")))
		cancel(t, service, source.ID)

		assert.Equal(t, gross, get(t, service, created.ID).Totals.GrossCents)
		_, saved := service.Update(t.Context(), created.ID, noteOf(source, noteLine(source.Lines[0], "1")), 1)
		_, issued := service.Issue(t.Context(), created.ID, normal(2), 1)

		assertFields(t, saved, field("body.credited_invoice_id", apperr.FieldInvalid))
		assertFields(t, issued, field("invoice.credited_invoice_id", apperr.FieldInvalid))
	})

	t.Run("has no stock shortages", func(t *testing.T) {
		service := ready(t, db)
		stocked := addStocked(t, db, "1")
		line := selling(stocked, "5")
		created := create(t, service, freeNote(returning(line)))

		found, err := service.Shortages(t.Context(), created.ID)

		require.NoError(t, err)
		assert.Empty(t, found)
	})
}

func TestIssueCreditNote(t *testing.T) {
	db := testdb.New(t)

	t.Run("a partial one lowers what is owed", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("10"))

		note := issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1")), 2)
		found := get(t, service, source.ID)

		assertMoney(t, found, invoice.PaymentStatusPartlyPaid, 0, tenGross-gross)
		assert.Equal(t, gross, found.CreditedCents)
		assertMoney(t, note, invoice.PaymentStatusPaid, 0, 0)
		assert.Equal(t, gross, note.CreditedCents)
		assert.Equal(t, gross, note.Totals.GrossCents)
		require.Len(t, found.CreditUses, 1)
		assert.Equal(t, note.CreditUses, found.CreditUses)
		use := found.CreditUses[0]
		assert.Equal(t, gross, use.AmountCents)
		assert.Equal(t, today, use.Date)
		assert.Nil(t, use.Method)
		assert.Equal(t, note.ID, use.CreditNoteID)
		assert.Equal(t, int64(2), use.CreditNoteNumber)
		assert.Equal(t, &source.ID, use.InvoiceID)
		assert.Equal(t, source.Number, use.InvoiceNumber)
		assert.Equal(t, -gross, found.CreditNotes[0].GrossCents)
		assert.Equal(t, int64(2), *found.CreditNotes[0].Number)
	})

	t.Run("a full one settles an unpaid invoice", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("10"))

		issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "10")), 2)

		assertMoney(t, get(t, service, source.ID), invoice.PaymentStatusPaid, 0, 0)
	})

	t.Run("leaves the rest as credit after a payment", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("10"))
		pay(t, service, source.ID, tenGross-part)

		note := issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1")), 2)

		assertMoney(t, note, invoice.PaymentStatusCreditLeft, 0, part-gross)
		assert.Equal(t, part, note.CreditedCents)
		assertMoney(t, get(t, service, source.ID), invoice.PaymentStatusPaid, tenGross-part, 0)
	})

	t.Run("nothing to use on a paid invoice", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))
		pay(t, service, source.ID, gross)

		note := issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1")), 2)

		assert.Empty(t, note.CreditUses)
		assertMoney(t, note, invoice.PaymentStatusCreditLeft, 0, -gross)
	})

	t.Run("freezes the credited invoice", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 7, free("1"))

		note := issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1")), 8)
		var frozen string
		require.NoError(t, db.GetContext(t.Context(), &frozen,
			"SELECT document -> 'credited_invoice' ->> 'number' FROM invoices WHERE kind = 'credit_note'"))

		assert.Equal(t, "7", frozen)
		assert.Equal(t, &invoice.CreditedInvoice{ID: source.ID, Number: 7, Year: issuedYear, Date: today},
			note.CreditedInvoice)
		assert.Equal(t, "Acme Example", note.Customer.Name)
		assert.Equal(t, invoice.StatusIssued, note.Status)
	})

	t.Run("only returned lines go into stock", func(t *testing.T) {
		service := ready(t, db)
		stocked := addStocked(t, db, "10")
		source := billedInvoice(t, service, 1, selling(stocked, "3"), selling(stocked, "2"))

		note := issuedNote(t, service, noteOf(source,
			returning(noteLine(source.Lines[0], "1")), noteLine(source.Lines[1], "2")), 2)
		page, err := stocks(db).Movements(t.Context(), stocked, httpapi.Paging{Page: 1, PageSize: pageSize})

		require.NoError(t, err)
		assert.Equal(t, "6", level(t, db, stocked).OnHand.String())
		assert.Equal(t, stock.KindReturn, page.Items[0].Kind)
		assert.Equal(t, "1", page.Items[0].Quantity.String())
		assert.Equal(t, today, page.Items[0].Date)
		assert.Equal(t, &note.ID, page.Items[0].InvoiceID)
		assert.Equal(t, int64(2), *page.Items[0].InvoiceNumber)
	})

	t.Run("shares the numbers with the invoices", func(t *testing.T) {
		service := ready(t, db)
		issuedNote(t, service, freeNote(free("1")), 4)
		made := create(t, service, draft(free("1")))

		next := nextNormal(t, service)
		_, taken := service.Issue(t.Context(), made.ID, normal(4), 1)

		assert.Equal(t, int64(5), next)
		assertFields(t, taken, field("body.number", apperr.FieldAlreadyUsed))
	})

	t.Run("an invoice and a credit note with the same number at the same time", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))
		note := create(t, service, noteOf(source, noteLine(source.Lines[0], "1")))
		made := create(t, service, draft(free("1")))

		failures := together(
			func() error {
				_, err := service.Issue(t.Context(), note.ID, normal(2), 1)
				return err
			},
			func() error {
				_, err := service.Issue(t.Context(), made.ID, normal(2), 1)
				return err
			},
		)

		require.NoError(t, failures[1])
		assertFields(t, failures[0], field("body.number", apperr.FieldAlreadyUsed))
	})

	t.Run("two at the same time above the invoice", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("10"))
		first := create(t, service, noteOf(source, noteLine(source.Lines[0], "6")))
		second := create(t, service, noteOf(source, noteLine(source.Lines[0], "6")))

		failures := together(
			func() error {
				_, err := service.Issue(t.Context(), first.ID, normal(2), 1)
				return err
			},
			func() error {
				_, err := service.Issue(t.Context(), second.ID, normal(3), 1)
				return err
			},
		)

		require.NoError(t, failures[1])
		assertFields(t, failures[0], field("lines[0].quantity", apperr.FieldMoreThanRemaining))
		assert.Equal(t, tenGross*4/10, get(t, service, source.ID).OwedCents)
	})

	t.Run("more goods back at issue", func(t *testing.T) {
		service := ready(t, db)
		stocked, source := stockedSale(t, db, service, "2")
		first := create(t, service, noteOf(source, returning(priced(noteLine(source.Lines[0], "2"), "0.5"))))
		second := create(t, service, noteOf(source, returning(priced(noteLine(source.Lines[0], "2"), "0.5"))))
		issue(t, service, first.ID, 2)

		_, err := service.Issue(t.Context(), second.ID, normal(3), 1)

		assertFields(t, err, field("lines[0].quantity", apperr.FieldMoreThanRemaining))
		assert.Equal(t, "10", level(t, db, stocked).OnHand.String())
	})
}

func TestCancelCredited(t *testing.T) {
	db := testdb.New(t)

	t.Run("an invoice with an issued credit note", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("10"))
		issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1")), 2)

		_, err := service.Cancel(t.Context(), source.ID, "no", 2)

		require.ErrorIs(t, err, apperr.ErrInvoiceCredited)
	})

	t.Run("an invoice with a draft of a credit note", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))
		create(t, service, noteOf(source, noteLine(source.Lines[0], "1")))

		assert.Equal(t, invoice.StatusCancelled, cancel(t, service, source.ID).Status)
	})

	t.Run("an invoice paid with a credit", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))
		note := issuedNote(t, service, freeNote(free("1")), 2)
		_, err := service.RecordCreditUse(t.Context(), note.ID, using(source.ID, part))
		require.NoError(t, err)

		_, err = service.Cancel(t.Context(), source.ID, "no", 2)

		require.ErrorIs(t, err, apperr.ErrInvoiceHasPayments)
	})

	t.Run("a credit note gives the amount and the goods back", func(t *testing.T) {
		service := ready(t, db)
		stocked, source := stockedSale(t, db, service, "3")
		note := issuedNote(t, service, noteOf(source, returning(noteLine(source.Lines[0], "1"))), 2)

		cancelled := cancel(t, service, note.ID)
		found := get(t, service, source.ID)
		page, err := stocks(db).Movements(t.Context(), stocked, httpapi.Paging{Page: 1, PageSize: pageSize})

		require.NoError(t, err)
		assert.Equal(t, invoice.StatusCancelled, cancelled.Status)
		assertNoMoney(t, cancelled)
		assert.Zero(t, cancelled.CreditedCents)
		assert.NotNil(t, cancelled.CreditUses[0].ReversedAt)
		assert.Zero(t, found.CreditedCents)
		assert.Equal(t, invoice.StatusCancelled, found.CreditNotes[0].Status)
		assert.Equal(t, found.Totals.GrossCents, found.OwedCents)
		assert.Equal(t, "7", level(t, db, stocked).OnHand.String())
		assert.Equal(t, stock.KindReturnCancelled, page.Items[0].Kind)
		assert.Equal(t, "-1", page.Items[0].Quantity.String())
		cancel(t, service, source.ID)
	})

	t.Run("a credit used on another invoice", func(t *testing.T) {
		service := ready(t, db)
		other := billedInvoice(t, service, 1, free("1"))
		note := issuedNote(t, service, freeNote(free("1")), 2)
		_, err := service.RecordCreditUse(t.Context(), note.ID, using(other.ID, part))
		require.NoError(t, err)

		_, err = service.Cancel(t.Context(), note.ID, "no", 2)

		require.ErrorIs(t, err, apperr.ErrCreditUsed)
		assert.Equal(t, part, get(t, service, other.ID).CreditedCents)
	})

	t.Run("a credit paid back keeps the use on its invoice", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("10"))
		pay(t, service, source.ID, tenGross-part)
		note := issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1")), 2)
		_, err := service.RecordCreditUse(t.Context(), note.ID, payingBack(part))
		require.NoError(t, err)

		_, err = service.Cancel(t.Context(), note.ID, "no", 2)

		require.ErrorIs(t, err, apperr.ErrCreditUsed)
		assert.Equal(t, part, get(t, service, source.ID).CreditedCents)
	})

	t.Run("goods already gone with stock below zero forbidden", func(t *testing.T) {
		service := ready(t, db)
		stocked := addStocked(t, db, "1")
		line := selling(stocked, "5")
		note := issuedNote(t, service, freeNote(returning(line)), 1)
		billedInvoice(t, service, 2, selling(stocked, "6"))
		execute(t, db, forbidNegative)

		_, err := service.Cancel(t.Context(), note.ID, "no", 2)

		assertFields(t, err, field("lines", apperr.FieldStockTooLow))
		assert.Equal(t, invoice.StatusIssued, get(t, service, note.ID).Status)
	})
}

func TestCreditable(t *testing.T) {
	db := testdb.New(t)

	t.Run("what issued credit notes leave", func(t *testing.T) {
		service := ready(t, db)
		stocked := addStocked(t, db, "10")
		source := billedInvoice(t, service, 1, selling(stocked, "3"), free("2"))
		issuedNote(t, service, noteOf(source, returning(noteLine(source.Lines[0], "1"))), 2)
		create(t, service, noteOf(source, noteLine(source.Lines[1], "2")))

		found, err := service.Creditable(t.Context(), source.ID)

		require.NoError(t, err)
		assert.Equal(t, source.Totals.GrossCents-gross, found.RemainingCents)
		require.Len(t, found.Lines, 2)
		assert.Equal(t, source.Lines[0].ID, found.Lines[0].InvoiceLineID)
		assert.Equal(t, "2", found.Lines[0].ReturnableQuantity.String())
		assert.Equal(t, "2", found.Lines[1].ReturnableQuantity.String())
	})

	t.Run("a draft", func(t *testing.T) {
		service := ready(t, db)

		_, err := service.Creditable(t.Context(), create(t, service, draft(free("1"))).ID)

		require.ErrorIs(t, err, apperr.ErrInvoiceNotIssued)
	})

	t.Run("a credit note", func(t *testing.T) {
		service := ready(t, db)

		_, err := service.Creditable(t.Context(), create(t, service, freeNote(free("1"))).ID)

		require.ErrorIs(t, err, apperr.ErrNotAnInvoice)
	})

	t.Run("an unknown invoice", func(t *testing.T) {
		_, err := ready(t, db).Creditable(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).Creditable(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestListByKind(t *testing.T) {
	db := testdb.New(t)
	service := ready(t, db)
	source := billedInvoice(t, service, 1, free("1"))
	issuedNote(t, service, freeNote(free("2")), 2)
	asked := func(kind invoice.Kind) invoice.Filter {
		made := filter()
		made.Kind = kind
		return made
	}

	t.Run("all", func(t *testing.T) {
		assertListed(t, service, asked(invoice.KindAll), 2, 2, source.ID)
	})

	t.Run("invoices", func(t *testing.T) {
		assertListed(t, service, asked(invoice.KindInvoice), 1, source.ID)
	})

	t.Run("credit notes", func(t *testing.T) {
		assertListed(t, service, asked(invoice.KindCreditNote), 1, 2)
	})

	t.Run("credit left", func(t *testing.T) {
		made := filter()
		made.PaymentStatus = invoice.PaymentStatusCreditLeft

		assertListed(t, service, made, 1, 2)
	})

	t.Run("owed leaves the credit notes out", func(t *testing.T) {
		made := filter()
		made.PaymentStatus = invoice.PaymentStatusOwed

		assertListed(t, service, made, 1, source.ID)
	})

	t.Run("by amount with credit notes first", func(t *testing.T) {
		made := filter()
		made.Sort, made.Direction = invoice.SortGross, httpapi.Ascending

		assertListed(t, service, made, 2, 2, source.ID)
	})
}

func TestCreditedRecordsAreFinal(t *testing.T) {
	db := testdb.New(t)
	service := ready(t, db)
	source := billedInvoice(t, service, 1, free("10"))
	issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1")), 2)
	create(t, service, draft(free("1")))
	rejected := func(t *testing.T, statement, message string) {
		t.Helper()
		_, err := db.ExecContext(t.Context(), statement)
		require.ErrorContains(t, err, message)
	}
	const finalNote = "issued invoices cannot be changed or deleted"
	const finalLines = "lines of issued invoices cannot be changed"
	const finalUse = "credit_uses can only be reversed once"

	t.Run("no change of the credited invoice", func(t *testing.T) {
		rejected(t, "UPDATE invoices SET credited_invoice_id = NULL WHERE kind = 'credit_note'", finalNote)
	})

	t.Run("no change of the kind", func(t *testing.T) {
		rejected(t, "UPDATE invoices SET kind = 'invoice' WHERE kind = 'credit_note'", finalNote)
	})

	t.Run("no change of a returned mark", func(t *testing.T) {
		rejected(t, "UPDATE invoice_lines SET returned = true", finalLines)
	})

	t.Run("no change of a credited line", func(t *testing.T) {
		rejected(t, "UPDATE invoice_lines SET credited_line_id = NULL", finalLines)
	})

	t.Run("no change of the credit use", func(t *testing.T) {
		rejected(t, "UPDATE credit_uses SET amount_cents = 1", finalUse)
		rejected(t, "DELETE FROM credit_uses", finalUse)
	})

	t.Run("reversed only once", func(t *testing.T) {
		execute(t, db, "UPDATE credit_uses SET reversed_at = now()")

		rejected(t, "UPDATE credit_uses SET reversed_at = now()", finalUse)
		rejected(t, "UPDATE credit_uses SET reversed_at = NULL", finalUse)
	})

	t.Run("an invoice is never negative", func(t *testing.T) {
		rejected(t, "UPDATE invoices SET gross_cents = -1 WHERE number IS NULL", "invoices_gross_sign")
	})

	t.Run("only a credit note credits", func(t *testing.T) {
		rejected(t, "UPDATE invoices SET credited_invoice_id = 1 WHERE number IS NULL",
			"invoices_only_credit_note_credits")
	})

	t.Run("a use has an invoice or a method", func(t *testing.T) {
		rejected(t, `INSERT INTO credit_uses (credit_note_id, used_on, amount_cents)
			VALUES (2, DATE '2026-03-10', 1)`, "credit_uses_method_only_when_paid_back")
	})
}

func reduced(line invoice.LineDraft) invoice.LineDraft {
	line.VatRateID = 2
	return line
}

func reducedNoteLine(line invoice.InvoiceLine, quantity string) invoice.LineDraft {
	return reduced(noteLine(line, quantity))
}

func assertGross(t *testing.T, found invoice.Invoice, vat, gross amount.Money) {
	t.Helper()
	assert.Equal(t, vat, found.Totals.VATCents)
	assert.Equal(t, gross, found.Totals.GrossCents)
	require.Len(t, found.Totals.VatSummary, 1)
	assert.Equal(t, vat, found.Totals.VatSummary[0].VATCents)
}

func TestCreditRounding(t *testing.T) {
	db := testdb.New(t)
	billed := func(t *testing.T, price string) (*invoice.Service, invoice.Invoice) {
		t.Helper()
		service := ready(t, db)
		line := priced(free("1"), price)
		return service, billedInvoice(t, service, 1, line, line)
	}

	t.Run("VAT rounded up once per note", func(t *testing.T) {
		service, source := billed(t, "10.03")

		first := issuedNote(t, service, noteOf(source, priced(noteLine(source.Lines[0], "1"), "10.03")), 2)
		draft := create(t, service, noteOf(source, priced(noteLine(source.Lines[1], "1"), "10.03")))
		second := issue(t, service, draft.ID, 3)

		assert.Equal(t, amount.Money(2447), source.Totals.GrossCents)
		assertGross(t, first, 221, 1224)
		assertGross(t, draft, 220, 1223)
		assertGross(t, second, 220, 1223)
		assert.Equal(t, amount.Money(-1223), get(t, service, source.ID).CreditNotes[1].GrossCents)
		assert.Zero(t, get(t, service, source.ID).OwedCents)
		assert.NotContains(t, get(t, service, source.ID).Actions, invoice.ActionCreateCreditNote)
	})

	t.Run("VAT rounded down once per note", func(t *testing.T) {
		service, source := billed(t, "10.02")

		first := issuedNote(t, service, noteOf(source, priced(noteLine(source.Lines[0], "1"), "10.02")), 2)
		second := issuedNote(t, service, noteOf(source, priced(noteLine(source.Lines[1], "1"), "10.02")), 3)

		assertGross(t, first, 220, 1222)
		assertGross(t, second, 221, 1223)
		assert.Zero(t, get(t, service, source.ID).OwedCents)
	})

	t.Run("a saved draft follows what was credited in between", func(t *testing.T) {
		service, source := billed(t, "10.03")
		later := create(t, service, noteOf(source, priced(noteLine(source.Lines[1], "1"), "10.03")))

		issuedNote(t, service, noteOf(source, priced(noteLine(source.Lines[0], "1"), "10.03")), 2)

		assertGross(t, later, 221, 1224)
		assert.Equal(t, amount.Money(-1224), later.GrossCents)
		saved := get(t, service, later.ID)
		assertGross(t, saved, 220, 1223)
		assert.Equal(t, amount.Money(-1223), saved.GrossCents)
		issued := issue(t, service, later.ID, 3)
		assertGross(t, issued, 220, 1223)
		assert.Equal(t, amount.Money(-1223), issued.GrossCents)
	})

	t.Run("two at once", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service, source := billed(t, "10.03")
		first := create(t, service, noteOf(source, priced(noteLine(source.Lines[0], "1"), "10.03")))
		second := create(t, service, noteOf(source, priced(noteLine(source.Lines[1], "1"), "10.03")))

		failures := together(
			func() error {
				_, err := service.Issue(t.Context(), first.ID, normal(2), 1)
				return err
			},
			func() error {
				_, err := service.Issue(t.Context(), second.ID, normal(3), 1)
				return err
			},
		)

		require.NoError(t, failures[0])
		require.NoError(t, failures[1])
		found := get(t, service, source.ID)
		assert.Zero(t, found.OwedCents)
		assert.Equal(t, found.Totals.GrossCents, found.CreditedCents)
	})

	t.Run("never above the VAT left", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, priced(free("10"), "0.03"))
		vat := make([]amount.Money, 0, 10)

		for number := range int64(10) {
			note := issuedNote(t, service, noteOf(source, priced(noteLine(source.Lines[0], "1"), "0.03")), number+2)
			vat = append(vat, note.Totals.VATCents)
		}

		assert.Equal(t, []amount.Money{1, 1, 1, 1, 1, 1, 1, 0, 0, 0}, vat)
		found := get(t, service, source.ID)
		assert.Equal(t, amount.Money(37), found.Totals.GrossCents)
		assert.Zero(t, found.OwedCents)
		assert.NotContains(t, found.Actions, invoice.ActionCreateCreditNote)
	})

	t.Run("each rate on its own", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, priced(free("1"), "20.00"), reduced(priced(free("1"), "40.00")))

		first := issuedNote(t, service, noteOf(source,
			priced(noteLine(source.Lines[0], "1"), "20.00"), priced(reducedNoteLine(source.Lines[1], "0.5"), "40.00")), 2)
		second := issuedNote(t, service,
			noteOf(source, priced(reducedNoteLine(source.Lines[1], "0.5"), "40.00")), 3)

		assert.Equal(t, amount.Money(640), first.Totals.VATCents)
		assert.Equal(t, amount.Money(200), second.Totals.VATCents)
		assert.Zero(t, get(t, service, source.ID).OwedCents)
	})
}

func assertNotOverCredited(t *testing.T, service *invoice.Service, source invoice.Invoice) {
	t.Helper()
	left := source.Totals.GrossCents
	for _, note := range get(t, service, source.ID).CreditNotes {
		if note.Status == invoice.StatusIssued {
			left += note.GrossCents
		}
	}
	assert.GreaterOrEqual(t, left, amount.Money(0))
}

func TestCreditedNetOfALine(t *testing.T) {
	db := testdb.New(t)
	tenPieces := func(t *testing.T) (*invoice.Service, invoice.Invoice) {
		t.Helper()
		service := ready(t, db)
		return service, billedInvoice(t, service, 1, priced(free("10"), "10"))
	}
	halfPrice := func(t *testing.T, service *invoice.Service, source invoice.Invoice) {
		t.Helper()
		issuedNote(t, service, noteOf(source, priced(noteLine(source.Lines[0], "10"), "5")), 2)
	}

	t.Run("what a lower price left", func(t *testing.T) {
		service, source := tenPieces(t)
		halfPrice(t, service, source)

		refused(t, service, noteOf(source, priced(noteLine(source.Lines[0], "6"), "10")),
			field("body.lines[0].quantity", apperr.FieldMoreThanRemaining))
		create(t, service, noteOf(source, priced(noteLine(source.Lines[0], "5"), "10")))
	})

	t.Run("nothing left of the line", func(t *testing.T) {
		service, source := tenPieces(t)
		halfPrice(t, service, source)
		issuedNote(t, service, noteOf(source, priced(noteLine(source.Lines[0], "10"), "5")), 3)

		refused(t, service, noteOf(source, priced(noteLine(source.Lines[0], "1"), "10")),
			field("body.lines[0].quantity", apperr.FieldMoreThanRemaining))
		create(t, service, noteOf(source, priced(noteLine(source.Lines[0], "1"), "0")))
	})

	t.Run("one line credited twice in a note", func(t *testing.T) {
		service, source := tenPieces(t)
		half := priced(noteLine(source.Lines[0], "5"), "10")

		refused(t, service, noteOf(source, half, priced(noteLine(source.Lines[0], "6"), "10")),
			field("body.lines[1].quantity", apperr.FieldMoreThanRemaining))
		issuedNote(t, service, noteOf(source, half, half), 2)

		assert.Zero(t, get(t, service, source.ID).OwedCents)
	})

	t.Run("goods back counted over the lines of a note", func(t *testing.T) {
		service := ready(t, db)
		_, source := stockedSale(t, db, service, "3")
		back := returning(priced(noteLine(source.Lines[0], "2"), "0"))

		refused(t, service, noteOf(source, back, back),
			field("body.lines[1].quantity", apperr.FieldMoreThanRemaining))
	})

	t.Run("checked again at issue", func(t *testing.T) {
		service, source := tenPieces(t)
		late := create(t, service, noteOf(source, priced(noteLine(source.Lines[0], "6"), "10")))
		halfPrice(t, service, source)

		_, err := service.Issue(t.Context(), late.ID, normal(3), 1)

		assertFields(t, err, field("lines[0].quantity", apperr.FieldMoreThanRemaining))
	})

	t.Run("told by creditable", func(t *testing.T) {
		service, source := tenPieces(t)
		issuedNote(t, service, noteOf(source, priced(noteLine(source.Lines[0], "3"), "10")), 2)
		create(t, service, noteOf(source, priced(noteLine(source.Lines[0], "1"), "10")))

		found, err := service.Creditable(t.Context(), source.ID)

		require.NoError(t, err)
		assert.Equal(t, amount.Money(7000), found.Lines[0].RemainingNetCents)
		assert.Equal(t, amount.Money(8540), found.RemainingCents)
	})

	t.Run("nothing on a cancelled invoice", func(t *testing.T) {
		service, source := tenPieces(t)
		cancel(t, service, source.ID)

		found, err := service.Creditable(t.Context(), source.ID)

		require.NoError(t, err)
		assert.Zero(t, found.RemainingCents)
		assert.Equal(t, []invoice.CreditableLine{{InvoiceLineID: source.Lines[0].ID}}, found.Lines)
	})
}

func TestWhatCanBeDone(t *testing.T) {
	db := testdb.New(t)
	blocked := func(t *testing.T, service *invoice.Service, id int64, want invoice.CancelBlock) {
		t.Helper()
		assert.Equal(t, &want, get(t, service, id).CancelBlock)
	}
	draftActions := []invoice.Action{invoice.ActionDelete, invoice.ActionEdit, invoice.ActionIssue}
	unpaid := []invoice.Action{invoice.ActionCancel, invoice.ActionCreateCreditNote, invoice.ActionRecordPayment}
	partlyPaid := []invoice.Action{invoice.ActionCreateCreditNote, invoice.ActionRecordPayment}
	unused := []invoice.Action{invoice.ActionCancel, invoice.ActionUseCredit}

	t.Run("a draft", func(t *testing.T) {
		service := ready(t, db)

		created := create(t, service, draft(free("1")))

		assert.Nil(t, created.CancelBlock)
		assert.Equal(t, draftActions, created.Actions)
		assert.Equal(t, draftActions, get(t, service, created.ID).Actions)
		saved, err := service.Update(t.Context(), created.ID, draft(free("2")), created.Version)
		require.NoError(t, err)
		assert.Equal(t, draftActions, saved.Actions)
	})

	t.Run("a draft free credit note", func(t *testing.T) {
		service := ready(t, db)

		created := create(t, service, freeNote(free("1")))

		assert.Equal(t, draftActions, created.Actions)
	})

	t.Run("a draft credit note of an issued invoice", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))

		created := create(t, service, noteOf(source, noteLine(source.Lines[0], "1")))

		assert.Equal(t, draftActions, created.Actions)
	})

	t.Run("a draft credit note of a cancelled invoice", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))
		made := noteOf(source, noteLine(source.Lines[0], "1"))
		created := create(t, service, made)

		cancel(t, service, source.ID)

		assert.Equal(t, []invoice.Action{invoice.ActionDelete}, get(t, service, created.ID).Actions)
		_, err := service.Update(t.Context(), created.ID, made, created.Version)
		require.ErrorIs(t, err, apperr.ErrValidation)
		_, err = service.Issue(t.Context(), created.ID, normal(2), created.Version)
		require.ErrorIs(t, err, apperr.ErrValidation)
		require.NoError(t, service.Delete(t.Context(), created.ID))
	})

	t.Run("an issued invoice unpaid", func(t *testing.T) {
		service := ready(t, db)

		source := billedInvoice(t, service, 1, free("1"))

		assert.Nil(t, source.CancelBlock)
		assert.Equal(t, unpaid, source.Actions)
	})

	t.Run("partly paid, then reversed", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))

		paid := pay(t, service, source.ID, part)
		reversed, err := service.ReversePayment(t.Context(), paid.Payments[0].ID)

		require.NoError(t, err)
		blockedPayment := invoice.CancelBlockPayments
		assert.Equal(t, &blockedPayment, paid.CancelBlock)
		assert.Equal(t, partlyPaid, paid.Actions)
		assert.Equal(t, unpaid, reversed.Actions)
	})

	t.Run("fully paid", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))

		paid := pay(t, service, source.ID, gross)

		assert.Equal(t, []invoice.Action{invoice.ActionCreateCreditNote}, paid.Actions)
	})

	t.Run("with a credit note", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("2"))

		issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1")), 2)

		blocked(t, service, source.ID, invoice.CancelBlockCreditNotes)
		assert.Equal(t, partlyPaid, get(t, service, source.ID).Actions)
	})

	t.Run("fully credited", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))

		note := issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1")), 2)

		assert.Equal(t, []invoice.Action{}, get(t, service, source.ID).Actions)
		assert.Nil(t, note.CancelBlock)
		assert.Equal(t, []invoice.Action{invoice.ActionCancel}, note.Actions)
	})

	t.Run("an imported invoice", func(t *testing.T) {
		service := ready(t, db)
		owed, settled := imported(1, ""), imported(2, "")
		owed.Settlement = nil
		tx := begin(t, db)
		ids, err := invoice.InsertImported(t.Context(), tx, []invoice.Imported{owed, settled})
		require.NoError(t, err)
		require.NoError(t, tx.Commit())

		assert.Equal(t, []invoice.Action{invoice.ActionCancel, invoice.ActionRecordPayment},
			get(t, service, ids[0]).Actions)
		assert.Equal(t, []invoice.Action{invoice.ActionRecordPayment}, get(t, service, ids[1]).Actions)
		cancelled, err := service.Cancel(t.Context(), ids[0], "wrong amounts", 1)
		require.NoError(t, err)
		assert.Equal(t, []invoice.Action{}, cancelled.Actions)
	})

	t.Run("an issued credit note unused", func(t *testing.T) {
		service := ready(t, db)

		note := issuedNote(t, service, freeNote(free("1")), 1)

		assert.Equal(t, unused, note.Actions)
	})

	t.Run("a credit note partly used by paying back", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)

		used, err := service.RecordCreditUse(t.Context(), note.ID, payingBack(part))

		require.NoError(t, err)
		blocked(t, service, note.ID, invoice.CancelBlockCreditUsed)
		assert.Equal(t, []invoice.Action{invoice.ActionUseCredit}, used.Actions)
		reversed, err := service.ReverseCreditUse(t.Context(), used.CreditUses[0].ID)
		require.NoError(t, err)
		assert.Equal(t, unused, reversed.Actions)
	})

	t.Run("a credit note used up", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)

		used, err := service.RecordCreditUse(t.Context(), note.ID, payingBack(gross))

		require.NoError(t, err)
		assert.Equal(t, []invoice.Action{}, used.Actions)
	})

	t.Run("credit used elsewhere, then a credit note", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("2"))
		pay(t, service, source.ID, part)
		free := issuedNote(t, service, freeNote(free("1")), 2)
		used, err := service.RecordCreditUse(t.Context(), free.ID, using(source.ID, part))
		require.NoError(t, err)

		blocked(t, service, source.ID, invoice.CancelBlockCredits)
		assert.Equal(t, []invoice.Action{invoice.ActionUseCredit}, used.Actions)
		issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "1")), 3)
		blocked(t, service, source.ID, invoice.CancelBlockCreditNotes)
		blocked(t, service, free.ID, invoice.CancelBlockCreditUsed)
		assert.Contains(t, get(t, service, source.ID).Actions, invoice.ActionCreateCreditNote)
		assert.NotContains(t, get(t, service, free.ID).Actions, invoice.ActionCreateCreditNote)
	})

	t.Run("a cancelled invoice", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("1"))

		cancelled := cancel(t, service, source.ID)

		assert.Nil(t, cancelled.CancelBlock)
		assert.Equal(t, []invoice.Action{}, cancelled.Actions)
	})

	t.Run("a cancelled credit note", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)

		cancelled := cancel(t, service, note.ID)

		assert.Equal(t, []invoice.Action{}, cancelled.Actions)
	})
}

func proposed(line invoice.InvoiceLine, proposal invoice.Proposal, returned bool) invoice.LineDraft {
	made := priced(noteLine(line, proposal.Quantity.String()), proposal.NetUnitPrice.String())
	made.Returned = returned
	return made
}

func assertProposed(t *testing.T, service *invoice.Service, source invoice.Invoice, quantity, price string,
	goodsBack bool,
) {
	t.Helper()
	found, err := service.Creditable(t.Context(), source.ID)
	require.NoError(t, err)
	require.NotNil(t, found.Lines[0].Proposal)
	proposal := *found.Lines[0].Proposal
	assert.Equal(t, quantity, proposal.Quantity.String())
	assert.Equal(t, price, proposal.NetUnitPrice.String())
	assert.Contains(t, get(t, service, source.ID).Actions, invoice.ActionCreateCreditNote)
	number := nextNormal(t, service)

	kept := create(t, service, noteOf(source, proposed(source.Lines[0], proposal, false)))
	twin := create(t, service, noteOf(source, proposed(source.Lines[0], proposal, false)))
	if goodsBack {
		returnedDraft := create(t, service, noteOf(source, proposed(source.Lines[0], proposal, true)))
		issued := issue(t, service, returnedDraft.ID, number)
		cancel(t, service, issued.ID)
		number++
	}
	issue(t, service, kept.ID, number)
	if _, err := service.Issue(t.Context(), twin.ID, normal(number+1), 1); err != nil {
		require.ErrorIs(t, err, apperr.ErrValidation)
	}
	assertNotOverCredited(t, service, source)
}

func assertNothingProposed(t *testing.T, service *invoice.Service, source invoice.Invoice) {
	t.Helper()
	found, err := service.Creditable(t.Context(), source.ID)
	require.NoError(t, err)
	assert.Nil(t, found.Lines[0].Proposal)
	assert.NotContains(t, get(t, service, source.ID).Actions, invoice.ActionCreateCreditNote)
}

func TestCreditProposal(t *testing.T) {
	db := testdb.New(t)
	sold := func(t *testing.T, quantity, price string) (*invoice.Service, invoice.Invoice) {
		t.Helper()
		service := ready(t, db)
		stocked := addStocked(t, db, "100")
		return service, billedInvoice(t, service, 1, priced(selling(stocked, quantity), price))
	}
	served := func(t *testing.T, quantity, price string) (*invoice.Service, invoice.Invoice) {
		t.Helper()
		service := ready(t, db)
		return service, billedInvoice(t, service, 1, priced(free(quantity), price))
	}
	credited := func(t *testing.T, service *invoice.Service, source invoice.Invoice, number int64,
		quantity, price string, returned bool,
	) {
		t.Helper()
		line := priced(noteLine(source.Lines[0], quantity), price)
		line.Returned = returned
		issuedNote(t, service, noteOf(source, line), number)
	}

	t.Run("as invoiced", func(t *testing.T) {
		service, source := sold(t, "10", "10")

		assertProposed(t, service, source, "10", "10.00", true)
	})

	t.Run("free goods", func(t *testing.T) {
		service, source := sold(t, "2", "0")

		assertProposed(t, service, source, "2", "0.00", true)
	})

	t.Run("a free service never credited", func(t *testing.T) {
		service, source := served(t, "1", "0")

		assertProposed(t, service, source, "1", "0.00", false)
		assertNothingProposed(t, service, source)
	})

	t.Run("everything credited with the goods still out", func(t *testing.T) {
		service, source := sold(t, "3", "10")
		credited(t, service, source, 2, "3", "10", false)

		assertProposed(t, service, source, "3", "0.00", true)
	})

	t.Run("goods all back with money left", func(t *testing.T) {
		service, source := sold(t, "10", "10")
		credited(t, service, source, 2, "10", "5", true)

		assertProposed(t, service, source, "1", "50.00", false)
		assertNothingProposed(t, service, source)
	})

	t.Run("goods all back of half a piece", func(t *testing.T) {
		service, source := sold(t, "0.5", "100")
		credited(t, service, source, 2, "0.5", "0", true)

		assertProposed(t, service, source, "1", "50.00", false)
	})

	t.Run("whole pieces at the invoiced price", func(t *testing.T) {
		service, source := sold(t, "10", "10")
		credited(t, service, source, 2, "8", "10", true)

		assertProposed(t, service, source, "2", "10.00", true)
	})

	t.Run("a fraction of a fractional quantity", func(t *testing.T) {
		service, source := served(t, "2.5", "10")
		credited(t, service, source, 2, "0.3", "10", false)

		assertProposed(t, service, source, "2.2", "10.00", false)
	})

	t.Run("a discount on one piece", func(t *testing.T) {
		service, source := served(t, "1", "100")
		credited(t, service, source, 2, "1", "20", false)

		assertProposed(t, service, source, "1", "80.00", false)
	})

	t.Run("the last of rounded pieces", func(t *testing.T) {
		service, source := sold(t, "3", "33.335")
		credited(t, service, source, 2, "1", "33.335", true)
		credited(t, service, source, 3, "1", "33.335", true)

		assertProposed(t, service, source, "1", "33.33", true)
	})

	t.Run("a price rounded to fill what is left", func(t *testing.T) {
		service, source := sold(t, "3", "10")
		credited(t, service, source, 2, "1", "5", false)

		assertProposed(t, service, source, "3", "8.3349", true)
		assertProposed(t, service, source, "3", "0.00", true)
	})

	t.Run("above the invoiced price after goods came back for free", func(t *testing.T) {
		service, source := sold(t, "10", "10")
		credited(t, service, source, 2, "8", "0", true)

		refused(t, service, noteOf(source, priced(noteLine(source.Lines[0], "2"), "50.0001")),
			field("body.lines[0].net_unit_price", apperr.FieldOutOfRange))
		assertProposed(t, service, source, "2", "50.00", true)
	})

	t.Run("nothing left of a service", func(t *testing.T) {
		service, source := served(t, "1", "10")
		credited(t, service, source, 2, "1", "10", false)

		assertNothingProposed(t, service, source)
	})

	t.Run("nothing left of goods", func(t *testing.T) {
		service, source := sold(t, "1", "10")
		credited(t, service, source, 2, "1", "10", true)

		assertNothingProposed(t, service, source)
	})
}
