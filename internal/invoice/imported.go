package invoice

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
)

const importBatch = 5000

const (
	insertImportedDocuments = `INSERT INTO invoices (kind, customer_id, invoice_date, due_date, notes, gross_cents,
			number, year, number_mark, issued_at, imported_at, document)
		SELECT d.kind, d.customer_id, CAST(d.invoice_date AS date), CAST(NULLIF(d.due_date, '') AS date), d.notes,
			d.gross_cents, d.number, d.year, d.number_mark, now(), transaction_timestamp(), CAST(d.document AS jsonb)
		FROM unnest(CAST(:kinds AS text[]), CAST(:customer_ids AS bigint[]), CAST(:dates AS text[]),
			CAST(:due_dates AS text[]), CAST(:notes AS text[]), CAST(:gross_cents AS bigint[]),
			CAST(:numbers AS bigint[]), CAST(:years AS integer[]), CAST(:number_marks AS text[]),
			CAST(:documents AS text[]))
			AS d(kind, customer_id, invoice_date, due_date, notes, gross_cents, number, year, number_mark, document)
		RETURNING id, year, number, number_mark`
	insertImportedPayments = `INSERT INTO payments (invoice_id, paid_on, amount_cents, method, note)
		SELECT p.invoice_id, CAST(p.paid_on AS date), p.amount_cents, p.method, p.note
		FROM unnest(CAST(:ids AS bigint[]), CAST(:dates AS text[]), CAST(:amounts AS bigint[]),
			CAST(:methods AS text[]), CAST(:notes AS text[])) AS p(invoice_id, paid_on, amount_cents, method, note)`
	insertImportedPaidBack = `INSERT INTO credit_uses (credit_note_id, used_on, amount_cents, method, note)
		SELECT p.credit_note_id, CAST(p.used_on AS date), p.amount_cents, p.method, p.note
		FROM unnest(CAST(:ids AS bigint[]), CAST(:dates AS text[]), CAST(:amounts AS bigint[]),
			CAST(:methods AS text[]), CAST(:notes AS text[])) AS p(credit_note_id, used_on, amount_cents, method, note)`
	selectImportedSums = `SELECT i.year, count(*) AS documents, CAST(sum(i.gross_cents) AS bigint) AS gross_cents,
			CAST(coalesce(sum(p.paid_cents), 0) - coalesce(sum(u.used_cents), 0) AS bigint) AS paid_cents
		FROM invoices AS i
		LEFT JOIN (SELECT invoice_id, sum(amount_cents) AS paid_cents FROM payments GROUP BY invoice_id) AS p
			ON p.invoice_id = i.id
		LEFT JOIN (SELECT credit_note_id, sum(amount_cents) AS used_cents FROM credit_uses GROUP BY credit_note_id) AS u
			ON u.credit_note_id = i.id
		WHERE i.id = ANY(:ids)
		GROUP BY i.year
		ORDER BY i.year`
	insertImportedNumberings = `INSERT INTO numberings (mark, archived_at)
		SELECT DISTINCT ON (lower(w.mark)) w.mark, now()
		FROM unnest(CAST(:number_marks AS text[])) AS w(mark)
		WHERE NOT EXISTS (SELECT 1 FROM numberings AS n WHERE lower(n.mark) = lower(w.mark))
		ON CONFLICT DO NOTHING`
	selectImportedMarks = `SELECT DISTINCT w.mark AS asked, n.mark AS stored
		FROM unnest(CAST(:number_marks AS text[])) AS w(mark)
		JOIN numberings AS n ON lower(n.mark) = lower(w.mark)`
	selectTakenNumbers = `SELECT i.year, i.number, i.number_mark
		FROM invoices AS i
		JOIN unnest(CAST(:years AS integer[]), CAST(:numbers AS bigint[]), CAST(:number_marks AS text[]))
			AS w(year, number, number_mark)
			ON i.year = w.year AND i.number = w.number AND lower(i.number_mark) = lower(w.number_mark)
		ORDER BY i.year, i.number, i.number_mark`
	analyzeImported = `ANALYZE invoices, payments, credit_uses`
)

type Imported struct {
	Number

	Kind         Kind
	CustomerID   int64
	CustomerName string
	CustomerKind customer.Kind
	Date         string
	DueDate      string
	Notes        string
	GrossCents   amount.Money
	Settlement   *Settlement
}

type Settlement struct {
	Date        string
	AmountCents amount.Money
	Method      PaymentMethod
	Note        string
}

type ImportedSum struct {
	Year       int          `db:"year"`
	Documents  int          `db:"documents"`
	GrossCents amount.Money `db:"gross_cents"`
	PaidCents  amount.Money `db:"paid_cents"`
}

type numberColumns struct {
	Years       []int    `db:"years"`
	Numbers     []int64  `db:"numbers"`
	NumberMarks []string `db:"number_marks"`
}

type documentColumns struct {
	numberColumns

	Kinds       []string `db:"kinds"`
	CustomerIDs []int64  `db:"customer_ids"`
	Dates       []string `db:"dates"`
	DueDates    []string `db:"due_dates"`
	Notes       []string `db:"notes"`
	GrossCents  []int64  `db:"gross_cents"`
	Documents   []string `db:"documents"`
}

type settlementColumns struct {
	IDs     []int64  `db:"ids"`
	Dates   []string `db:"dates"`
	Amounts []int64  `db:"amounts"`
	Methods []string `db:"methods"`
	Notes   []string `db:"notes"`
}

type insertedDocument struct {
	Number

	ID int64 `db:"id"`
}

type importedMark struct {
	Asked  string `db:"asked"`
	Stored string `db:"stored"`
}

type idList struct {
	IDs []int64 `db:"ids"`
}

func TakenNumbers(ctx context.Context, tx *sqlx.Tx, wanted []Number) ([]Number, error) {
	var columns numberColumns
	for _, number := range wanted {
		columns.Years = append(columns.Years, number.Year)
		columns.Numbers = append(columns.Numbers, number.Number)
		columns.NumberMarks = append(columns.NumberMarks, number.Mark)
	}
	query, args, err := tx.BindNamed(selectTakenNumbers, columns)
	if err != nil {
		return nil, apperr.Wrap(err, "bind taken invoice numbers")
	}
	var taken []Number
	if err := tx.SelectContext(ctx, &taken, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read taken invoice numbers")
	}
	return taken, nil
}

func InsertImported(ctx context.Context, tx *sqlx.Tx, documents []Imported) ([]int64, error) {
	documents, err := linkNumberings(ctx, tx, documents)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(documents))
	for batch := range slices.Chunk(documents, importBatch) {
		inserted, err := insertImportedBatch(ctx, tx, batch)
		if err != nil {
			return nil, err
		}
		ids = append(ids, inserted...)
	}
	if _, err := tx.ExecContext(ctx, analyzeImported); err != nil {
		return nil, apperr.Wrap(err, "collect invoice statistics")
	}
	return ids, nil
}

func ImportedSums(ctx context.Context, tx *sqlx.Tx, ids []int64) ([]ImportedSum, error) {
	query, args, err := tx.BindNamed(selectImportedSums, idList{IDs: ids})
	if err != nil {
		return nil, apperr.Wrap(err, "bind imported invoice sums")
	}
	var sums []ImportedSum
	if err := tx.SelectContext(ctx, &sums, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read imported invoice sums")
	}
	return sums, nil
}

func linkNumberings(ctx context.Context, tx *sqlx.Tx, documents []Imported) ([]Imported, error) {
	var columns numberColumns
	for _, document := range documents {
		columns.NumberMarks = append(columns.NumberMarks, document.Mark)
	}
	if _, err := tx.NamedExecContext(ctx, insertImportedNumberings, columns); err != nil {
		return nil, apperr.Wrap(err, "store imported numberings")
	}
	query, args, err := tx.BindNamed(selectImportedMarks, columns)
	if err != nil {
		return nil, apperr.Wrap(err, "bind imported numberings")
	}
	var found []importedMark
	if err := tx.SelectContext(ctx, &found, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read imported numberings")
	}
	stored := make(map[string]string, len(found))
	for _, mark := range found {
		stored[mark.Asked] = mark.Stored
	}
	linked := slices.Clone(documents)
	for index := range linked {
		linked[index].Mark = stored[linked[index].Mark]
	}
	return linked, nil
}

func insertImportedBatch(ctx context.Context, tx *sqlx.Tx, documents []Imported) ([]int64, error) {
	columns, err := toDocumentColumns(documents)
	if err != nil {
		return nil, err
	}
	query, args, err := tx.BindNamed(insertImportedDocuments, columns)
	if err != nil {
		return nil, apperr.Wrap(err, "bind imported invoices")
	}
	var inserted []insertedDocument
	if err := tx.SelectContext(ctx, &inserted, query, args...); err != nil {
		return nil, apperr.Wrap(err, "store imported invoices")
	}
	ids := make([]int64, 0, len(inserted))
	byNumber := make(map[Number]int64, len(inserted))
	for _, document := range inserted {
		ids = append(ids, document.ID)
		byNumber[document.Number] = document.ID
	}
	var payments, paidBack settlementColumns
	for _, document := range documents {
		if document.Settlement == nil {
			continue
		}
		target := &payments
		if document.Kind == KindCreditNote {
			target = &paidBack
		}
		target.add(byNumber[document.Number], *document.Settlement)
	}
	if _, err := tx.NamedExecContext(ctx, insertImportedPayments, payments); err != nil {
		return nil, apperr.Wrap(err, "store imported payments")
	}
	if _, err := tx.NamedExecContext(ctx, insertImportedPaidBack, paidBack); err != nil {
		return nil, apperr.Wrap(err, "store imported paid back credit")
	}
	return ids, nil
}

func (c *settlementColumns) add(id int64, settlement Settlement) {
	c.IDs = append(c.IDs, id)
	c.Dates = append(c.Dates, settlement.Date)
	c.Amounts = append(c.Amounts, int64(settlement.AmountCents))
	c.Methods = append(c.Methods, string(settlement.Method))
	c.Notes = append(c.Notes, settlement.Note)
}

func toDocumentColumns(documents []Imported) (documentColumns, error) {
	var columns documentColumns
	for _, imported := range documents {
		encoded, err := json.Marshal(document{
			Customer: InvoiceCustomer{Kind: imported.CustomerKind, Name: imported.CustomerName},
			Lines:    []InvoiceLine{},
		})
		if err != nil {
			return documentColumns{}, apperr.Wrap(err, "encode imported invoice document")
		}
		columns.Kinds = append(columns.Kinds, string(imported.Kind))
		columns.CustomerIDs = append(columns.CustomerIDs, imported.CustomerID)
		columns.Dates = append(columns.Dates, imported.Date)
		columns.DueDates = append(columns.DueDates, imported.DueDate)
		columns.Notes = append(columns.Notes, imported.Notes)
		columns.GrossCents = append(columns.GrossCents, int64(imported.GrossCents))
		columns.Years = append(columns.Years, imported.Year)
		columns.Numbers = append(columns.Numbers, imported.Number.Number)
		columns.NumberMarks = append(columns.NumberMarks, imported.Mark)
		columns.Documents = append(columns.Documents, string(encoded))
	}
	return columns, nil
}
