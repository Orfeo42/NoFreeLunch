package invoice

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
	orderLocation    = "body.order_id"
	customerLocation = "body.customer_id"
	dateLocation     = "body.date"
	dueLocation      = "body.due_date"
)

const (
	lockOrder = `SELECT id, customer_id, cancelled_at IS NULL AND closed_at IS NULL AS open
		FROM orders WHERE id = :id FOR UPDATE`
	selectOrderLines = `SELECT l.id, l.product_id, l.vat_rate_id, l.quantity, coalesce(q.quantity, 0) AS invoiced
		FROM order_lines AS l
		LEFT JOIN invoiced_quantities AS q ON q.order_line_id = l.id
		WHERE l.order_id = :id`
	selectInvoiceOrder = `SELECT order_id FROM invoices WHERE id = :id`
	lockInvoice        = `SELECT id, order_id, customer_id, version FROM invoices WHERE id = :id FOR UPDATE`
	selectLineKeys     = `SELECT id, product_id, vat_rate_id, order_line_id, quantity
		FROM invoice_lines WHERE invoice_id = :id`

	insertInvoice = `INSERT INTO invoices (order_id, customer_id, invoice_date, due_date, notes,
			gross_cents)
		VALUES (:order_id, :customer_id, :invoice_date, :due_date, :notes,
			:gross_cents)
		RETURNING id`
	updateInvoice = `UPDATE invoices SET customer_id = :customer_id, invoice_date = :invoice_date,
			due_date = :due_date, notes = :notes,
			gross_cents = :gross_cents, version = version + 1, updated_at = now()
		WHERE id = :id`
	deleteInvoice = `DELETE FROM invoices WHERE id = :id`

	deleteLines = `DELETE FROM invoice_lines WHERE invoice_id = :owner_id AND NOT (id = ANY(:ids))`
	updateLines = `INSERT INTO invoice_lines (id, invoice_id, order_line_id, position, product_id, description,
			quantity, unit, net_unit_price, vat_rate_id)
		VALUES (:id, :owner_id, :order_line_id, :position, :product_id, :description,
			:quantity, :unit, :net_unit_price, :vat_rate_id)
		ON CONFLICT (id) DO UPDATE SET order_line_id = excluded.order_line_id, position = excluded.position,
			product_id = excluded.product_id, description = excluded.description, quantity = excluded.quantity,
			unit = excluded.unit, net_unit_price = excluded.net_unit_price, vat_rate_id = excluded.vat_rate_id`
	insertLines = `INSERT INTO invoice_lines (invoice_id, order_line_id, position, product_id, description,
			quantity, unit, net_unit_price, vat_rate_id)
		VALUES (:owner_id, :order_line_id, :position, :product_id, :description,
			:quantity, :unit, :net_unit_price, :vat_rate_id)`
)

type Draft struct {
	OrderID    *int64
	CustomerID int64
	Date       string
	DueDate    string
	Notes      string
	Lines      []LineDraft
}

type LineDraft struct {
	documentline.Draft

	OrderLineID *int64
}

type header struct {
	ID         int64        `db:"id"`
	OrderID    *int64       `db:"order_id"`
	CustomerID int64        `db:"customer_id"`
	Date       string       `db:"invoice_date"`
	DueDate    string       `db:"due_date"`
	Notes      string       `db:"notes"`
	GrossCents amount.Money `db:"gross_cents"`
	Version    int64        `db:"version"`
}

type orderLine struct {
	documentline.Key

	Quantity amount.Quantity `db:"quantity"`
	Invoiced amount.Quantity `db:"invoiced"`
}

type sourceOrder struct {
	ID         int64 `db:"id"`
	CustomerID int64 `db:"customer_id"`
	Open       bool  `db:"open"`
	found      bool
	lines      map[int64]orderLine
}

type storedLine struct {
	documentline.Key

	OrderLineID *int64          `db:"order_line_id"`
	Quantity    amount.Quantity `db:"quantity"`
}

type stored struct {
	header header
	keys   map[int64]documentline.Key
	held   map[int64]amount.Quantity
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

func (s *Service) Create(ctx context.Context, draft Draft, version int64) (Invoice, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "begin invoice transaction")
	}
	id, err := create(ctx, tx, draft, version)
	if err != nil {
		return Invoice{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back invoice transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, apperr.Wrap(err, "commit invoice transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, draft Draft, version int64) (Invoice, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Invoice{}, apperr.Wrap(err, "begin invoice transaction")
	}
	if err := update(ctx, tx, id, draft, version); err != nil {
		return Invoice{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back invoice transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Invoice{}, apperr.Wrap(err, "commit invoice transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return apperr.Wrap(err, "begin invoice transaction")
	}
	if err := remove(ctx, tx, id); err != nil {
		return errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back invoice transaction"))
	}
	return apperr.Wrap(tx.Commit(), "commit invoice transaction")
}

func create(ctx context.Context, tx *sqlx.Tx, draft Draft, version int64) (int64, error) {
	var fields []apperr.FieldError
	if version != 0 {
		fields = append(fields, apperr.FieldError{Location: "body.version", Code: apperr.FieldInvalid})
	}
	source, err := lockSource(ctx, tx, draft.OrderID)
	if err != nil {
		return 0, err
	}
	if source.found && !source.Open {
		return 0, apperr.New(apperr.ErrOrderNotOpen, "order is cancelled or closed")
	}
	if draft.OrderID != nil && !source.found {
		fields = append(fields, apperr.FieldError{Location: orderLocation, Code: apperr.FieldInvalid})
	}
	next, err := prepare(ctx, tx, draft, stored{}, source, fields)
	if err != nil {
		return 0, err
	}
	next.header.OrderID = draft.OrderID
	query, args, err := tx.BindNamed(insertInvoice, next.header)
	if err != nil {
		return 0, apperr.Wrap(err, "bind new invoice")
	}
	if err := tx.GetContext(ctx, &next.header.ID, query, args...); err != nil {
		return 0, apperr.Wrap(err, "store invoice")
	}
	statements := documentline.Statements{Delete: deleteLines, Update: updateLines, Insert: insertLines}
	return next.header.ID, documentline.Write(ctx, tx, statements, next.header.ID, next.lines)
}

func update(ctx context.Context, tx *sqlx.Tx, id int64, draft Draft, version int64) error {
	source, err := lockSourceOf(ctx, tx, id)
	if err != nil {
		return err
	}
	current, err := lockStored(ctx, tx, id, version)
	if err != nil {
		return err
	}
	var fields []apperr.FieldError
	ordered := current.header.OrderID
	if (draft.OrderID == nil) != (ordered == nil) || (ordered != nil && *draft.OrderID != *ordered) {
		fields = append(fields, apperr.FieldError{Location: orderLocation, Code: apperr.FieldInvalid})
	}
	next, err := prepare(ctx, tx, draft, current, source, fields)
	if err != nil {
		return err
	}
	next.header.ID = id
	if _, err := tx.NamedExecContext(ctx, updateInvoice, next.header); err != nil {
		return apperr.Wrap(err, "store invoice")
	}
	statements := documentline.Statements{Delete: deleteLines, Update: updateLines, Insert: insertLines}
	return documentline.Write(ctx, tx, statements, id, next.lines)
}

func remove(ctx context.Context, tx *sqlx.Tx, id int64) error {
	if _, err := lockSourceOf(ctx, tx, id); err != nil {
		return err
	}
	result, err := tx.NamedExecContext(ctx, deleteInvoice, header{ID: id})
	if err != nil {
		return apperr.Wrap(err, "delete invoice")
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return apperr.Wrap(err, "count deleted invoices")
	}
	if deleted == 0 {
		return apperr.New(apperr.ErrNotFound, "no such invoice")
	}
	return nil
}

func lockSourceOf(ctx context.Context, tx *sqlx.Tx, id int64) (sourceOrder, error) {
	query, args, err := tx.BindNamed(selectInvoiceOrder, header{ID: id})
	if err != nil {
		return sourceOrder{}, apperr.Wrap(err, "bind invoice order")
	}
	var orderID *int64
	err = tx.GetContext(ctx, &orderID, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return sourceOrder{}, apperr.New(apperr.ErrNotFound, "no such invoice")
	}
	if err != nil {
		return sourceOrder{}, apperr.Wrap(err, "read invoice order")
	}
	return lockSource(ctx, tx, orderID)
}

func lockSource(ctx context.Context, tx *sqlx.Tx, orderID *int64) (sourceOrder, error) {
	if orderID == nil {
		return sourceOrder{}, nil
	}
	source := sourceOrder{ID: *orderID}
	query, args, err := tx.BindNamed(lockOrder, source)
	if err != nil {
		return sourceOrder{}, apperr.Wrap(err, "bind source order lock")
	}
	err = tx.GetContext(ctx, &source, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return sourceOrder{}, nil
	}
	if err != nil {
		return sourceOrder{}, apperr.Wrap(err, "lock source order")
	}
	query, args, err = tx.BindNamed(selectOrderLines, source)
	if err != nil {
		return sourceOrder{}, apperr.Wrap(err, "bind source order lines")
	}
	var lines []orderLine
	if err := tx.SelectContext(ctx, &lines, query, args...); err != nil {
		return sourceOrder{}, apperr.Wrap(err, "read source order lines")
	}
	source.found = true
	source.lines = make(map[int64]orderLine, len(lines))
	for _, line := range lines {
		source.lines[line.ID] = line
	}
	return source, nil
}

func lockStored(ctx context.Context, tx *sqlx.Tx, id, version int64) (stored, error) {
	query, args, err := tx.BindNamed(lockInvoice, header{ID: id})
	if err != nil {
		return stored{}, apperr.Wrap(err, "bind invoice lock")
	}
	var current stored
	err = tx.GetContext(ctx, &current.header, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return stored{}, apperr.New(apperr.ErrNotFound, "no such invoice")
	}
	if err != nil {
		return stored{}, apperr.Wrap(err, "lock invoice")
	}
	if current.header.Version != version {
		return stored{}, apperr.New(apperr.ErrOutdated, "invoice changed since it was loaded")
	}
	query, args, err = tx.BindNamed(selectLineKeys, current.header)
	if err != nil {
		return stored{}, apperr.Wrap(err, "bind invoice line keys")
	}
	var lines []storedLine
	if err := tx.SelectContext(ctx, &lines, query, args...); err != nil {
		return stored{}, apperr.Wrap(err, "read invoice line keys")
	}
	current.keys = make(map[int64]documentline.Key, len(lines))
	current.held = make(map[int64]amount.Quantity, len(lines))
	for _, line := range lines {
		current.keys[line.ID] = line.Key
		if line.OrderLineID != nil {
			current.held[*line.OrderLineID] = line.Quantity
		}
	}
	return current, nil
}

func prepare(ctx context.Context, tx *sqlx.Tx, draft Draft, current stored, source sourceOrder,
	fields []apperr.FieldError,
) (prepared, error) {
	next, invalid := toHeader(draft)
	fields = append(fields, invalid...)

	refused, err := checkCustomer(ctx, tx, next, current.header, source)
	if err != nil {
		return prepared{}, err
	}
	fields = append(fields, refused...)

	checked, err := checkLines(ctx, tx, draft, current, source)
	if err != nil {
		return prepared{}, err
	}
	fields = append(fields, checked.Fields...)
	if len(fields) > 0 {
		return prepared{}, apperr.NewValidation("invalid invoice", fields)
	}

	totals, err := checked.Calculate()
	if err != nil {
		return prepared{}, err
	}
	next.GrossCents = totals.GrossCents
	return prepared{header: next, lines: checked.Records}, nil
}

func checkLines(ctx context.Context, tx *sqlx.Tx, draft Draft, current stored,
	source sourceOrder,
) (documentline.Checked, error) {
	drafts := make([]documentline.Draft, 0, len(draft.Lines))
	sources := make([]documentline.Key, len(draft.Lines))
	for index, line := range draft.Lines {
		drafts = append(drafts, line.Draft)
		if line.OrderLineID != nil {
			sources[index] = source.lines[*line.OrderLineID].Key
		}
	}
	checked, err := documentline.Check(ctx, tx, drafts, current.keys, sources)
	if err != nil {
		return documentline.Checked{}, err
	}
	for index, line := range draft.Lines {
		checked.Records[index].OrderLineID = line.OrderLineID
	}
	if source.found && !source.Open && grows(checked.Records, source, current.held) {
		return documentline.Checked{}, apperr.New(apperr.ErrOrderNotOpen, "order is cancelled or closed")
	}
	if draft.OrderID == nil || source.found {
		checked.Fields = append(checked.Fields, checkLinks(checked.Records, source, current.held, checked.Fields)...)
	}
	return checked, nil
}

func checkCustomer(ctx context.Context, tx *sqlx.Tx, next, current header,
	source sourceOrder,
) ([]apperr.FieldError, error) {
	refused := []apperr.FieldError{{Location: customerLocation, Code: apperr.FieldInvalid}}
	if source.found {
		if next.CustomerID != source.CustomerID {
			return refused, nil
		}
		return nil, nil
	}
	usable, err := customer.LockUsable(ctx, tx, next.CustomerID, current.CustomerID)
	if err != nil || usable {
		return nil, err
	}
	return refused, nil
}

func toHeader(draft Draft) (header, []apperr.FieldError) {
	next := header{
		CustomerID: draft.CustomerID,
		Date:       draft.Date,
		DueDate:    draft.DueDate,
		Notes:      strings.TrimSpace(draft.Notes),
	}
	var fields []apperr.FieldError
	date, err := time.Parse(time.DateOnly, draft.Date)
	switch {
	case err != nil:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldInvalid})
	case draft.Date < documentline.FirstDate || draft.Date > documentline.LastDate:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldOutOfRange})
	}
	due, dueErr := time.Parse(time.DateOnly, draft.DueDate)
	switch {
	case dueErr != nil || (err == nil && due.Before(date)):
		fields = append(fields, apperr.FieldError{Location: dueLocation, Code: apperr.FieldInvalid})
	case draft.DueDate > documentline.LastDate:
		fields = append(fields, apperr.FieldError{Location: dueLocation, Code: apperr.FieldOutOfRange})
	}
	return next, fields
}

func grows(records []documentline.Record, source sourceOrder, held map[int64]amount.Quantity) bool {
	for _, record := range records {
		if record.OrderLineID == nil {
			continue
		}
		if _, ordered := source.lines[*record.OrderLineID]; ordered && record.Quantity > held[*record.OrderLineID] {
			return true
		}
	}
	return false
}

func checkLinks(records []documentline.Record, source sourceOrder, held map[int64]amount.Quantity,
	known []apperr.FieldError,
) []apperr.FieldError {
	var fields []apperr.FieldError
	linked := make(map[int64]bool, len(records))
	for index, record := range records {
		if record.OrderLineID == nil {
			continue
		}
		location := pricing.LineLocation(index)
		line, ordered := source.lines[*record.OrderLineID]
		if !ordered || linked[line.ID] {
			fields = append(fields,
				apperr.FieldError{Location: location + ".order_line_id", Code: apperr.FieldInvalid})
			continue
		}
		linked[line.ID] = true
		product := apperr.FieldError{Location: location + ".product_id", Code: apperr.FieldInvalid}
		if !line.HasProduct(record.ProductID) && !slices.Contains(known, product) {
			fields = append(fields, product)
		}
		if record.Quantity > line.Quantity-line.Invoiced+held[line.ID] {
			fields = append(fields,
				apperr.FieldError{Location: location + ".quantity", Code: apperr.FieldMoreThanRemaining})
		}
	}
	return fields
}
