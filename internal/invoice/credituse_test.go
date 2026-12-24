package invoice_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func using(invoiceID int64, cents amount.Money) invoice.CreditUseDraft {
	return invoice.CreditUseDraft{InvoiceID: &invoiceID, Date: today, AmountCents: cents}
}

func payingBack(cents amount.Money) invoice.CreditUseDraft {
	return invoice.CreditUseDraft{
		Date: today, AmountCents: cents, Method: new(invoice.PaidBackMethod(invoice.MethodCash)),
	}
}

func assertBalanced(t *testing.T, found invoice.CustomerBalance) {
	t.Helper()
	assert.Equal(t, found.InvoicedCents, found.PaidCents+found.OwedCents-found.CreditCents)
}

func TestRecordCreditUse(t *testing.T) {
	db := testdb.New(t)

	t.Run("pays another invoice and pays money back", func(t *testing.T) {
		service := ready(t, db)
		other := billedInvoice(t, service, 1, free("1"))
		note := issuedNote(t, service, freeNote(free("2")), 2)
		asked := using(other.ID, part)
		asked.Note = "  offset  "

		used, err := service.RecordCreditUse(t.Context(), note.ID, asked)
		require.NoError(t, err)
		back, err := service.RecordCreditUse(t.Context(), note.ID, payingBack(part))
		require.NoError(t, err)
		balance, err := service.CustomerBalance(t.Context(), 1)
		require.NoError(t, err)

		assert.Equal(t, part-2*gross, used.OwedCents)
		assertMoney(t, back, invoice.PaymentStatusCreditLeft, 0, 2*part-2*gross)
		assert.Equal(t, 2*part, back.CreditedCents)
		require.Len(t, back.CreditUses, 2)
		assert.Equal(t, invoice.PaidBackMethod(invoice.MethodCash), *back.CreditUses[0].Method)
		assert.Nil(t, back.CreditUses[0].InvoiceID)
		assert.Nil(t, back.CreditUses[0].InvoiceNumber)
		assert.Equal(t, "offset", back.CreditUses[1].Note)
		assertMoney(t, get(t, service, other.ID), invoice.PaymentStatusPartlyPaid, 0, rest)
		assert.Equal(t, invoice.CustomerBalance{
			InvoicedCents: -gross, PaidCents: -part, OwedCents: rest, CreditCents: 2*gross - 2*part,
		}, balance)
		assertBalanced(t, balance)
	})

	t.Run("balance over payments and both kinds of use", func(t *testing.T) {
		service := ready(t, db)
		source := billedInvoice(t, service, 1, free("10"))
		pay(t, service, source.ID, tenGross-part)
		note := issuedNote(t, service, noteOf(source, noteLine(source.Lines[0], "5")), 2)
		_, err := service.RecordCreditUse(t.Context(), note.ID, payingBack(gross))
		require.NoError(t, err)
		billedInvoice(t, service, 3, free("1"))

		balance, err := service.CustomerBalance(t.Context(), 1)

		require.NoError(t, err)
		assert.Equal(t, gross, balance.OwedCents)
		assert.Equal(t, tenGross-part-gross, balance.PaidCents)
		assertBalanced(t, balance)
	})

	t.Run("more than the credit left", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)

		_, err := service.RecordCreditUse(t.Context(), note.ID, payingBack(gross+1))

		assertFields(t, err, field("body.amount_cents", apperr.FieldMoreThanRemaining))
	})

	t.Run("more than owed on the invoice", func(t *testing.T) {
		service := ready(t, db)
		other := billedInvoice(t, service, 1, free("1"))
		note := issuedNote(t, service, freeNote(free("2")), 2)

		_, err := service.RecordCreditUse(t.Context(), note.ID, using(other.ID, gross+1))

		assertFields(t, err, field("body.amount_cents", apperr.FieldMoreThanRemaining))
	})

	t.Run("an invoice of another customer", func(t *testing.T) {
		service := ready(t, db)
		other := addCustomer(t, db, "Zeta Example")
		details := buyer()
		details.Name, details.VATNumber, details.Address = "Zeta Example", "", address("FR")
		_, err := customers(db).Update(t.Context(), other, details, 1)
		require.NoError(t, err)
		made := draft(free("1"))
		made.CustomerID = other
		foreign := issue(t, service, create(t, service, made).ID, 1)
		note := issuedNote(t, service, freeNote(free("1")), 2)

		_, err = service.RecordCreditUse(t.Context(), note.ID, using(foreign.ID, part))

		assertFields(t, err, field("body.invoice_id", apperr.FieldInvalid))
	})

	t.Run("a draft as target", func(t *testing.T) {
		service := ready(t, db)
		made := create(t, service, draft(free("1")))
		note := issuedNote(t, service, freeNote(free("1")), 1)

		_, err := service.RecordCreditUse(t.Context(), note.ID, using(made.ID, part))

		assertFields(t, err, field("body.invoice_id", apperr.FieldInvalid))
	})

	t.Run("a cancelled target", func(t *testing.T) {
		service := ready(t, db)
		other := billedInvoice(t, service, 1, free("1"))
		cancel(t, service, other.ID)
		note := issuedNote(t, service, freeNote(free("1")), 2)

		_, err := service.RecordCreditUse(t.Context(), note.ID, using(other.ID, part))

		assertFields(t, err, field("body.invoice_id", apperr.FieldInvalid))
	})

	t.Run("a credit note as target", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)

		_, err := service.RecordCreditUse(t.Context(), note.ID, using(note.ID, part))

		assertFields(t, err, field("body.invoice_id", apperr.FieldInvalid))
	})

	t.Run("an unknown target", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)

		_, err := service.RecordCreditUse(t.Context(), note.ID, using(unknownID, part))

		assertFields(t, err, field("body.invoice_id", apperr.FieldInvalid))
	})

	t.Run("a method with an invoice", func(t *testing.T) {
		service := ready(t, db)
		other := billedInvoice(t, service, 1, free("1"))
		note := issuedNote(t, service, freeNote(free("1")), 2)
		asked := payingBack(part)
		asked.InvoiceID = &other.ID

		_, err := service.RecordCreditUse(t.Context(), note.ID, asked)

		assertFields(t, err, field("body.method", apperr.FieldInvalid))
	})

	t.Run("neither method nor invoice", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)
		asked := payingBack(part)
		asked.Method = nil

		_, err := service.RecordCreditUse(t.Context(), note.ID, asked)

		assertFields(t, err, field("body.method", apperr.FieldRequired))
	})

	t.Run("a date after today", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)
		asked := payingBack(part)
		asked.Date = tomorrow

		_, err := service.RecordCreditUse(t.Context(), note.ID, asked)

		assertFields(t, err, field("body.date", apperr.FieldOutOfRange))
	})

	t.Run("a date before the credit note", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)
		asked := payingBack(part)
		asked.Date = beforeDate

		_, err := service.RecordCreditUse(t.Context(), note.ID, asked)

		assertFields(t, err, field("body.date", apperr.FieldOutOfRange))
	})

	t.Run("not a date", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)
		asked := payingBack(part)
		asked.Date = "2026-02-30"

		_, err := service.RecordCreditUse(t.Context(), note.ID, asked)

		assertFields(t, err, field("body.date", apperr.FieldInvalid))
	})

	t.Run("a draft credit note", func(t *testing.T) {
		service := ready(t, db)
		note := create(t, service, freeNote(free("1")))

		_, err := service.RecordCreditUse(t.Context(), note.ID, payingBack(part))

		require.ErrorIs(t, err, apperr.ErrInvoiceNotIssued)
	})

	t.Run("an invoice", func(t *testing.T) {
		service := ready(t, db)
		made := billedInvoice(t, service, 1, free("1"))

		_, err := service.RecordCreditUse(t.Context(), made.ID, payingBack(part))

		require.ErrorIs(t, err, apperr.ErrNotACreditNote)
	})

	t.Run("an unknown credit note", func(t *testing.T) {
		_, err := ready(t, db).RecordCreditUse(t.Context(), unknownID, payingBack(part))

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("a payment on a credit note", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)

		_, err := service.RecordPayment(t.Context(), note.ID, paying(part))

		require.ErrorIs(t, err, apperr.ErrNotAnInvoice)
	})

	t.Run("a use and a payment on one invoice at the same time", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		other := billedInvoice(t, service, 1, free("1"))
		note := issuedNote(t, service, freeNote(free("1")), 2)

		failures := together(
			func() error {
				_, err := service.RecordCreditUse(t.Context(), note.ID, using(other.ID, gross))
				return err
			},
			func() error { _, err := service.RecordPayment(t.Context(), other.ID, paying(gross)); return err },
		)

		require.NoError(t, failures[1])
		assertFields(t, failures[0], field("body.amount_cents", apperr.FieldMoreThanRemaining))
		assert.Zero(t, get(t, service, other.ID).OwedCents)
	})

	t.Run("a use and a cancellation at the same time", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)

		failures := together(
			func() error { _, err := service.RecordCreditUse(t.Context(), note.ID, payingBack(part)); return err },
			func() error { _, err := service.Cancel(t.Context(), note.ID, "no", 2); return err },
		)

		require.NoError(t, failures[1])
		found := get(t, service, note.ID)
		if found.Status == invoice.StatusCancelled {
			require.ErrorIs(t, failures[0], apperr.ErrInvoiceNotIssued)
			assert.Empty(t, found.CreditUses)
			return
		}
		require.ErrorIs(t, failures[0], apperr.ErrCreditUsed)
		assert.Len(t, found.CreditUses, 1)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).RecordCreditUse(t.Context(), 1, payingBack(part))

		require.Error(t, err)
	})
}

func TestReverseCreditUse(t *testing.T) {
	db := testdb.New(t)

	t.Run("brings the credit back, once", func(t *testing.T) {
		service := ready(t, db)
		other := billedInvoice(t, service, 1, free("1"))
		note := issuedNote(t, service, freeNote(free("1")), 2)
		used, err := service.RecordCreditUse(t.Context(), note.ID, using(other.ID, part))
		require.NoError(t, err)

		first, err := service.ReverseCreditUse(t.Context(), used.CreditUses[0].ID)
		require.NoError(t, err)
		second, err := service.ReverseCreditUse(t.Context(), used.CreditUses[0].ID)

		require.NoError(t, err)
		assert.Equal(t, first, second)
		assert.Equal(t, note.ID, first.ID)
		assert.Equal(t, -gross, first.OwedCents)
		assert.NotNil(t, first.CreditUses[0].ReversedAt)
		assert.Equal(t, gross, get(t, service, other.ID).OwedCents)
	})

	t.Run("money paid back", func(t *testing.T) {
		service := ready(t, db)
		note := issuedNote(t, service, freeNote(free("1")), 1)
		used, err := service.RecordCreditUse(t.Context(), note.ID, payingBack(gross))
		require.NoError(t, err)

		found, err := service.ReverseCreditUse(t.Context(), used.CreditUses[0].ID)

		require.NoError(t, err)
		assert.Equal(t, -gross, found.OwedCents)
		assert.Equal(t, invoice.StatusCancelled, cancel(t, service, note.ID).Status)
	})

	t.Run("an unknown use", func(t *testing.T) {
		_, err := ready(t, db).ReverseCreditUse(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).ReverseCreditUse(t.Context(), 1)

		require.Error(t, err)
	})
}
