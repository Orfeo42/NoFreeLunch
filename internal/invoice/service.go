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
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
)

const (
	orderLocation    = "body.order_id"
	kindLocation     = "body.kind"
	creditedLocation = "body.credited_invoice_id"
	linesLocation    = "body.lines"
	customerLocation = "body.customer_id"
	dateLocation     = "body.date"
	dueLocation      = "body.due_date"
)

const (
	selectInvoiceKeys = `SELECT order_id, credited_invoice_id, kind FROM invoices WHERE id = :id`
	selectHeader      = `SELECT i.id, i.kind, i.order_id, i.credited_invoice_id, i.customer_id, i.version,
			i.gross_cents, to_char(i.invoice_date, 'YYYY-MM-DD') AS invoice_date, i.imported_at IS NOT NULL AS imported,
			` + statusColumn + ` AS status
		FROM invoices AS i WHERE i.id = :id`
	lockInvoice         = selectHeader + ` FOR UPDATE`
	lockCreditedInvoice = selectHeader + ` AND i.kind = 'invoice' FOR UPDATE`
	selectLineKeys      = `SELECT id, product_id, vat_rate_id, order_line_id, quantity
		FROM invoice_lines WHERE invoice_id = :id`

	insertInvoice = `INSERT INTO invoices (kind, order_id, credited_invoice_id, customer_id, invoice_date,
			due_date, notes, gross_cents)
		VALUES (:kind, :order_id, :credited_invoice_id, :customer_id, :invoice_date,
			:due_date, :notes, :gross_cents)
		RETURNING id`
	updateInvoice = `UPDATE invoices SET customer_id = :customer_id, invoice_date = :invoice_date,
			due_date = :due_date, notes = :notes,
			gross_cents = :gross_cents, version = version + 1, updated_at = now()
		WHERE id = :id`
	deleteInvoice = `DELETE FROM invoices WHERE id = :id`

	deleteLines = `DELETE FROM invoice_lines WHERE invoice_id = :owner_id AND NOT (id = ANY(:ids))`
	updateLines = `INSERT INTO invoice_lines (id, invoice_id, order_line_id, position, product_id, description,
			quantity, unit, net_unit_price, vat_rate_id, credited_line_id, returned)
		VALUES (:id, :owner_id, :order_line_id, :position, :product_id, :description,
			:quantity, :unit, :net_unit_price, :vat_rate_id, :credited_line_id, :returned)
		ON CONFLICT (id) DO UPDATE SET order_line_id = excluded.order_line_id, position = excluded.position,
			product_id = excluded.product_id, description = excluded.description, quantity = excluded.quantity,
			unit = excluded.unit, net_unit_price = excluded.net_unit_price, vat_rate_id = excluded.vat_rate_id,
			credited_line_id = excluded.credited_line_id, returned = excluded.returned`
	insertLines = `INSERT INTO invoice_lines (invoice_id, order_line_id, position, product_id, description,
			quantity, unit, net_unit_price, vat_rate_id, credited_line_id, returned)
		VALUES (:owner_id, :order_line_id, :position, :product_id, :description,
			:quantity, :unit, :net_unit_price, :vat_rate_id, :credited_line_id, :returned)`
)

type Action string

const (
	ActionCancel           Action = "cancel"
	ActionCreateCreditNote Action = "create_credit_note"
	ActionDelete           Action = "delete"
	ActionEdit             Action = "edit"
	ActionIssue            Action = "issue"
	ActionRecordPayment    Action = "record_payment"
	ActionUseCredit        Action = "use_credit"
)

type Draft struct {
	Kind              Kind
	CreditedInvoiceID *int64

	OrderID    *int64
	CustomerID int64
	Date       string
	DueDate    *string
	Notes      string
	Lines      []LineDraft
}

type LineDraft struct {
	documentline.Draft

	OrderLineID    *int64
	CreditedLineID *int64
	Returned       bool
}

type header struct {
	ID                int64  `db:"id"`
	Kind              Kind   `db:"kind"`
	CreditedInvoiceID *int64 `db:"credited_invoice_id"`

	OrderID    *int64       `db:"order_id"`
	CustomerID int64        `db:"customer_id"`
	Date       string       `db:"invoice_date"`
	DueDate    string       `db:"due_date"`
	Notes      string       `db:"notes"`
	GrossCents amount.Money `db:"gross_cents"`
	Version    int64        `db:"version"`
}

type lockedHeader struct {
	header

	Status   Status `db:"status"`
	Imported bool   `db:"imported"`
}

type sourceOrder struct {
	order.InvoicingState

	byID map[int64]order.LineProgress
}

type invoiceKeys struct {
	OrderID           *int64 `db:"order_id"`
	CreditedInvoiceID *int64 `db:"credited_invoice_id"`
	Kind              Kind   `db:"kind"`
}

type sources struct {
	order  sourceOrder
	credit creditSource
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
	linked map[int64]bool
}

type prepared struct {
	header header
	lines  []documentline.Record
}

type Service struct {
	db        *sqlx.DB
	customers *customer.Service
	settings  *settings.Service
	stocks    *stock.Service
}

func NewService(db *sqlx.DB, customers *customer.Service, settingsService *settings.Service,
	stocks *stock.Service,
) *Service {
	return &Service{db: db, customers: customers, settings: settingsService, stocks: stocks}
}

func (s *Service) Create(ctx context.Context, draft Draft, version int64) (Invoice, error) {
	draft, err := s.fillDueDate(ctx, draft)
	if err != nil {
		return Invoice{}, err
	}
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
	draft, err := s.fillDueDate(ctx, draft)
	if err != nil {
		return Invoice{}, err
	}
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
	next, err := prepareNew(ctx, tx, draft, fields)
	if err != nil {
		return 0, err
	}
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

func prepareNew(ctx context.Context, tx *sqlx.Tx, draft Draft, fields []apperr.FieldError) (prepared, error) {
	var orderID, creditedID *int64
	if draft.Kind == KindCreditNote {
		creditedID = draft.CreditedInvoiceID
	} else {
		orderID = draft.OrderID
	}
	from, err := lockSources(ctx, tx, orderID, creditedID)
	if err != nil {
		return prepared{}, err
	}
	source := from.order
	if source.Found && !source.Open {
		return prepared{}, apperr.New(apperr.ErrOrderNotOpen, "order is cancelled or closed")
	}
	if draft.OrderID != nil && !source.Found {
		fields = append(fields, apperr.FieldError{Location: orderLocation, Code: apperr.FieldInvalid})
	}
	next, err := prepare(ctx, tx, draft, stored{}, from, fields)
	if err != nil {
		return prepared{}, err
	}
	if source.Found && !source.Invoiceable {
		return prepared{}, apperr.NewValidation("nothing left to invoice",
			[]apperr.FieldError{{Location: linesLocation, Code: apperr.FieldMoreThanRemaining}})
	}
	next.header.OrderID = draft.OrderID
	return next, nil
}

func update(ctx context.Context, tx *sqlx.Tx, id int64, draft Draft, version int64) error {
	from, err := lockSourcesOf(ctx, tx, id)
	if err != nil {
		return err
	}
	current, err := lockStored(ctx, tx, id, version)
	if err != nil {
		return err
	}
	draft, fields := keepOrigin(draft, current.header)
	ordered := current.header.OrderID
	if (draft.OrderID == nil) != (ordered == nil) || (ordered != nil && *draft.OrderID != *ordered) {
		fields = append(fields, apperr.FieldError{Location: orderLocation, Code: apperr.FieldInvalid})
	}
	next, err := prepare(ctx, tx, draft, current, from, fields)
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

func keepOrigin(draft Draft, current header) (Draft, []apperr.FieldError) {
	var fields []apperr.FieldError
	if draft.Kind != current.Kind {
		fields = append(fields, apperr.FieldError{Location: kindLocation, Code: apperr.FieldInvalid})
		draft.Kind = current.Kind
	}
	asked, kept := draft.CreditedInvoiceID, current.CreditedInvoiceID
	if (asked == nil) != (kept == nil) || (kept != nil && *asked != *kept) {
		fields = append(fields, apperr.FieldError{Location: creditedLocation, Code: apperr.FieldInvalid})
		draft.CreditedInvoiceID = kept
	}
	return draft, fields
}

func remove(ctx context.Context, tx *sqlx.Tx, id int64) error {
	if _, err := lockSourcesOf(ctx, tx, id); err != nil {
		return err
	}
	current, err := lockHeader(ctx, tx, id)
	if err != nil {
		return err
	}
	if current.Status != StatusDraft {
		return apperr.New(apperr.ErrInvoiceNotDraft, "invoice is not a draft")
	}
	if _, err := tx.NamedExecContext(ctx, deleteInvoice, current); err != nil {
		return apperr.Wrap(err, "delete invoice")
	}
	return nil
}

func actions(shown Invoice, creditable, creditedCancelled bool) []Action {
	if shown.Status == StatusCancelled {
		return []Action{}
	}
	if shown.Status == StatusDraft {
		if creditedCancelled {
			return []Action{ActionDelete}
		}
		return []Action{ActionDelete, ActionEdit, ActionIssue}
	}
	allowed := []Action{}
	if shown.CancelBlock == nil {
		allowed = append(allowed, ActionCancel)
	}
	if creditable {
		allowed = append(allowed, ActionCreateCreditNote)
	}
	switch {
	case shown.OwedCents > 0:
		allowed = append(allowed, ActionRecordPayment)
	case shown.OwedCents < 0:
		allowed = append(allowed, ActionUseCredit)
	}
	return allowed
}

func lockSourcesOf(ctx context.Context, tx *sqlx.Tx, id int64) (sources, error) {
	keys, err := readInvoiceKeys(ctx, tx, id)
	if err != nil {
		return sources{}, err
	}
	return lockSources(ctx, tx, keys.OrderID, keys.CreditedInvoiceID)
}

func lockSources(ctx context.Context, tx *sqlx.Tx, orderID, creditedID *int64) (sources, error) {
	ordered, err := lockSource(ctx, tx, orderID)
	if err != nil {
		return sources{}, err
	}
	credit, err := lockCreditSource(ctx, tx, creditedID)
	if err != nil {
		return sources{}, err
	}
	if credit.Imported {
		credit = creditSource{}
	}
	return sources{order: ordered, credit: credit}, nil
}

func readInvoiceKeys(ctx context.Context, tx *sqlx.Tx, id int64) (invoiceKeys, error) {
	query, args, err := tx.BindNamed(selectInvoiceKeys, header{ID: id})
	if err != nil {
		return invoiceKeys{}, apperr.Wrap(err, "bind invoice keys")
	}
	var keys invoiceKeys
	err = tx.GetContext(ctx, &keys, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return invoiceKeys{}, apperr.New(apperr.ErrNotFound, "no such invoice")
	}
	if err != nil {
		return invoiceKeys{}, apperr.Wrap(err, "read invoice keys")
	}
	return keys, nil
}

func lockSource(ctx context.Context, tx *sqlx.Tx, orderID *int64) (sourceOrder, error) {
	if orderID == nil {
		return sourceOrder{}, nil
	}
	state, err := order.LockForInvoicing(ctx, tx, *orderID)
	if err != nil {
		return sourceOrder{}, err
	}
	source := sourceOrder{InvoicingState: state, byID: make(map[int64]order.LineProgress, len(state.Lines))}
	for _, line := range state.Lines {
		source.byID[line.ID] = line
	}
	return source, nil
}

func lockHeader(ctx context.Context, tx *sqlx.Tx, id int64) (lockedHeader, error) {
	return readHeader(ctx, tx, lockInvoice, id)
}

func readHeader(ctx context.Context, tx *sqlx.Tx, statement string, id int64) (lockedHeader, error) {
	query, args, err := tx.BindNamed(statement, header{ID: id})
	if err != nil {
		return lockedHeader{}, apperr.Wrap(err, "bind invoice")
	}
	var current lockedHeader
	err = tx.GetContext(ctx, &current, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return lockedHeader{}, apperr.New(apperr.ErrNotFound, "no such invoice")
	}
	if err != nil {
		return lockedHeader{}, apperr.Wrap(err, "read invoice")
	}
	return current, nil
}

func lockStored(ctx context.Context, tx *sqlx.Tx, id, version int64) (stored, error) {
	locked, err := lockHeader(ctx, tx, id)
	if err != nil {
		return stored{}, err
	}
	if locked.Version != version {
		return stored{}, apperr.New(apperr.ErrOutdated, "invoice changed since it was loaded")
	}
	return readDraftLines(ctx, tx, locked)
}

func readDraftLines(ctx context.Context, tx *sqlx.Tx, locked lockedHeader) (stored, error) {
	if locked.Status != StatusDraft {
		return stored{}, apperr.New(apperr.ErrInvoiceNotDraft, "invoice is not a draft")
	}
	current := stored{header: locked.header}
	query, args, err := tx.BindNamed(selectLineKeys, current.header)
	if err != nil {
		return stored{}, apperr.Wrap(err, "bind invoice line keys")
	}
	var lines []storedLine
	if err := tx.SelectContext(ctx, &lines, query, args...); err != nil {
		return stored{}, apperr.Wrap(err, "read invoice line keys")
	}
	current.keys = make(map[int64]documentline.Key, len(lines))
	current.held = make(map[int64]amount.Quantity, len(lines))
	current.linked = make(map[int64]bool, len(lines))
	for _, line := range lines {
		current.keys[line.ID] = line.Key
		if line.OrderLineID != nil {
			current.held[*line.OrderLineID] = line.Quantity
			current.linked[line.ID] = true
		}
	}
	return current, nil
}

func prepare(ctx context.Context, tx *sqlx.Tx, draft Draft, current stored, from sources,
	fields []apperr.FieldError,
) (prepared, error) {
	next, invalid := toHeader(draft)
	fields = append(fields, invalid...)
	fields = append(fields, checkCredited(next, from.credit)...)

	refused, err := checkCustomer(ctx, tx, next, current.header, from)
	if err != nil {
		return prepared{}, err
	}
	fields = append(fields, refused...)

	checked, err := checkLines(ctx, tx, draft, current, from)
	if err != nil {
		return prepared{}, err
	}
	fields = append(fields, checked.Fields...)
	fields = append(fields, checkKept(draft.Lines, current.linked)...)
	if len(fields) > 0 {
		return prepared{}, apperr.NewValidation("invalid invoice", fields)
	}

	totals, err := checked.Calculate()
	if err != nil {
		return prepared{}, err
	}
	if from.credit.Found {
		totals = from.credit.limitVAT(totals)
	}
	next.GrossCents = totals.GrossCents
	if next.Kind == KindCreditNote {
		next.GrossCents = -totals.GrossCents
	}
	return prepared{header: next, lines: checked.Records}, nil
}

func checkLines(ctx context.Context, tx *sqlx.Tx, draft Draft, current stored,
	from sources,
) (documentline.Checked, error) {
	source := from.order
	drafts := make([]documentline.Draft, 0, len(draft.Lines))
	for _, line := range draft.Lines {
		drafts = append(drafts, line.Draft)
	}
	checked, err := documentline.Check(ctx, tx, drafts, current.keys, sourceKeys(draft.Lines, from))
	if err != nil {
		return documentline.Checked{}, err
	}
	for index, line := range draft.Lines {
		checked.Records[index].OrderLineID = line.OrderLineID
		checked.Records[index].CreditedLineID = line.CreditedLineID
		checked.Records[index].Returned = line.Returned
	}
	checked.Fields = append(checked.Fields, checkReturned(draft.Kind, checked.Records)...)
	checked.Fields = append(checked.Fields, checkCreditLines(draft, checked.Records, from.credit, checked.Fields)...)
	if source.Found && !source.Open && grows(checked.Records, source, current.held) {
		return documentline.Checked{}, apperr.New(apperr.ErrOrderNotOpen, "order is cancelled or closed")
	}
	if draft.OrderID == nil || source.Found {
		checked.Fields = append(checked.Fields, checkLinks(checked.Records, source, current.held, checked.Fields)...)
	}
	return checked, nil
}

func sourceKeys(lines []LineDraft, from sources) []documentline.Key {
	keys := make([]documentline.Key, len(lines))
	for index, line := range lines {
		if line.OrderLineID != nil {
			keys[index] = from.order.byID[*line.OrderLineID].Key
		}
		if line.CreditedLineID != nil && from.credit.Found {
			keys[index] = from.credit.byID[*line.CreditedLineID].Key
		}
	}
	return keys
}

func checkCustomer(ctx context.Context, tx *sqlx.Tx, next, current header,
	from sources,
) ([]apperr.FieldError, error) {
	refused := []apperr.FieldError{{Location: customerLocation, Code: apperr.FieldInvalid}}
	if from.order.Found {
		if next.CustomerID != from.order.CustomerID {
			return refused, nil
		}
		return nil, nil
	}
	if from.credit.Found {
		if next.CustomerID != from.credit.CustomerID {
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
		Kind:              draft.Kind,
		CreditedInvoiceID: draft.CreditedInvoiceID,
		CustomerID:        draft.CustomerID,
		Date:              draft.Date,
		Notes:             strings.TrimSpace(draft.Notes),
	}
	var fields []apperr.FieldError
	_, err := time.Parse(time.DateOnly, draft.Date)
	switch {
	case err != nil:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldInvalid})
	case draft.Date < documentline.FirstDate || draft.Date > documentline.LastDate:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldOutOfRange})
	}
	if draft.Kind == KindCreditNote {
		next.DueDate = draft.Date
		if draft.DueDate != nil {
			fields = append(fields, apperr.FieldError{Location: dueLocation, Code: apperr.FieldInvalid})
		}
		return next, fields
	}
	if draft.DueDate == nil {
		return next, fields
	}
	next.DueDate = *draft.DueDate
	return next, append(fields, checkDueDate(draft.Date, next.DueDate)...)
}

func checkDueDate(date, due string) []apperr.FieldError {
	parsed, err := time.Parse(time.DateOnly, due)
	from, dateErr := time.Parse(time.DateOnly, date)
	switch {
	case err != nil || (dateErr == nil && parsed.Before(from)):
		return []apperr.FieldError{{Location: dueLocation, Code: apperr.FieldInvalid}}
	case due > documentline.LastDate:
		return []apperr.FieldError{{Location: dueLocation, Code: apperr.FieldOutOfRange}}
	}
	return nil
}

func checkKept(lines []LineDraft, linked map[int64]bool) []apperr.FieldError {
	var fields []apperr.FieldError
	for index, line := range lines {
		if line.OrderLineID == nil && line.ID != nil && linked[*line.ID] {
			fields = append(fields,
				apperr.FieldError{Location: pricing.LineLocation(index) + ".order_line_id", Code: apperr.FieldInvalid})
		}
	}
	return fields
}

func grows(records []documentline.Record, source sourceOrder, held map[int64]amount.Quantity) bool {
	for _, record := range records {
		if record.OrderLineID == nil {
			continue
		}
		line, ordered := source.byID[*record.OrderLineID]
		if ordered && record.Quantity > available(line, source.Open, held[line.ID]) {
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
		line, ordered := source.byID[*record.OrderLineID]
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
		if record.Quantity > available(line, source.Open, held[line.ID]) {
			fields = append(fields,
				apperr.FieldError{Location: location + ".quantity", Code: apperr.FieldMoreThanRemaining})
		}
	}
	return fields
}
