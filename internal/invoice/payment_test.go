package invoice_test

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/paymentterm"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	gross       = amount.Money(244)
	part        = amount.Money(100)
	rest        = amount.Money(144)
	yesterday   = "2026-03-09"
	holdPayment = `WITH held AS (SELECT id FROM invoices FOR UPDATE)
		INSERT INTO payments (invoice_id, paid_on, amount_cents, method)
		SELECT id, DATE '2026-03-10', 244, 'cash' FROM held`
	holdCancel    = "UPDATE invoices SET cancelled_at = now()"
	countPayments = "SELECT count(*) FROM payments"
)

func paying(cents amount.Money) invoice.PaymentDraft {
	return invoice.PaymentDraft{Date: today, AmountCents: cents, Method: invoice.MethodBankTransfer}
}

func issued(t *testing.T, service *invoice.Service, number int64) invoice.Invoice {
	t.Helper()
	return issue(t, service, create(t, service, draft(free("1"))).ID, number)
}

func pay(t *testing.T, service *invoice.Service, id int64, cents amount.Money) invoice.Invoice {
	t.Helper()
	paid, err := service.RecordPayment(t.Context(), id, paying(cents))
	require.NoError(t, err)
	return paid
}

func on(t *testing.T, db *sqlx.DB, day string) *invoice.Service {
	t.Helper()
	at, err := time.Parse(time.DateOnly, day)
	require.NoError(t, err)
	clock := func() time.Time { return at.Add(12 * time.Hour) }
	config := settings.NewService(db)
	return invoice.NewService(db, customers(db), paymentterm.NewService(db), stock.NewService(db, config, clock))
}

func assertMoney(t *testing.T, found invoice.Invoice, status invoice.PaymentStatus, paid, owed amount.Money) {
	t.Helper()
	require.NotNil(t, found.PaymentStatus)
	assert.Equal(t, status, *found.PaymentStatus)
	assert.Equal(t, paid, found.PaidCents)
	assert.Equal(t, owed, found.OwedCents)
}

func assertNoMoney(t *testing.T, found invoice.Invoice) {
	t.Helper()
	assert.Nil(t, found.PaymentStatus)
	assert.Zero(t, found.PaidCents)
	assert.Zero(t, found.OwedCents)
}

func payments(t *testing.T, db *sqlx.DB) int {
	t.Helper()
	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, countPayments))
	return count
}

func holdTx(t *testing.T, db *sqlx.DB, statement string) *sqlx.Tx {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), statement)
	require.NoError(t, err)
	return tx
}

func TestRecordPayment(t *testing.T) {
	db := testdb.New(t)

	t.Run("two partial payments add up to paid", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		assertMoney(t, made, invoice.PaymentStatusUnpaid, 0, gross)

		first := pay(t, service, made.ID, part)
		second := pay(t, service, made.ID, rest)

		assertMoney(t, first, invoice.PaymentStatusPartlyPaid, part, rest)
		assertMoney(t, second, invoice.PaymentStatusPaid, gross, 0)
		assert.Equal(t, made.Version, second.Version)
		require.Len(t, second.Payments, 2)
		assert.Equal(t, today, second.Payments[0].Date)
		assert.Equal(t, rest, second.Payments[0].AmountCents)
		assert.Equal(t, invoice.MethodBankTransfer, second.Payments[0].Method)
		assert.WithinDuration(t, time.Now(), second.Payments[0].RecordedAt, time.Minute)
		assert.Equal(t, time.UTC, second.Payments[0].RecordedAt.Location())
		assert.Nil(t, second.Payments[0].ReversedAt)
	})

	t.Run("by bank receipt", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		asked := paying(part)
		asked.Method = invoice.MethodBankReceipt

		found, err := service.RecordPayment(t.Context(), made.ID, asked)

		require.NoError(t, err)
		require.Len(t, found.Payments, 1)
		assert.Equal(t, invoice.MethodBankReceipt, found.Payments[0].Method)
	})

	t.Run("newest date first then newest id", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		older := paying(1)
		older.Date = "2026-01-01"

		pay(t, service, made.ID, 2)
		_, err := service.RecordPayment(t.Context(), made.ID, older)
		require.NoError(t, err)
		found := pay(t, service, made.ID, 3)

		require.Len(t, found.Payments, 3)
		assert.Equal(t, amount.Money(3), found.Payments[0].AmountCents)
		assert.Equal(t, amount.Money(2), found.Payments[1].AmountCents)
		assert.Equal(t, amount.Money(1), found.Payments[2].AmountCents)
	})

	t.Run("trims the note and takes a date before the invoice", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		asked := paying(part)
		asked.Date, asked.Note = "2000-01-01", "  first half  "

		found, err := service.RecordPayment(t.Context(), made.ID, asked)

		require.NoError(t, err)
		assert.Equal(t, "2000-01-01", found.Payments[0].Date)
		assert.Equal(t, "first half", found.Payments[0].Note)
	})

	t.Run("more than the amount owed", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		pay(t, service, made.ID, part)

		_, err := service.RecordPayment(t.Context(), made.ID, paying(rest+1))

		assertFields(t, err, field("body.amount_cents", apperr.FieldMoreThanRemaining))
		assert.Equal(t, 1, payments(t, db))
	})

	t.Run("two at the same time beyond the amount owed", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		made := issued(t, service, 1)
		call := func() error { _, err := service.RecordPayment(t.Context(), made.ID, paying(rest)); return err }

		failures := together(call, call)

		require.NoError(t, failures[1])
		assertFields(t, failures[0], field("body.amount_cents", apperr.FieldMoreThanRemaining))
		assert.Equal(t, 1, payments(t, db))
	})

	t.Run("waits for another payment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		made := issued(t, service, 1)
		holder := holdTx(t, db, holdPayment)
		done := make(chan error, 1)
		go func() {
			_, err := service.RecordPayment(t.Context(), made.ID, paying(part))
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.amount_cents", apperr.FieldMoreThanRemaining))
	})

	t.Run("a date after today", func(t *testing.T) {
		service := ready(t, db)
		asked := paying(gross + 1)
		asked.Date = tomorrow

		_, err := service.RecordPayment(t.Context(), issued(t, service, 1).ID, asked)

		assertFields(t, err, field("body.date", apperr.FieldOutOfRange),
			field("body.amount_cents", apperr.FieldMoreThanRemaining))
	})

	t.Run("a date before 2000", func(t *testing.T) {
		service := ready(t, db)
		asked := paying(part)
		asked.Date = "1999-12-31"

		_, err := service.RecordPayment(t.Context(), issued(t, service, 1).ID, asked)

		assertFields(t, err, field("body.date", apperr.FieldOutOfRange))
	})

	t.Run("not a date", func(t *testing.T) {
		service := ready(t, db)
		asked := paying(part)
		asked.Date = "2026-02-30"

		_, err := service.RecordPayment(t.Context(), issued(t, service, 1).ID, asked)

		assertFields(t, err, field("body.date", apperr.FieldInvalid))
	})

	t.Run("a draft", func(t *testing.T) {
		service := ready(t, db)

		_, err := service.RecordPayment(t.Context(), create(t, service, draft(free("1"))).ID, paying(part))

		require.ErrorIs(t, err, apperr.ErrInvoiceNotIssued)
	})

	t.Run("a cancelled invoice", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		cancel(t, service, made.ID)

		_, err := service.RecordPayment(t.Context(), made.ID, paying(part))

		require.ErrorIs(t, err, apperr.ErrInvoiceNotIssued)
	})

	t.Run("an unknown invoice", func(t *testing.T) {
		_, err := ready(t, db).RecordPayment(t.Context(), unknownID, paying(part))

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).RecordPayment(t.Context(), 1, paying(part))

		require.Error(t, err)
	})
}

func TestReversePayment(t *testing.T) {
	db := testdb.New(t)

	t.Run("brings the amount owed back and keeps the payment", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		paid := pay(t, service, made.ID, gross)

		found, err := service.ReversePayment(t.Context(), paid.Payments[0].ID)

		require.NoError(t, err)
		assertMoney(t, found, invoice.PaymentStatusUnpaid, 0, gross)
		assert.Equal(t, made.Version, found.Version)
		require.Len(t, found.Payments, 1)
		require.NotNil(t, found.Payments[0].ReversedAt)
		assert.Equal(t, time.UTC, found.Payments[0].ReversedAt.Location())
	})

	t.Run("twice changes nothing", func(t *testing.T) {
		service := ready(t, db)
		paid := pay(t, service, issued(t, service, 1).ID, part)
		first, err := service.ReversePayment(t.Context(), paid.Payments[0].ID)
		require.NoError(t, err)

		second, err := service.ReversePayment(t.Context(), paid.Payments[0].ID)

		require.NoError(t, err)
		assert.Equal(t, first, second)
	})

	t.Run("then paying again", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		paid := pay(t, service, made.ID, gross)
		_, err := service.ReversePayment(t.Context(), paid.Payments[0].ID)
		require.NoError(t, err)

		found := pay(t, service, made.ID, gross)

		assertMoney(t, found, invoice.PaymentStatusPaid, gross, 0)
		assert.Len(t, found.Payments, 2)
	})

	t.Run("an unknown payment", func(t *testing.T) {
		_, err := ready(t, db).ReversePayment(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).ReversePayment(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestCancelPaid(t *testing.T) {
	db := testdb.New(t)

	t.Run("refused with a payment, accepted once reversed", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		paid := pay(t, service, made.ID, part)

		_, err := service.Cancel(t.Context(), made.ID, "no", 2)
		require.ErrorIs(t, err, apperr.ErrInvoiceHasPayments)
		_, err = service.ReversePayment(t.Context(), paid.Payments[0].ID)
		require.NoError(t, err)
		cancelled := cancel(t, service, made.ID)

		assert.Equal(t, invoice.StatusCancelled, cancelled.Status)
		assertNoMoney(t, cancelled)
		assert.Len(t, cancelled.Payments, 1)
	})

	t.Run("cancelling waits for a payment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		made := issued(t, service, 1)
		holder := holdTx(t, db, holdPayment)
		done := make(chan error, 1)
		go func() {
			_, err := service.Cancel(t.Context(), made.ID, "no", 2)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrInvoiceHasPayments)
	})

	t.Run("paying waits for a cancellation", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		made := issued(t, service, 1)
		holder := holdTx(t, db, holdCancel)
		done := make(chan error, 1)
		go func() {
			_, err := service.RecordPayment(t.Context(), made.ID, paying(part))
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrInvoiceNotIssued)
		assert.Zero(t, payments(t, db))
	})

	t.Run("cancelling and paying at the same time", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		made := issued(t, service, 1)

		failures := together(
			func() error { _, err := service.Cancel(t.Context(), made.ID, "no", 2); return err },
			func() error { _, err := service.RecordPayment(t.Context(), made.ID, paying(part)); return err },
		)

		require.NoError(t, failures[1])
		found, err := service.Get(t.Context(), made.ID)
		require.NoError(t, err)
		if found.Status == invoice.StatusCancelled {
			require.ErrorIs(t, failures[0], apperr.ErrInvoiceNotIssued)
			assert.Empty(t, found.Payments)
			return
		}
		require.ErrorIs(t, failures[0], apperr.ErrInvoiceHasPayments)
		assert.Len(t, found.Payments, 1)
	})
}

func TestPaymentStatus(t *testing.T) {
	db := testdb.New(t)
	const dayAfter = "2026-04-10"

	read := func(t *testing.T, day string, id int64) invoice.Invoice {
		t.Helper()
		found, err := on(t, db, day).Get(t.Context(), id)
		require.NoError(t, err)
		return found
	}

	t.Run("unpaid", func(t *testing.T) {
		made := issued(t, ready(t, db), 1)

		assertMoney(t, read(t, dueDay, made.ID), invoice.PaymentStatusUnpaid, 0, gross)
		assertMoney(t, read(t, dayAfter, made.ID), invoice.PaymentStatusOverdue, 0, gross)
	})

	t.Run("partly paid", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		pay(t, service, made.ID, part)

		assertMoney(t, read(t, dueDay, made.ID), invoice.PaymentStatusPartlyPaid, part, rest)
		assertMoney(t, read(t, dayAfter, made.ID), invoice.PaymentStatusOverdue, part, rest)
	})

	t.Run("paid", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		pay(t, service, made.ID, gross)

		assertMoney(t, read(t, dueDay, made.ID), invoice.PaymentStatusPaid, gross, 0)
		assertMoney(t, read(t, dayAfter, made.ID), invoice.PaymentStatusPaid, gross, 0)
	})

	t.Run("a zero total", func(t *testing.T) {
		service := ready(t, db)
		line := free("1")
		line.NetUnitPrice = "0"
		made := issue(t, service, create(t, service, draft(line)).ID, 1)

		assertMoney(t, read(t, dueDay, made.ID), invoice.PaymentStatusPaid, 0, 0)
		assertMoney(t, read(t, dayAfter, made.ID), invoice.PaymentStatusPaid, 0, 0)
	})

	t.Run("a draft", func(t *testing.T) {
		made := create(t, ready(t, db), draft(free("1")))

		assertNoMoney(t, read(t, dayAfter, made.ID))
		assert.Equal(t, []invoice.Payment{}, made.Payments)
	})

	t.Run("a cancelled invoice", func(t *testing.T) {
		service := ready(t, db)
		made := issued(t, service, 1)
		cancel(t, service, made.ID)

		assertNoMoney(t, read(t, dayAfter, made.ID))
	})
}

func seedPaid(t *testing.T, db *sqlx.DB) *invoice.Service {
	t.Helper()
	service := ready(t, db)
	issued(t, service, 1)
	partly := issued(t, service, 2)
	paid := issued(t, service, 3)
	late := draft(free("1"))
	late.Date, late.DueDate = "2026-02-01", new(yesterday)
	issue(t, service, create(t, service, late).ID, 4)
	create(t, service, draft(free("1")))
	cancel(t, service, issued(t, service, 5).ID)
	pay(t, service, partly.ID, part)
	pay(t, service, paid.ID, gross)
	return service
}

func TestListByPaymentStatus(t *testing.T) {
	db := testdb.New(t)
	service := seedPaid(t, db)
	asked := func(status invoice.PaymentStatus) invoice.Filter {
		made := filter()
		made.PaymentStatus = status
		return made
	}

	t.Run("all", func(t *testing.T) {
		assertListed(t, service, asked(invoice.PaymentStatusAll), 6, 6, 5, 3, 2, 1, 4)
	})

	t.Run("unpaid", func(t *testing.T) {
		assertListed(t, service, asked(invoice.PaymentStatusUnpaid), 1, 1)
	})

	t.Run("partly paid", func(t *testing.T) {
		assertListed(t, service, asked(invoice.PaymentStatusPartlyPaid), 1, 2)
	})

	t.Run("paid", func(t *testing.T) {
		assertListed(t, service, asked(invoice.PaymentStatusPaid), 1, 3)
	})

	t.Run("overdue", func(t *testing.T) {
		assertListed(t, service, asked(invoice.PaymentStatusOverdue), 1, 4)
	})

	t.Run("owed", func(t *testing.T) {
		assertListed(t, service, asked(invoice.PaymentStatusOwed), 3, 2, 1, 4)
	})

	t.Run("summaries carry the amount owed and the status", func(t *testing.T) {
		page, err := service.List(t.Context(), filter())

		require.NoError(t, err)
		require.Len(t, page.Items, 6)
		assert.Equal(t, rest, page.Items[3].OwedCents)
		assert.Equal(t, invoice.PaymentStatusPartlyPaid, *page.Items[3].PaymentStatus)
		assert.Zero(t, page.Items[1].OwedCents)
		assert.Nil(t, page.Items[1].PaymentStatus)
		assert.Nil(t, page.Items[0].PaymentStatus)
	})
}

func TestCustomerBalance(t *testing.T) {
	db := testdb.New(t)

	t.Run("sums issued invoices that are not cancelled", func(t *testing.T) {
		service := seedPaid(t, db)
		other := addCustomer(t, db, "Zeta Example")

		found, err := service.CustomerBalance(t.Context(), 1)
		require.NoError(t, err)
		empty, err := service.CustomerBalance(t.Context(), other)

		require.NoError(t, err)
		assert.Equal(t, invoice.CustomerBalance{
			InvoicedCents: 4 * gross, PaidCents: gross + part, OwedCents: 2*gross + rest, OverdueCents: gross,
		}, found)
		assert.Equal(t, invoice.CustomerBalance{}, empty)
	})

	t.Run("an unknown customer", func(t *testing.T) {
		_, err := ready(t, db).CustomerBalance(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).CustomerBalance(t.Context(), 1)

		require.Error(t, err)
	})
}

func TestListSums(t *testing.T) {
	db := testdb.New(t)
	sums := func(t *testing.T, service *invoice.Service, asked invoice.Filter) (amount.Money, amount.Money) {
		t.Helper()
		page, err := service.List(t.Context(), asked)
		require.NoError(t, err)
		return page.GrossCents, page.OwedCents
	}

	t.Run("gross of issued and owed, without drafts and cancelled", func(t *testing.T) {
		billed, owed := sums(t, seedPaid(t, db), filter())

		assert.Equal(t, 4*gross, billed)
		assert.Equal(t, 2*gross+rest, owed)
	})

	t.Run("a credit note lowers the gross, its open credit not the owed amount", func(t *testing.T) {
		service := seedPaid(t, db)
		issuedNote(t, service, freeNote(free("1")), 6)

		billed, owed := sums(t, service, filter())

		assert.Equal(t, 3*gross, billed)
		assert.Equal(t, 2*gross+rest, owed)
	})

	t.Run("over every page of the filtered rows", func(t *testing.T) {
		asked := filter()
		asked.Paging.PageSize = 1

		billed, owed := sums(t, seedPaid(t, db), asked)

		assert.Equal(t, 4*gross, billed)
		assert.Equal(t, 2*gross+rest, owed)
	})

	t.Run("drafts only", func(t *testing.T) {
		asked := filter()
		asked.Status = invoice.StatusDraft

		billed, owed := sums(t, seedPaid(t, db), asked)

		assert.Zero(t, billed)
		assert.Zero(t, owed)
	})

	t.Run("paid only", func(t *testing.T) {
		asked := filter()
		asked.PaymentStatus = invoice.PaymentStatusPaid

		billed, owed := sums(t, seedPaid(t, db), asked)

		assert.Equal(t, gross, billed)
		assert.Zero(t, owed)
	})

	t.Run("overdue grows when more invoices pass their due date", func(t *testing.T) {
		asked := filter()
		asked.PaymentStatus = invoice.PaymentStatusOverdue
		seedPaid(t, db)

		_, owed := sums(t, on(t, db, "2026-04-10"), asked)

		assert.Equal(t, 2*gross+rest, owed)
	})

	t.Run("nothing to sum", func(t *testing.T) {
		billed, owed := sums(t, ready(t, db), filter())

		assert.Zero(t, billed)
		assert.Zero(t, owed)
	})
}

func TestPaymentsAreFinal(t *testing.T) {
	db := testdb.New(t)
	service := ready(t, db)
	paid := pay(t, service, issued(t, service, 1).ID, part)
	refused := func(t *testing.T, statement string) {
		t.Helper()
		_, err := db.ExecContext(t.Context(), statement)
		require.ErrorContains(t, err, "payments can only be reversed once")
	}

	t.Run("no change of the amount", func(t *testing.T) {
		refused(t, "UPDATE payments SET amount_cents = 1")
	})

	t.Run("no change of the amount while reversing", func(t *testing.T) {
		refused(t, "UPDATE payments SET amount_cents = 1, reversed_at = now()")
	})

	t.Run("no delete", func(t *testing.T) {
		refused(t, "DELETE FROM payments")
	})

	t.Run("reversed only once", func(t *testing.T) {
		_, err := service.ReversePayment(t.Context(), paid.Payments[0].ID)
		require.NoError(t, err)

		refused(t, "UPDATE payments SET reversed_at = now()")
		refused(t, "UPDATE payments SET reversed_at = NULL")
	})
}
