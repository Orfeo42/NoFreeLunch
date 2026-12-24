package order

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
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
)

const (
	dateLocation     = "body.date"
	expectedLocation = "body.expected_delivery_date"
	customerLocation = "body.customer_id"
)

const (
	selectKey   = `SELECT id, year, customer_id, version FROM orders WHERE id = :id`
	lockOrder   = selectKey + ` FOR UPDATE`
	selectState = `SELECT s.status,
			EXISTS (SELECT 1 FROM counted_invoices AS i WHERE i.order_id = s.order_id) AS has_invoices
		FROM order_statuses AS s WHERE s.order_id = :id`
	selectLineKeys = `SELECT l.id, l.product_id, l.vat_rate_id, l.quantity, coalesce(q.quantity, 0) AS invoiced
		FROM order_lines AS l
		LEFT JOIN invoiced_quantities AS q ON q.order_line_id = l.id
		WHERE l.order_id = :id
		ORDER BY l.position`

	takeNumber = `INSERT INTO document_numbers (kind, year, last_number) VALUES ('order', :year, 1)
		ON CONFLICT (kind, year) DO UPDATE SET last_number = document_numbers.last_number + 1
		RETURNING last_number`
	insertOrder = `INSERT INTO orders (year, number, customer_id, order_date, expected_delivery_date, notes,
			gross_cents)
		VALUES (:year, :number, :customer_id, :order_date, :expected_delivery_date, :notes,
			:gross_cents)
		RETURNING id`
	updateOrder = `UPDATE orders SET customer_id = :customer_id, order_date = :order_date,
			expected_delivery_date = :expected_delivery_date, notes = :notes,
			gross_cents = :gross_cents, version = version + 1, updated_at = now()
		WHERE id = :id`
	cancelOrder = `UPDATE orders SET cancelled_at = now(), version = version + 1, updated_at = now()
		WHERE id = :id`
	closeOrder = `UPDATE orders SET closed_at = now(), version = version + 1, updated_at = now()
		WHERE id = :id`
	reopenOrder = `UPDATE orders SET closed_at = NULL, version = version + 1, updated_at = now()
		WHERE id = :id`

	deleteLines = `DELETE FROM order_lines WHERE order_id = :owner_id AND NOT (id = ANY(:ids))`
	updateLines = `INSERT INTO order_lines (id, order_id, position, product_id, description, quantity, unit,
			net_unit_price, vat_rate_id)
		VALUES (:id, :owner_id, :position, :product_id, :description, :quantity, :unit,
			:net_unit_price, :vat_rate_id)
		ON CONFLICT (id) DO UPDATE SET position = excluded.position, product_id = excluded.product_id,
			description = excluded.description, quantity = excluded.quantity, unit = excluded.unit,
			net_unit_price = excluded.net_unit_price, vat_rate_id = excluded.vat_rate_id`
	insertLines = `INSERT INTO order_lines (order_id, position, product_id, description, quantity, unit,
			net_unit_price, vat_rate_id)
		VALUES (:owner_id, :position, :product_id, :description, :quantity, :unit,
			:net_unit_price, :vat_rate_id)`
)

type Action string

const (
	ActionCancel  Action = "cancel"
	ActionClose   Action = "close"
	ActionEdit    Action = "edit"
	ActionInvoice Action = "invoice"
	ActionReopen  Action = "reopen"
)

type Draft struct {
	CustomerID           int64
	Date                 string
	ExpectedDeliveryDate *string
	Notes                string
	Lines                []LineDraft
}

type LineDraft = documentline.Draft

type header struct {
	ID                   int64        `db:"id"`
	Year                 int          `db:"year"`
	Number               int64        `db:"number"`
	CustomerID           int64        `db:"customer_id"`
	Date                 string       `db:"order_date"`
	ExpectedDeliveryDate *string      `db:"expected_delivery_date"`
	Notes                string       `db:"notes"`
	GrossCents           amount.Money `db:"gross_cents"`
	Version              int64        `db:"version"`
}

type lockedHeader struct {
	header

	Status      Status `db:"status"`
	HasInvoices bool   `db:"has_invoices"`
}

type LineProgress struct {
	documentline.Key

	Quantity amount.Quantity `db:"quantity"`
	Invoiced amount.Quantity `db:"invoiced"`
}

type InvoicingState struct {
	Found       bool
	CustomerID  int64
	Open        bool
	Invoiceable bool
	Lines       []LineProgress
}

type stored struct {
	header lockedHeader
	lines  map[int64]LineProgress
}

type prepared struct {
	header header
	lines  []documentline.Record
}

type Service struct {
	db *sqlx.DB
}

func NewService(db *sqlx.DB) *Service {
	return &Service{db: db}
}

func (s *Service) Create(ctx context.Context, draft Draft, version int64) (Order, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Order{}, apperr.Wrap(err, "begin order transaction")
	}
	id, err := create(ctx, tx, draft, version)
	if err != nil {
		return Order{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back order transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Order{}, apperr.Wrap(err, "commit order transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, draft Draft, version int64) (Order, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Order{}, apperr.Wrap(err, "begin order transaction")
	}
	if err := update(ctx, tx, id, draft, version); err != nil {
		return Order{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back order transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Order{}, apperr.Wrap(err, "commit order transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Cancel(ctx context.Context, id int64) (Order, error) {
	return s.change(ctx, id, ActionCancel)
}

func (s *Service) Close(ctx context.Context, id int64) (Order, error) {
	return s.change(ctx, id, ActionClose)
}

func (s *Service) Reopen(ctx context.Context, id int64) (Order, error) {
	return s.change(ctx, id, ActionReopen)
}

func (s *Service) change(ctx context.Context, id int64, asked Action) (Order, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Order{}, apperr.Wrap(err, "begin order transaction")
	}
	if err := apply(ctx, tx, id, asked); err != nil {
		return Order{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back order transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Order{}, apperr.Wrap(err, "commit order transaction")
	}
	return s.Get(ctx, id)
}

func apply(ctx context.Context, tx *sqlx.Tx, id int64, asked Action) error {
	current, err := lockHeader(ctx, tx, id)
	if err != nil {
		return err
	}
	statement, err := transition(current, asked)
	if err != nil || statement == "" {
		return err
	}
	if _, err := tx.NamedExecContext(ctx, statement, current); err != nil {
		return apperr.Wrap(err, "change order state")
	}
	return nil
}

func actions(status Status, hasInvoices bool) []Action {
	switch status {
	case StatusCancelled:
		return []Action{}
	case StatusClosed:
		return []Action{ActionReopen}
	case StatusInvoiced:
		return []Action{ActionEdit}
	default:
		if hasInvoices {
			return []Action{ActionClose, ActionEdit, ActionInvoice}
		}
		return []Action{ActionCancel, ActionEdit, ActionInvoice}
	}
}

func transition(current lockedHeader, asked Action) (string, error) {
	if slices.Contains(actions(current.Status, current.HasInvoices), asked) {
		statements := map[Action]string{ActionCancel: cancelOrder, ActionClose: closeOrder, ActionReopen: reopenOrder}
		return statements[asked], nil
	}
	cancelled := current.Status == StatusCancelled
	done := map[Action]bool{
		ActionCancel: cancelled, ActionClose: current.Status == StatusClosed, ActionReopen: !cancelled,
	}
	if done[asked] {
		return "", nil
	}
	switch {
	case asked == ActionCancel && current.HasInvoices:
		return "", apperr.New(apperr.ErrOrderInvoiced, "order has invoices")
	case asked == ActionCancel || cancelled:
		return "", apperr.New(apperr.ErrOrderNotOpen, "order is cancelled or closed")
	default:
		return "", apperr.New(apperr.ErrConflict, "nothing to close on the order")
	}
}

func create(ctx context.Context, tx *sqlx.Tx, draft Draft, version int64) (int64, error) {
	var fields []apperr.FieldError
	if version != 0 {
		fields = append(fields, apperr.FieldError{Location: "body.version", Code: apperr.FieldInvalid})
	}
	next, err := prepare(ctx, tx, draft, stored{}, fields)
	if err != nil {
		return 0, err
	}
	query, args, err := tx.BindNamed(takeNumber, next.header)
	if err != nil {
		return 0, apperr.Wrap(err, "bind order number")
	}
	if err := tx.GetContext(ctx, &next.header.Number, query, args...); err != nil {
		return 0, apperr.Wrap(err, "take order number")
	}
	query, args, err = tx.BindNamed(insertOrder, next.header)
	if err != nil {
		return 0, apperr.Wrap(err, "bind new order")
	}
	if err := tx.GetContext(ctx, &next.header.ID, query, args...); err != nil {
		return 0, apperr.Wrap(err, "store order")
	}
	return next.header.ID, documentline.Write(ctx, tx, documentline.Statements{Delete: deleteLines, Update: updateLines, Insert: insertLines}, next.header.ID, next.lines)
}

func update(ctx context.Context, tx *sqlx.Tx, id int64, draft Draft, version int64) error {
	current, err := lockStored(ctx, tx, id, version)
	if err != nil {
		return err
	}
	next, err := prepare(ctx, tx, draft, current, nil)
	if err != nil {
		return err
	}
	next.header.ID = id
	if _, err := tx.NamedExecContext(ctx, updateOrder, next.header); err != nil {
		return apperr.Wrap(err, "store order")
	}
	statements := documentline.Statements{Delete: deleteLines, Update: updateLines, Insert: insertLines}
	return documentline.Write(ctx, tx, statements, id, next.lines)
}

func lockHeader(ctx context.Context, tx *sqlx.Tx, id int64) (lockedHeader, error) {
	return readHeader(ctx, tx, lockOrder, id)
}

func readHeader(ctx context.Context, tx *sqlx.Tx, statement string, id int64) (lockedHeader, error) {
	query, args, err := tx.BindNamed(statement, header{ID: id})
	if err != nil {
		return lockedHeader{}, apperr.Wrap(err, "bind order")
	}
	var current lockedHeader
	err = tx.GetContext(ctx, &current, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return lockedHeader{}, apperr.New(apperr.ErrNotFound, "no such order")
	}
	if err != nil {
		return lockedHeader{}, apperr.Wrap(err, "read order")
	}
	query, args, err = tx.BindNamed(selectState, current)
	if err != nil {
		return lockedHeader{}, apperr.Wrap(err, "bind order state")
	}
	if err := tx.GetContext(ctx, &current, query, args...); err != nil {
		return lockedHeader{}, apperr.Wrap(err, "read order state")
	}
	return current, nil
}

func lockStored(ctx context.Context, tx *sqlx.Tx, id, version int64) (stored, error) {
	locked, err := lockHeader(ctx, tx, id)
	if err != nil {
		return stored{}, err
	}
	if !slices.Contains(actions(locked.Status, locked.HasInvoices), ActionEdit) {
		return stored{}, apperr.New(apperr.ErrOrderNotOpen, "order is cancelled or closed")
	}
	if locked.Version != version {
		return stored{}, apperr.New(apperr.ErrOutdated, "order changed since it was loaded")
	}
	lines, err := readProgress(ctx, tx, locked)
	if err != nil {
		return stored{}, err
	}
	current := stored{header: locked, lines: make(map[int64]LineProgress, len(lines))}
	for _, line := range lines {
		current.lines[line.ID] = line
	}
	return current, nil
}

func readProgress(ctx context.Context, tx *sqlx.Tx, current lockedHeader) ([]LineProgress, error) {
	query, args, err := tx.BindNamed(selectLineKeys, current)
	if err != nil {
		return nil, apperr.Wrap(err, "bind order line keys")
	}
	var lines []LineProgress
	if err := tx.SelectContext(ctx, &lines, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read order line keys")
	}
	return lines, nil
}

func LockForInvoicing(ctx context.Context, tx *sqlx.Tx, id int64) (InvoicingState, error) {
	return invoicingState(ctx, tx, lockOrder, id)
}

func ReadForInvoicing(ctx context.Context, tx *sqlx.Tx, id int64) (InvoicingState, error) {
	return invoicingState(ctx, tx, selectKey, id)
}

func invoicingState(ctx context.Context, tx *sqlx.Tx, statement string, id int64) (InvoicingState, error) {
	found, err := readHeader(ctx, tx, statement, id)
	if errors.Is(err, apperr.ErrNotFound) {
		return InvoicingState{}, nil
	}
	if err != nil {
		return InvoicingState{}, err
	}
	lines, err := readProgress(ctx, tx, found)
	if err != nil {
		return InvoicingState{}, err
	}
	allowed := actions(found.Status, found.HasInvoices)
	return InvoicingState{
		Found:       true,
		CustomerID:  found.CustomerID,
		Open:        slices.Contains(allowed, ActionEdit),
		Invoiceable: slices.Contains(allowed, ActionInvoice),
		Lines:       lines,
	}, nil
}

func prepare(ctx context.Context, tx *sqlx.Tx, draft Draft, current stored,
	fields []apperr.FieldError,
) (prepared, error) {
	next, invalid := toHeader(draft, current.header.header)
	fields = append(fields, invalid...)

	usable, err := customer.LockUsable(ctx, tx, next.CustomerID, current.header.CustomerID)
	if err != nil {
		return prepared{}, err
	}
	if !usable {
		fields = append(fields, apperr.FieldError{Location: customerLocation, Code: apperr.FieldInvalid})
	}
	if current.header.HasInvoices && next.CustomerID != current.header.CustomerID {
		fields = append(fields, apperr.FieldError{Location: customerLocation, Code: apperr.FieldInUse})
	}
	keys := make(map[int64]documentline.Key, len(current.lines))
	for id, line := range current.lines {
		keys[id] = line.Key
	}
	checked, err := documentline.Check(ctx, tx, draft.Lines, keys, nil)
	if err != nil {
		return prepared{}, err
	}
	fields = append(fields, checked.Fields...)
	fields = append(fields, checkInvoiced(draft.Lines, checked.Records, current.lines)...)
	if len(fields) > 0 {
		return prepared{}, apperr.NewValidation("invalid order", fields)
	}

	totals, err := checked.Calculate()
	if err != nil {
		return prepared{}, err
	}
	next.GrossCents = totals.GrossCents
	return prepared{header: next, lines: checked.Records}, nil
}

func checkInvoiced(drafts []LineDraft, records []documentline.Record,
	current map[int64]LineProgress,
) []apperr.FieldError {
	var fields []apperr.FieldError
	kept := make(map[int64]bool, len(drafts))
	for index, draft := range drafts {
		if draft.ID == nil {
			continue
		}
		kept[*draft.ID] = true
		line := current[*draft.ID]
		if line.Invoiced == 0 {
			continue
		}
		location := pricing.LineLocation(index)
		if records[index].Quantity > 0 && records[index].Quantity < line.Invoiced {
			fields = append(fields,
				apperr.FieldError{Location: location + ".quantity", Code: apperr.FieldBelowInvoiced})
		}
		if !line.HasProduct(draft.ProductID) {
			fields = append(fields, apperr.FieldError{Location: location + ".product_id", Code: apperr.FieldInUse})
		}
	}
	for id, line := range current {
		if line.Invoiced > 0 && !kept[id] {
			return append(fields, apperr.FieldError{Location: "body.lines", Code: apperr.FieldInUse})
		}
	}
	return fields
}

func toHeader(draft Draft, current header) (header, []apperr.FieldError) {
	next := header{
		CustomerID:           draft.CustomerID,
		Date:                 draft.Date,
		ExpectedDeliveryDate: draft.ExpectedDeliveryDate,
		Notes:                strings.TrimSpace(draft.Notes),
	}
	var fields []apperr.FieldError
	date, err := time.Parse(time.DateOnly, draft.Date)
	next.Year = date.Year()
	switch {
	case err != nil:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldInvalid})
	case draft.Date < documentline.FirstDate || draft.Date > documentline.LastDate:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldOutOfRange})
	case current.Year != 0 && current.Year != next.Year:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldOtherYear})
	}
	if draft.ExpectedDeliveryDate != nil {
		expected, expectedErr := time.Parse(time.DateOnly, *draft.ExpectedDeliveryDate)
		if expectedErr != nil || (err == nil && expected.Before(date)) {
			fields = append(fields, apperr.FieldError{Location: expectedLocation, Code: apperr.FieldInvalid})
		}
	}
	return next, fields
}
