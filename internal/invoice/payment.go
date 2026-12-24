package invoice

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
)

const (
	amountLocation = "body.amount_cents"

	selectBalance  = `SELECT paid_cents, owed_cents, credited_cents FROM invoice_balances WHERE invoice_id = :id`
	selectPayments = `SELECT p.id, to_char(p.paid_on, 'YYYY-MM-DD') AS paid_on, p.amount_cents, p.method, p.note,
			p.recorded_at, p.reversed_at
		FROM payments AS p WHERE p.invoice_id = :id
		ORDER BY p.paid_on DESC, p.id DESC`
	insertPayment = `INSERT INTO payments (invoice_id, paid_on, amount_cents, method, note)
		VALUES (:invoice_id, :paid_on, :amount_cents, :method, :note)`
	selectPaymentInvoice = `SELECT invoice_id FROM payments WHERE id = :id`
	reversePayment       = `UPDATE payments SET reversed_at = clock_timestamp()
		WHERE id = :id AND reversed_at IS NULL`
	selectCustomerBalance = `SELECT CAST(coalesce(sum(i.gross_cents), 0) AS bigint) AS invoiced_cents,
			CAST(coalesce(sum(b.paid_cents), 0) - (
				SELECT coalesce(sum(u.amount_cents), 0) FROM invoices AS n
				JOIN credit_uses AS u ON u.credit_note_id = n.id
				WHERE n.customer_id = :customer_id AND u.invoice_id IS NULL AND u.reversed_at IS NULL
			) AS bigint) AS paid_cents,
			CAST(coalesce(sum(b.owed_cents) FILTER (WHERE i.kind = 'invoice'), 0) AS bigint) AS owed_cents,
			CAST(-coalesce(sum(b.owed_cents) FILTER (WHERE i.kind = 'credit_note'), 0) AS bigint) AS credit_cents,
			CAST(coalesce(sum(b.owed_cents) FILTER (WHERE ` + paymentStatusColumn + ` = 'overdue'), 0) AS bigint)
				AS overdue_cents
		FROM invoices AS i
		JOIN invoice_balances AS b ON b.invoice_id = i.id
		WHERE i.customer_id = :customer_id`
)

type PaymentStatus string

const (
	PaymentStatusAll        PaymentStatus = "all"
	PaymentStatusCreditLeft PaymentStatus = "credit_left"
	PaymentStatusOverdue    PaymentStatus = "overdue"
	PaymentStatusOwed       PaymentStatus = "owed"
	PaymentStatusPaid       PaymentStatus = "paid"
	PaymentStatusPartlyPaid PaymentStatus = "partly_paid"
	PaymentStatusUnpaid     PaymentStatus = "unpaid"
)

func (PaymentStatus) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{
		Type:     huma.TypeString,
		Nullable: true,
		Enum: []any{
			string(PaymentStatusOverdue), string(PaymentStatusPaid), string(PaymentStatusPartlyPaid),
			string(PaymentStatusUnpaid), string(PaymentStatusCreditLeft), nil,
		},
	}
}

type PaymentMethod string

const (
	MethodBankTransfer PaymentMethod = "bank_transfer"
	MethodBankReceipt  PaymentMethod = "bank_receipt"
	MethodCard         PaymentMethod = "card"
	MethodCash         PaymentMethod = "cash"
	MethodCheck        PaymentMethod = "check"
	MethodOther        PaymentMethod = "other"
)

func (PaymentMethod) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{
		Type: huma.TypeString,
		Enum: []any{
			string(MethodBankTransfer), string(MethodBankReceipt), string(MethodCard), string(MethodCash),
			string(MethodCheck), string(MethodOther),
		},
	}
}

type Payment struct {
	ID          int64         `json:"id" db:"id"`
	Date        string        `json:"date" db:"paid_on" format:"date"`
	AmountCents amount.Money  `json:"amount_cents" db:"amount_cents"`
	Method      PaymentMethod `json:"method" db:"method"`
	Note        string        `json:"note" db:"note"`
	RecordedAt  time.Time     `json:"recorded_at" db:"recorded_at"`
	ReversedAt  *time.Time    `json:"reversed_at" db:"reversed_at"`
}

type PaymentDraft struct {
	Date        string        `db:"paid_on"`
	AmountCents amount.Money  `db:"amount_cents"`
	Method      PaymentMethod `db:"method"`
	Note        string        `db:"note"`
}

type CustomerBalance struct {
	InvoicedCents amount.Money `json:"invoiced_cents" db:"invoiced_cents"`
	PaidCents     amount.Money `json:"paid_cents" db:"paid_cents"`
	OwedCents     amount.Money `json:"owed_cents" db:"owed_cents"`
	OverdueCents  amount.Money `json:"overdue_cents" db:"overdue_cents"`
	CreditCents   amount.Money `json:"credit_cents" db:"credit_cents" minimum:"0"`
}

type newPayment struct {
	PaymentDraft

	InvoiceID int64 `db:"invoice_id"`
}

type balance struct {
	PaidCents     amount.Money `db:"paid_cents"`
	OwedCents     amount.Money `db:"owed_cents"`
	CreditedCents amount.Money `db:"credited_cents"`
}

type balanceQuery struct {
	CustomerID int64  `db:"customer_id"`
	Today      string `db:"today"`
}

func (s *Service) RecordPayment(ctx context.Context, invoiceID int64, draft PaymentDraft) (Invoice, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "begin payment transaction")
	}
	draft.Note = strings.TrimSpace(draft.Note)
	if err := s.recordPayment(ctx, tx, newPayment{PaymentDraft: draft, InvoiceID: invoiceID}); err != nil {
		return Invoice{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back payment transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, apperr.Wrap(err, "commit payment transaction")
	}
	return s.Get(ctx, invoiceID)
}

func (s *Service) ReversePayment(ctx context.Context, id int64) (Invoice, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "begin payment transaction")
	}
	invoiceID, err := reverse(ctx, tx, id)
	if err != nil {
		return Invoice{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back payment transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, apperr.Wrap(err, "commit payment transaction")
	}
	return s.Get(ctx, invoiceID)
}

func (s *Service) CustomerBalance(ctx context.Context, customerID int64) (CustomerBalance, error) {
	if _, err := customer.Read(ctx, s.db, customerID); err != nil {
		return CustomerBalance{}, err
	}
	today, err := s.today()
	if err != nil {
		return CustomerBalance{}, err
	}
	query, args, err := s.db.BindNamed(selectCustomerBalance, balanceQuery{CustomerID: customerID, Today: today})
	if err != nil {
		return CustomerBalance{}, apperr.Wrap(err, "bind customer balance")
	}
	var found CustomerBalance
	if err := s.db.GetContext(ctx, &found, query, args...); err != nil {
		return CustomerBalance{}, apperr.Wrap(err, "read customer balance")
	}
	return found, nil
}

func (s *Service) today() (string, error) {
	today, err := s.stocks.Today()
	if err != nil {
		return "", err
	}
	return today.Format(time.DateOnly), nil
}

func (s *Service) recordPayment(ctx context.Context, tx *sqlx.Tx, asked newPayment) error {
	current, err := lockHeader(ctx, tx, asked.InvoiceID)
	if err != nil {
		return err
	}
	if current.Kind != KindInvoice {
		return apperr.New(apperr.ErrNotAnInvoice, "payment on a credit note")
	}
	if current.Status != StatusIssued {
		return apperr.New(apperr.ErrInvoiceNotIssued, "invoice is not issued")
	}
	today, err := s.today()
	if err != nil {
		return err
	}
	open, err := readBalance(ctx, tx, asked.InvoiceID)
	if err != nil {
		return err
	}
	fields := checkMoneyDate(asked.Date, today)
	if asked.AmountCents > open.OwedCents {
		fields = append(fields, apperr.FieldError{Location: amountLocation, Code: apperr.FieldMoreThanRemaining})
	}
	if len(fields) > 0 {
		return apperr.NewValidation("invalid payment", fields)
	}
	_, err = tx.NamedExecContext(ctx, insertPayment, asked)
	return apperr.Wrap(err, "store payment")
}

func checkMoneyDate(date, today string) []apperr.FieldError {
	_, err := time.Parse(time.DateOnly, date)
	switch {
	case err != nil:
		return []apperr.FieldError{{Location: dateLocation, Code: apperr.FieldInvalid}}
	case date < documentline.FirstDate || date > today:
		return []apperr.FieldError{{Location: dateLocation, Code: apperr.FieldOutOfRange}}
	}
	return nil
}

func reverse(ctx context.Context, tx *sqlx.Tx, id int64) (int64, error) {
	query, args, err := tx.BindNamed(selectPaymentInvoice, Payment{ID: id})
	if err != nil {
		return 0, apperr.Wrap(err, "bind payment invoice")
	}
	var invoiceID int64
	err = tx.GetContext(ctx, &invoiceID, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, apperr.New(apperr.ErrNotFound, "no such payment")
	}
	if err != nil {
		return 0, apperr.Wrap(err, "read payment invoice")
	}
	if _, err := lockHeader(ctx, tx, invoiceID); err != nil {
		return 0, err
	}
	if _, err := tx.NamedExecContext(ctx, reversePayment, Payment{ID: id}); err != nil {
		return 0, apperr.Wrap(err, "reverse payment")
	}
	return invoiceID, nil
}

func readBalance(ctx context.Context, tx *sqlx.Tx, invoiceID int64) (balance, error) {
	query, args, err := tx.BindNamed(selectBalance, header{ID: invoiceID})
	if err != nil {
		return balance{}, apperr.Wrap(err, "bind invoice balance")
	}
	var found balance
	if err := tx.GetContext(ctx, &found, query, args...); err != nil {
		return balance{}, apperr.Wrap(err, "read invoice balance")
	}
	return found, nil
}

func readPayments(ctx context.Context, queryer sqlx.QueryerContext, invoiceID int64) ([]Payment, error) {
	query, args, err := sqlx.BindNamed(sqlx.DOLLAR, selectPayments, header{ID: invoiceID})
	if err != nil {
		return nil, apperr.Wrap(err, "bind invoice payments")
	}
	found := []Payment{}
	if err := sqlx.SelectContext(ctx, queryer, &found, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read invoice payments")
	}
	for index := range found {
		found[index].RecordedAt = found[index].RecordedAt.UTC()
		if found[index].ReversedAt != nil {
			*found[index].ReversedAt = found[index].ReversedAt.UTC()
		}
	}
	return found, nil
}
