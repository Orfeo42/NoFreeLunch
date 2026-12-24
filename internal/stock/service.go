package stock

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
)

const (
	businessZone     = "Europe/Rome"
	firstDate        = "2000-01-01"
	quantityLocation = "body.quantity"
	linesLocation    = "lines"
)

const (
	lockProducts = "SELECT id, track_stock FROM products WHERE id = ANY(:ids) ORDER BY id FOR UPDATE"

	insertMovements = `INSERT INTO stock_movements (product_id, kind, movement_date, quantity, reason, invoice_id)
		VALUES (:product_id, :kind, :movement_date, :quantity, :reason, :invoice_id)`
	selectDocumentMovements = `SELECT product_id, quantity FROM stock_movements
		WHERE invoice_id = :invoice_id AND kind = :kind
		ORDER BY id`
	selectOnHand = `SELECT product_id, CAST(sum(quantity) AS bigint) AS on_hand FROM stock_movements
		WHERE product_id = ANY(:ids)
		GROUP BY product_id`
)

type Kind string

const (
	KindLoad          Kind = "load"
	KindUnload        Kind = "unload"
	KindCorrection    Kind = "correction"
	KindSale          Kind = "sale"
	KindSaleCancelled Kind = "sale_cancelled"

	KindReturn          Kind = "return"
	KindReturnCancelled Kind = "return_cancelled"
)

type Draft struct {
	Kind     Kind
	Date     string
	Quantity string
	Reason   string
}

type Entry struct {
	ProductID int64           `db:"product_id"`
	Kind      Kind            `db:"kind"`
	Date      time.Time       `db:"movement_date"`
	Quantity  amount.Quantity `db:"quantity"`
	Reason    string          `db:"reason"`
	InvoiceID *int64          `db:"invoice_id"`
	Location  string          `db:"-"`
}

type SaleLine struct {
	ProductID int64
	Quantity  amount.Quantity
	Location  string
}

type movementKey struct {
	InvoiceID int64 `db:"invoice_id"`
	Kind      Kind  `db:"kind"`
}

type documentMovement struct {
	ProductID int64           `db:"product_id"`
	Quantity  amount.Quantity `db:"quantity"`
}

type productSet struct {
	IDs []int64 `db:"ids"`
}

type lockedProduct struct {
	ID         int64 `db:"id"`
	TrackStock bool  `db:"track_stock"`
}

type onHand struct {
	ProductID int64           `db:"product_id"`
	Quantity  amount.Quantity `db:"on_hand"`
}

type Service struct {
	db       *sqlx.DB
	settings *settings.Service
	now      func() time.Time
}

func NewService(db *sqlx.DB, settingsService *settings.Service, now func() time.Time) *Service {
	return &Service{db: db, settings: settingsService, now: now}
}

func (s *Service) Create(ctx context.Context, productID int64, draft Draft) (Level, error) {
	entry, err := s.toEntry(draft)
	if err != nil {
		return Level{}, err
	}
	entry.ProductID = productID
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Level{}, apperr.Wrap(err, "begin stock transaction")
	}
	level, err := s.recordOne(ctx, tx, entry)
	if err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, apperr.Wrap(rollbackErr, "roll back stock transaction"))
		}
		return Level{}, err
	}
	if err := tx.Commit(); err != nil {
		return Level{}, apperr.Wrap(err, "commit stock transaction")
	}
	return level, nil
}

func (s *Service) recordOne(ctx context.Context, tx *sqlx.Tx, entry Entry) (Level, error) {
	if err := s.Record(ctx, tx, []Entry{entry}); err != nil {
		return Level{}, err
	}
	return readLevel(ctx, tx, entry.ProductID)
}

func (s *Service) Record(ctx context.Context, tx *sqlx.Tx, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	var products productSet
	for _, entry := range entries {
		products.IDs = append(products.IDs, entry.ProductID)
	}
	slices.Sort(products.IDs)
	products.IDs = slices.Compact(products.IDs)

	if err := lockTracked(ctx, tx, products); err != nil {
		return err
	}
	if _, err := tx.NamedExecContext(ctx, insertMovements, entries); err != nil {
		return apperr.Wrap(err, "store stock movements")
	}
	return s.refuseShortage(ctx, tx, products, entries)
}

func (s *Service) RecordSale(ctx context.Context, tx *sqlx.Tx, invoiceID int64, date time.Time,
	lines []SaleLine,
) error {
	sold := Entry{Kind: KindSale, Date: date, InvoiceID: &invoiceID}
	return s.recordLines(ctx, tx, sold, lines)
}

func (s *Service) RecordReturn(ctx context.Context, tx *sqlx.Tx, creditNoteID int64, date time.Time,
	lines []SaleLine,
) error {
	returned := Entry{Kind: KindReturn, Date: date, InvoiceID: &creditNoteID}
	return s.recordLines(ctx, tx, returned, lines)
}

func (s *Service) ReverseSale(ctx context.Context, tx *sqlx.Tx, invoiceID int64) error {
	return s.reverse(ctx, tx, movementKey{InvoiceID: invoiceID, Kind: KindSale}, Entry{Kind: KindSaleCancelled})
}

func (s *Service) ReverseReturn(ctx context.Context, tx *sqlx.Tx, creditNoteID int64) error {
	return s.reverse(ctx, tx, movementKey{InvoiceID: creditNoteID, Kind: KindReturn},
		Entry{Kind: KindReturnCancelled, Location: linesLocation})
}

func (s *Service) recordLines(ctx context.Context, tx *sqlx.Tx, shared Entry, lines []SaleLine) error {
	if len(lines) == 0 {
		return nil
	}
	var products productSet
	for _, line := range lines {
		products.IDs = append(products.IDs, line.ProductID)
	}
	locked, err := lockInOrder(ctx, tx, products)
	if err != nil {
		return err
	}
	tracked := make(map[int64]bool, len(locked))
	for _, product := range locked {
		tracked[product.ID] = product.TrackStock
	}
	var entries []Entry
	for _, line := range lines {
		if !tracked[line.ProductID] {
			continue
		}
		entry := shared
		entry.ProductID, entry.Quantity, entry.Location = line.ProductID, line.Quantity, line.Location
		if entry.Kind == KindSale {
			entry.Quantity = -line.Quantity
		}
		entries = append(entries, entry)
	}
	return s.Record(ctx, tx, entries)
}

func (s *Service) reverse(ctx context.Context, tx *sqlx.Tx, done movementKey, undone Entry) error {
	query, args, err := tx.BindNamed(selectDocumentMovements, done)
	if err != nil {
		return apperr.Wrap(err, "bind invoice movements")
	}
	var movements []documentMovement
	if err := tx.SelectContext(ctx, &movements, query, args...); err != nil {
		return apperr.Wrap(err, "read invoice movements")
	}
	today, err := s.Today()
	if err != nil {
		return err
	}
	entries := make([]Entry, 0, len(movements))
	for _, movement := range movements {
		entry := undone
		entry.ProductID, entry.Quantity = movement.ProductID, -movement.Quantity
		entry.Date, entry.InvoiceID = today, &done.InvoiceID
		entries = append(entries, entry)
	}
	return s.Record(ctx, tx, entries)
}

func (s *Service) refuseShortage(ctx context.Context, tx *sqlx.Tx, products productSet, entries []Entry) error {
	query, args, err := tx.BindNamed(selectOnHand, products)
	if err != nil {
		return apperr.Wrap(err, "bind stock on hand")
	}
	var totals []onHand
	if err := tx.SelectContext(ctx, &totals, query, args...); err != nil {
		return apperr.Wrap(err, "sum stock on hand")
	}
	allowed, err := s.settings.AllowNegativeStock(ctx, tx)
	if err != nil {
		return err
	}
	if allowed {
		return nil
	}

	if fields := shortages(totals, entries); len(fields) > 0 {
		return apperr.NewValidation("stock too low", fields)
	}
	return nil
}

func shortages(totals []onHand, entries []Entry) []apperr.FieldError {
	change := make(map[int64]amount.Quantity, len(totals))
	for _, entry := range entries {
		change[entry.ProductID] += entry.Quantity
	}
	short := make(map[int64]bool, len(totals))
	for _, total := range totals {
		short[total.ProductID] = total.Quantity < 0 && change[total.ProductID] < 0
	}
	var fields []apperr.FieldError
	for _, entry := range entries {
		if short[entry.ProductID] && entry.Quantity < 0 {
			fields = append(fields, apperr.FieldError{Location: entry.Location, Code: apperr.FieldStockTooLow})
			short[entry.ProductID] = false
		}
	}
	return fields
}

func lockInOrder(ctx context.Context, tx *sqlx.Tx, products productSet) ([]lockedProduct, error) {
	query, args, err := tx.BindNamed(lockProducts, products)
	if err != nil {
		return nil, apperr.Wrap(err, "bind stock product lock")
	}
	var locked []lockedProduct
	if err := tx.SelectContext(ctx, &locked, query, args...); err != nil {
		return nil, apperr.Wrap(err, "lock stock products")
	}
	return locked, nil
}

func lockTracked(ctx context.Context, tx *sqlx.Tx, products productSet) error {
	locked, err := lockInOrder(ctx, tx, products)
	if err != nil {
		return err
	}
	if len(locked) != len(products.IDs) {
		return apperr.New(apperr.ErrNotFound, "no such product")
	}
	if slices.ContainsFunc(locked, func(product lockedProduct) bool { return !product.TrackStock }) {
		return apperr.New(apperr.ErrConflict, "product without stock tracking")
	}
	return nil
}

func (s *Service) Today() (time.Time, error) {
	zone, err := time.LoadLocation(businessZone)
	if err != nil {
		return time.Time{}, apperr.Wrap(err, "load business time zone")
	}
	return s.now().In(zone), nil
}

func (s *Service) toEntry(draft Draft) (Entry, error) {
	today, err := s.Today()
	if err != nil {
		return Entry{}, err
	}
	entry := Entry{Kind: draft.Kind, Reason: strings.TrimSpace(draft.Reason), Location: quantityLocation}
	var fields []apperr.FieldError

	quantity, code := toSignedQuantity(draft.Kind, draft.Quantity)
	entry.Quantity = quantity
	if code != "" {
		fields = append(fields, apperr.FieldError{Location: quantityLocation, Code: code})
	}
	if draft.Kind == KindCorrection && entry.Reason == "" {
		fields = append(fields, apperr.FieldError{Location: "body.reason", Code: apperr.FieldRequired})
	}
	entry.Date, err = time.Parse(time.DateOnly, draft.Date)
	switch {
	case err != nil:
		fields = append(fields, apperr.FieldError{Location: "body.date", Code: apperr.FieldInvalid})
	case draft.Date < firstDate || draft.Date > today.Format(time.DateOnly):
		fields = append(fields, apperr.FieldError{Location: "body.date", Code: apperr.FieldOutOfRange})
	}
	if len(fields) > 0 {
		return Entry{}, apperr.NewValidation("invalid stock movement", fields)
	}
	return entry, nil
}

func toSignedQuantity(kind Kind, text string) (amount.Quantity, apperr.FieldCode) {
	quantity, code := amount.ParseQuantity(text)
	switch {
	case code != "":
		return 0, code
	case quantity == 0, quantity < 0 && kind != KindCorrection:
		return 0, apperr.FieldInvalid
	case kind == KindUnload:
		return -quantity, ""
	default:
		return quantity, ""
	}
}
