package cashreceipt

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
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	dateLocation    = "body.date"
	vatRateLocation = "body.vat_rate_id"
	reasonLocation  = "body.reason"
)

const (
	receiptColumns = `r.id, to_char(r.receipt_date, 'YYYY-MM-DD') AS receipt_date, r.gross_cents, r.vat_cents,
			r.net_cents, r.method, r.note, r.recorded_at, r.cancelled_at, r.cancel_reason,
			coalesce(v.id, 0) AS "vat_rate.id", coalesce(r.vat_percentage, 0) AS "vat_rate.percentage",
			coalesce(v.description, '') AS "vat_rate.description",
			coalesce(v.exemption_reason, '') AS "vat_rate.exemption_reason",
			v.archived_at IS NOT NULL AS "vat_rate.archived", coalesce(v.version, 0) AS "vat_rate.version"`
	receiptTables = ` FROM cash_receipts AS r
		LEFT JOIN vat_rates AS v ON v.id = r.vat_rate_id`
	selectReceipt = "SELECT " + receiptColumns + receiptTables + `
		WHERE r.id = :id`

	listedReceipts = `
		WHERE (:status = 'all' OR (r.cancelled_at IS NOT NULL) = (:status = 'cancelled'))
			AND r.receipt_date BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
			AND (:search = '' OR contains_all_words(r.note, :search))`
	sumReceipts = `SELECT count(*) AS total,
			CAST(coalesce(sum(r.gross_cents) FILTER (WHERE r.cancelled_at IS NULL), 0) AS bigint) AS gross_cents
		FROM cash_receipts AS r` + listedReceipts
	selectReceipts = "SELECT " + receiptColumns + receiptTables + listedReceipts + `
		ORDER BY
			CASE WHEN :sort = 'date' AND :direction = 'asc' THEN r.receipt_date END ASC,
			CASE WHEN :sort = 'date' AND :direction = 'desc' THEN r.receipt_date END DESC,
			CASE WHEN :sort = 'gross' AND :direction = 'asc' THEN r.gross_cents END ASC,
			CASE WHEN :sort = 'gross' AND :direction = 'desc' THEN r.gross_cents END DESC,
			CASE WHEN :direction = 'asc' THEN r.id END ASC,
			CASE WHEN :direction = 'desc' THEN r.id END DESC
		LIMIT :limit OFFSET :offset`

	selectMonthlyTotals = `SELECT to_char(date_trunc('month', CAST(receipt_date AS timestamp)), 'YYYY-MM-DD') AS first_day,
			CAST(sum(gross_cents) AS bigint) AS gross_cents
		FROM cash_receipts
		WHERE cancelled_at IS NULL AND receipt_date BETWEEN CAST(:from_date AS date) AND CAST(:to_date AS date)
		GROUP BY 1
		ORDER BY 1`
	selectActive = `SELECT EXISTS (SELECT 1 FROM cash_receipts WHERE cancelled_at IS NULL)`

	selectActiveRate = `SELECT percentage FROM vat_rates
		WHERE id = :vat_rate_id AND archived_at IS NULL FOR SHARE`
	insertReceipt = `INSERT INTO cash_receipts (receipt_date, gross_cents, vat_rate_id, vat_percentage, vat_cents,
			net_cents, method, note)
		VALUES (:receipt_date, :gross_cents, :vat_rate_id, :vat_percentage, :vat_cents, :net_cents, :method, :note)
		RETURNING id`
	cancelReceipt = `UPDATE cash_receipts SET cancelled_at = clock_timestamp(), cancel_reason = :cancel_reason
		WHERE id = :id AND cancelled_at IS NULL`
)

type Status string

const (
	StatusActive    Status = "active"
	StatusAll       Status = "all"
	StatusCancelled Status = "cancelled"
)

type Sort string

const (
	SortDate  Sort = "date"
	SortGross Sort = "gross"
)

type CashReceipt struct {
	ID           int64                 `json:"id" db:"id"`
	Date         string                `json:"date" db:"receipt_date" format:"date"`
	GrossCents   amount.Money          `json:"gross_cents" db:"gross_cents"`
	VATCents     *amount.Money         `json:"vat_cents" db:"vat_cents"`
	NetCents     *amount.Money         `json:"net_cents" db:"net_cents"`
	VatRate      *vatrate.VatRate      `json:"vat_rate" db:"-"`
	Method       invoice.PaymentMethod `json:"method" db:"method"`
	Note         string                `json:"note" db:"note"`
	RecordedAt   time.Time             `json:"recorded_at" db:"recorded_at"`
	CancelledAt  *time.Time            `json:"cancelled_at" db:"cancelled_at"`
	CancelReason string                `json:"cancel_reason" db:"cancel_reason"`
}

func (CashReceipt) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Properties["vat_rate"] = &huma.Schema{
		AnyOf: []*huma.Schema{{Ref: schema.Properties["vat_rate"].Ref}, {Type: "null"}},
	}
	return schema
}

type Draft struct {
	Date       string                `db:"receipt_date"`
	GrossCents amount.Money          `db:"gross_cents"`
	VatRateID  *int64                `db:"vat_rate_id"`
	Method     invoice.PaymentMethod `db:"method"`
	Note       string                `db:"note"`
}

type Filter struct {
	Search    string
	Status    Status
	From      string
	To        string
	Sort      Sort
	Direction httpapi.Direction
	Paging    httpapi.Paging
}

type Page struct {
	Items      []CashReceipt `db:"-"`
	Total      int64         `db:"total"`
	GrossCents amount.Money  `db:"gross_cents"`
}

type MonthlyTotal struct {
	FirstDay   string       `db:"first_day"`
	GrossCents amount.Money `db:"gross_cents"`
}

type period struct {
	From string `db:"from_date"`
	To   string `db:"to_date"`
}

type listQuery struct {
	Search    string            `db:"search"`
	Status    Status            `db:"status"`
	From      string            `db:"from_date"`
	To        string            `db:"to_date"`
	Sort      Sort              `db:"sort"`
	Direction httpapi.Direction `db:"direction"`
	Limit     int               `db:"limit"`
	Offset    int               `db:"offset"`
}

type newReceipt struct {
	Draft

	VatPercentage *amount.Percentage `db:"vat_percentage"`
	VATCents      *amount.Money      `db:"vat_cents"`
	NetCents      *amount.Money      `db:"net_cents"`
}

type storedReceipt struct {
	CashReceipt

	Rate vatrate.VatRate `db:"vat_rate"`
}

func (r storedReceipt) toCashReceipt() CashReceipt {
	receipt := r.CashReceipt
	if r.Rate.ID != 0 {
		receipt.VatRate = &r.Rate
	}
	receipt.RecordedAt = receipt.RecordedAt.UTC()
	if receipt.CancelledAt != nil {
		*receipt.CancelledAt = receipt.CancelledAt.UTC()
	}
	return receipt
}

type Service struct {
	db     *sqlx.DB
	stocks *stock.Service
}

func NewService(db *sqlx.DB, stocks *stock.Service) *Service {
	return &Service{db: db, stocks: stocks}
}

func (s *Service) List(ctx context.Context, filter Filter) (Page, error) {
	from, to := documentline.DateRange(filter.From, filter.To)
	bound := listQuery{
		Search:    filter.Search,
		Status:    filter.Status,
		From:      from,
		To:        to,
		Sort:      filter.Sort,
		Direction: filter.Direction,
		Limit:     filter.Paging.Limit(),
		Offset:    filter.Paging.Offset(),
	}
	query, args, err := s.db.BindNamed(sumReceipts, bound)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind cash receipt sum")
	}
	var page Page
	if err := s.db.GetContext(ctx, &page, query, args...); err != nil {
		return Page{}, apperr.Wrap(err, "sum cash receipts")
	}
	query, args, err = s.db.BindNamed(selectReceipts, bound)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind cash receipts")
	}
	found := []storedReceipt{}
	if err := s.db.SelectContext(ctx, &found, query, args...); err != nil {
		return Page{}, apperr.Wrap(err, "read cash receipts")
	}
	page.Items = make([]CashReceipt, 0, len(found))
	for _, stored := range found {
		page.Items = append(page.Items, stored.toCashReceipt())
	}
	return page, nil
}

func (s *Service) MonthlyTotals(ctx context.Context, from, to string) ([]MonthlyTotal, error) {
	query, args, err := s.db.BindNamed(selectMonthlyTotals, period{From: from, To: to})
	if err != nil {
		return nil, apperr.Wrap(err, "bind monthly cash receipt totals")
	}
	var totals []MonthlyTotal
	if err := s.db.SelectContext(ctx, &totals, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read monthly cash receipt totals")
	}
	return totals, nil
}

func (s *Service) HasActive(ctx context.Context) (bool, error) {
	var found bool
	if err := s.db.GetContext(ctx, &found, selectActive); err != nil {
		return false, apperr.Wrap(err, "look up cash receipts")
	}
	return found, nil
}

func (s *Service) Record(ctx context.Context, draft Draft) (CashReceipt, error) {
	today, err := s.stocks.Today()
	if err != nil {
		return CashReceipt{}, err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return CashReceipt{}, apperr.Wrap(err, "begin cash receipt transaction")
	}
	id, err := record(ctx, tx, draft, today.Format(time.DateOnly))
	if err != nil {
		return CashReceipt{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back cash receipt transaction"))
	}
	if err := tx.Commit(); err != nil {
		return CashReceipt{}, apperr.Wrap(err, "commit cash receipt transaction")
	}
	return s.get(ctx, id)
}

func (s *Service) Cancel(ctx context.Context, id int64, reason string) (CashReceipt, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return CashReceipt{}, apperr.NewValidation("invalid cash receipt cancellation",
			[]apperr.FieldError{{Location: reasonLocation, Code: apperr.FieldRequired}})
	}
	result, err := s.db.NamedExecContext(ctx, cancelReceipt, CashReceipt{ID: id, CancelReason: reason})
	if err != nil {
		return CashReceipt{}, apperr.Wrap(err, "cancel cash receipt")
	}
	cancelled, err := result.RowsAffected()
	if err != nil {
		return CashReceipt{}, apperr.Wrap(err, "count cancelled cash receipts")
	}
	found, err := s.get(ctx, id)
	if err != nil {
		return CashReceipt{}, err
	}
	if cancelled == 0 {
		return CashReceipt{}, apperr.New(apperr.ErrReceiptCancelled, "cash receipt is already cancelled")
	}
	return found, nil
}

func (s *Service) get(ctx context.Context, id int64) (CashReceipt, error) {
	query, args, err := s.db.BindNamed(selectReceipt, CashReceipt{ID: id})
	if err != nil {
		return CashReceipt{}, apperr.Wrap(err, "bind cash receipt")
	}
	var found storedReceipt
	err = s.db.GetContext(ctx, &found, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return CashReceipt{}, apperr.New(apperr.ErrNotFound, "no such cash receipt")
	}
	if err != nil {
		return CashReceipt{}, apperr.Wrap(err, "read cash receipt")
	}
	return found.toCashReceipt(), nil
}

func record(ctx context.Context, tx *sqlx.Tx, draft Draft, today string) (int64, error) {
	draft.Note = strings.TrimSpace(draft.Note)
	entry := newReceipt{Draft: draft}
	var fields []apperr.FieldError
	_, err := time.Parse(time.DateOnly, draft.Date)
	switch {
	case err != nil:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldInvalid})
	case draft.Date < documentline.FirstDate || draft.Date > today:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldOutOfRange})
	}
	if draft.VatRateID != nil {
		percentage, err := lockActiveRate(ctx, tx, entry)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			fields = append(fields, apperr.FieldError{Location: vatRateLocation, Code: apperr.FieldInvalid})
		case err != nil:
			return 0, err
		}
		vat := pricing.IncludedVAT(draft.GrossCents, percentage)
		net := draft.GrossCents - vat
		entry.VatPercentage, entry.VATCents, entry.NetCents = &percentage, &vat, &net
	}
	if len(fields) > 0 {
		return 0, apperr.NewValidation("invalid cash receipt", fields)
	}
	query, args, err := tx.BindNamed(insertReceipt, entry)
	if err != nil {
		return 0, apperr.Wrap(err, "bind new cash receipt")
	}
	var id int64
	if err := tx.GetContext(ctx, &id, query, args...); err != nil {
		return 0, apperr.Wrap(err, "store cash receipt")
	}
	return id, nil
}

func lockActiveRate(ctx context.Context, tx *sqlx.Tx, entry newReceipt) (amount.Percentage, error) {
	query, args, err := tx.BindNamed(selectActiveRate, entry)
	if err != nil {
		return 0, apperr.Wrap(err, "bind cash receipt vat rate")
	}
	var percentage amount.Percentage
	err = tx.GetContext(ctx, &percentage, query, args...)
	return percentage, apperr.Wrap(err, "lock cash receipt vat rate")
}
