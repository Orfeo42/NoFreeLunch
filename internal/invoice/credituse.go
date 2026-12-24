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
)

const (
	invoiceIDLocation = "body.invoice_id"
	methodLocation    = "body.method"

	selectNoteUses = `SELECT u.id, u.credit_note_id, n.number AS credit_note_number, n.year AS credit_note_year,
			n.number_mark AS credit_note_number_mark, coalesce(t.number_mark, '') AS invoice_number_mark,
			u.invoice_id, t.number AS invoice_number, t.year AS invoice_year,
			to_char(u.used_on, 'YYYY-MM-DD') AS used_on, u.amount_cents, u.method, u.note, u.recorded_at,
			u.reversed_at
		FROM credit_uses AS u
		JOIN invoices AS n ON n.id = u.credit_note_id
		LEFT JOIN invoices AS t ON t.id = u.invoice_id
		WHERE u.invoice_id = :id OR u.credit_note_id = :id
		ORDER BY u.used_on DESC, u.id DESC`
	insertCreditUse = `INSERT INTO credit_uses (credit_note_id, invoice_id, used_on, amount_cents, method, note)
		VALUES (:credit_note_id, :invoice_id, :used_on, :amount_cents, :method, :note)`
	selectCreditUseKeys = `SELECT credit_note_id, invoice_id FROM credit_uses WHERE id = :id`
	reverseCreditUse    = `UPDATE credit_uses SET reversed_at = clock_timestamp()
		WHERE id = :id AND reversed_at IS NULL`
	reverseCreditedUses = `UPDATE credit_uses SET reversed_at = clock_timestamp()
		WHERE credit_note_id = :id AND invoice_id = :credited_invoice_id AND reversed_at IS NULL`
)

type PaidBackMethod PaymentMethod

func (PaidBackMethod) Schema(registry huma.Registry) *huma.Schema {
	schema := PaymentMethod("").Schema(registry)
	schema.Nullable = true
	schema.Enum = append(schema.Enum, nil)
	return schema
}

type CreditUse struct {
	ID               int64           `json:"id" db:"id"`
	CreditNoteID     int64           `json:"credit_note_id" db:"credit_note_id"`
	CreditNoteNumber int64           `json:"credit_note_number" db:"credit_note_number"`
	CreditNoteYear   int64           `json:"credit_note_year" db:"credit_note_year"`
	InvoiceID        *int64          `json:"invoice_id" db:"invoice_id"`
	InvoiceNumber    *int64          `json:"invoice_number" db:"invoice_number"`
	InvoiceYear      *int64          `json:"invoice_year" db:"invoice_year"`
	Date             string          `json:"date" db:"used_on" format:"date"`
	AmountCents      amount.Money    `json:"amount_cents" db:"amount_cents"`
	Method           *PaidBackMethod `json:"method" db:"method"`
	Note             string          `json:"note" db:"note"`
	RecordedAt       time.Time       `json:"recorded_at" db:"recorded_at"`
	ReversedAt       *time.Time      `json:"reversed_at" db:"reversed_at"`

	CreditNoteNumberMark string `json:"credit_note_number_mark" db:"credit_note_number_mark"`
	InvoiceNumberMark    string `json:"invoice_number_mark" db:"invoice_number_mark"`
}

type CreditUseDraft struct {
	InvoiceID   *int64          `db:"invoice_id"`
	Date        string          `db:"used_on"`
	AmountCents amount.Money    `db:"amount_cents"`
	Method      *PaidBackMethod `db:"method"`
	Note        string          `db:"note"`
}

type newCreditUse struct {
	CreditUseDraft

	CreditNoteID int64 `db:"credit_note_id"`
}

type creditUseKeys struct {
	CreditNoteID int64  `db:"credit_note_id"`
	InvoiceID    *int64 `db:"invoice_id"`
}

func (s *Service) RecordCreditUse(ctx context.Context, creditNoteID int64, draft CreditUseDraft) (Invoice, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "begin credit transaction")
	}
	draft.Note = strings.TrimSpace(draft.Note)
	if err := s.recordCreditUse(ctx, tx, newCreditUse{CreditUseDraft: draft, CreditNoteID: creditNoteID}); err != nil {
		return Invoice{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back credit transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, apperr.Wrap(err, "commit credit transaction")
	}
	return s.Get(ctx, creditNoteID)
}

func (s *Service) ReverseCreditUse(ctx context.Context, id int64) (Invoice, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "begin credit transaction")
	}
	creditNoteID, err := reverseUse(ctx, tx, id)
	if err != nil {
		return Invoice{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back credit transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, apperr.Wrap(err, "commit credit transaction")
	}
	return s.Get(ctx, creditNoteID)
}

func (s *Service) recordCreditUse(ctx context.Context, tx *sqlx.Tx, asked newCreditUse) error {
	keys, err := readInvoiceKeys(ctx, tx, asked.CreditNoteID)
	if err != nil {
		return err
	}
	if keys.Kind != KindCreditNote {
		return apperr.New(apperr.ErrNotACreditNote, "credit of an invoice")
	}
	target, err := lockCreditSource(ctx, tx, asked.InvoiceID)
	if err != nil {
		return err
	}
	current, err := lockHeader(ctx, tx, asked.CreditNoteID)
	if err != nil {
		return err
	}
	if current.Status != StatusIssued {
		return apperr.New(apperr.ErrInvoiceNotIssued, "credit note is not issued")
	}
	fields, err := s.checkCreditUse(ctx, tx, asked, current.header, target)
	if err != nil {
		return err
	}
	if len(fields) > 0 {
		return apperr.NewValidation("invalid credit use", fields)
	}
	_, err = tx.NamedExecContext(ctx, insertCreditUse, asked)
	return apperr.Wrap(err, "store credit use")
}

func (s *Service) checkCreditUse(ctx context.Context, tx *sqlx.Tx, asked newCreditUse, note header,
	target creditSource,
) ([]apperr.FieldError, error) {
	today, err := s.today()
	if err != nil {
		return nil, err
	}
	open, err := readBalance(ctx, tx, note.ID)
	if err != nil {
		return nil, err
	}
	fields := checkUseDate(asked.Date, note.Date, today)
	fields = append(fields, checkUseMethod(asked)...)
	left := -open.OwedCents
	switch {
	case asked.InvoiceID == nil:
	case !target.Found || target.CustomerID != note.CustomerID:
		fields = append(fields, apperr.FieldError{Location: invoiceIDLocation, Code: apperr.FieldInvalid})
	default:
		owed, err := readBalance(ctx, tx, target.ID)
		if err != nil {
			return nil, err
		}
		left = min(left, owed.OwedCents)
	}
	if asked.AmountCents > left {
		fields = append(fields, apperr.FieldError{Location: amountLocation, Code: apperr.FieldMoreThanRemaining})
	}
	return fields, nil
}

func checkUseDate(date, noteDate, today string) []apperr.FieldError {
	fields := checkMoneyDate(date, today)
	if len(fields) == 0 && date < noteDate {
		return []apperr.FieldError{{Location: dateLocation, Code: apperr.FieldOutOfRange}}
	}
	return fields
}

func checkUseMethod(asked newCreditUse) []apperr.FieldError {
	switch {
	case asked.InvoiceID == nil && asked.Method == nil:
		return []apperr.FieldError{{Location: methodLocation, Code: apperr.FieldRequired}}
	case asked.InvoiceID != nil && asked.Method != nil:
		return []apperr.FieldError{{Location: methodLocation, Code: apperr.FieldInvalid}}
	}
	return nil
}

func useOnCreditedInvoice(ctx context.Context, tx *sqlx.Tx, note header, credited creditSource,
	gross amount.Money,
) error {
	if !credited.Found {
		return nil
	}
	open, err := readBalance(ctx, tx, credited.ID)
	if err != nil {
		return err
	}
	used := min(open.OwedCents, gross)
	if used <= 0 {
		return nil
	}
	_, err = tx.NamedExecContext(ctx, insertCreditUse, newCreditUse{
		CreditUseDraft: CreditUseDraft{InvoiceID: &credited.ID, Date: note.Date, AmountCents: used},
		CreditNoteID:   note.ID,
	})
	return apperr.Wrap(err, "store credit use")
}

func reverseUse(ctx context.Context, tx *sqlx.Tx, id int64) (int64, error) {
	query, args, err := tx.BindNamed(selectCreditUseKeys, CreditUse{ID: id})
	if err != nil {
		return 0, apperr.Wrap(err, "bind credit use")
	}
	var keys creditUseKeys
	err = tx.GetContext(ctx, &keys, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, apperr.New(apperr.ErrNotFound, "no such credit use")
	}
	if err != nil {
		return 0, apperr.Wrap(err, "read credit use")
	}
	if _, err := lockCreditSource(ctx, tx, keys.InvoiceID); err != nil {
		return 0, err
	}
	if _, err := lockHeader(ctx, tx, keys.CreditNoteID); err != nil {
		return 0, err
	}
	if _, err := tx.NamedExecContext(ctx, reverseCreditUse, CreditUse{ID: id}); err != nil {
		return 0, apperr.Wrap(err, "reverse credit use")
	}
	return keys.CreditNoteID, nil
}

func readCreditUses(ctx context.Context, queryer sqlx.QueryerContext, id int64) ([]CreditUse, error) {
	query, args, err := sqlx.BindNamed(sqlx.DOLLAR, selectNoteUses, header{ID: id})
	if err != nil {
		return nil, apperr.Wrap(err, "bind credit uses")
	}
	found := []CreditUse{}
	if err := sqlx.SelectContext(ctx, queryer, &found, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read credit uses")
	}
	for index := range found {
		found[index].RecordedAt = found[index].RecordedAt.UTC()
		if found[index].ReversedAt != nil {
			*found[index].ReversedAt = found[index].ReversedAt.UTC()
		}
	}
	return found, nil
}
