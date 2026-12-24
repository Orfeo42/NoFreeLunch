package spreadsheet

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/cashreceipt"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
)

const (
	onceIndex       = "imports_once"
	alreadyImported = "an import was already done"

	selectImported = `SELECT EXISTS (SELECT 1 FROM imports)`
	insertImport   = `INSERT INTO imports (file_sha256, customers, invoices, credit_notes, cash_receipts)
		VALUES (:file_sha256, :customers, :invoices, :credit_notes, :cash_receipts)`
)

type importRecord struct {
	FileSHA256   string `db:"file_sha256"`
	Customers    int    `db:"customers"`
	Invoices     int    `db:"invoices"`
	CreditNotes  int    `db:"credit_notes"`
	CashReceipts int    `db:"cash_receipts"`
}

type reading struct {
	skipped leftOut
	listed  []string
	sha256  string
	made    plan
}

type survey struct {
	done      bool
	taken     []invoice.Number
	customers matching
}

type Service struct {
	db     *sqlx.DB
	stocks *stock.Service
}

func NewService(db *sqlx.DB, stocks *stock.Service) *Service {
	return &Service{db: db, stocks: stocks}
}

func (s *Service) Import(ctx context.Context, file io.Reader, confirm bool, report io.Writer) error {
	read, err := s.read(file)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return apperr.Wrap(err, "begin import transaction")
	}
	found, err := preview(ctx, tx, read, report)
	if err == nil && confirm {
		err = store(ctx, tx, read, found.customers)
	}
	if err != nil || !confirm {
		if err := errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back import transaction")); err != nil {
			return err
		}
		_, err = io.WriteString(report, "\nDry run: nothing was written. Run again with --confirm to import.\n")
		return apperr.Wrap(err, "write import report")
	}
	if err := tx.Commit(); err != nil {
		return apperr.Wrap(err, "commit import transaction")
	}
	if _, err := io.WriteString(report, "\nImport done.\n"); err != nil {
		return apperr.Wrap(err, "write import report")
	}
	slog.LogAttrs(ctx, slog.LevelInfo, "spreadsheet imported", slog.Int("documents", len(read.made.documents)),
		slog.Int("cash_receipts", len(read.made.receipts)))
	return nil
}

func (s *Service) read(file io.Reader) (reading, error) {
	today, err := s.stocks.Today()
	if err != nil {
		return reading{}, err
	}
	digest := sha256.New()
	book, err := readWorkbook(io.TeeReader(file, digest), today.Year())
	if err != nil {
		return reading{}, err
	}
	made, err := toPlan(book, today.Format(time.DateOnly))
	if err != nil {
		return reading{}, err
	}
	return reading{
		skipped: book.leftOut, listed: book.customers, sha256: hex.EncodeToString(digest.Sum(nil)), made: made,
	}, nil
}

func preview(ctx context.Context, tx *sqlx.Tx, read reading, report io.Writer) (survey, error) {
	found, err := readSurvey(ctx, tx, read)
	if err != nil {
		return survey{}, err
	}
	if _, err := io.WriteString(report, toReport(read.made, read.skipped, found.customers, found.taken)); err != nil {
		return survey{}, apperr.Wrap(err, "write import report")
	}
	if found.done {
		return survey{}, apperr.New(apperr.ErrConflict, alreadyImported)
	}
	if len(found.taken) > 0 {
		return survey{}, apperr.New(apperr.ErrConflict, "invoice numbers of the file are already in the database")
	}
	return found, nil
}

func readSurvey(ctx context.Context, tx *sqlx.Tx, read reading) (survey, error) {
	var found survey
	if err := tx.GetContext(ctx, &found.done, selectImported); err != nil {
		return survey{}, apperr.Wrap(err, "look up earlier imports")
	}
	wanted := make([]invoice.Number, 0, len(read.made.documents))
	for _, document := range read.made.documents {
		if !found.done {
			wanted = append(wanted, document.Number)
		}
	}
	var err error
	found.taken, err = invoice.TakenNumbers(ctx, tx, wanted)
	if err != nil {
		return survey{}, err
	}
	existing, err := customer.ReadNames(ctx, tx)
	if err != nil {
		return survey{}, err
	}
	found.customers = matchCustomers(existing, read.listed, read.made.documents)
	return found, nil
}

func store(ctx context.Context, tx *sqlx.Tx, read reading, customers matching) error {
	if err := claim(ctx, tx, read, len(customers.created)); err != nil {
		return err
	}
	inserted, err := customer.InsertNamed(ctx, tx, customers.created)
	if err != nil {
		return err
	}
	for _, named := range inserted {
		customers.byKey[normalized(named.Name)] = named
	}
	for index := range read.made.documents {
		document := &read.made.documents[index]
		named := customers.byKey[normalized(document.CustomerName)]
		document.CustomerID, document.CustomerName, document.CustomerKind = named.ID, named.Name, named.Kind
	}
	documentIDs, err := invoice.InsertImported(ctx, tx, read.made.documents)
	if err != nil {
		return err
	}
	receiptIDs, err := cashreceipt.InsertImported(ctx, tx, read.made.receipts)
	if err != nil {
		return err
	}
	return verify(ctx, tx, read.made.years, documentIDs, receiptIDs)
}

func claim(ctx context.Context, tx *sqlx.Tx, read reading, customers int) error {
	record := importRecord{FileSHA256: read.sha256, Customers: customers, CashReceipts: len(read.made.receipts)}
	for _, year := range read.made.years {
		record.Invoices += year.invoices
		record.CreditNotes += year.creditNotes
	}
	_, err := tx.NamedExecContext(ctx, insertImport, record)
	if postgres.IsUniqueViolation(err, onceIndex) {
		return apperr.New(apperr.ErrConflict, alreadyImported)
	}
	return apperr.Wrap(err, "store import")
}

func verify(ctx context.Context, tx *sqlx.Tx, years []yearTotals, documentIDs, receiptIDs []int64) error {
	documents, err := invoice.ImportedSums(ctx, tx, documentIDs)
	if err != nil {
		return err
	}
	receipts, err := cashreceipt.ImportedSums(ctx, tx, receiptIDs)
	if err != nil {
		return err
	}
	storedDocuments := make(map[int]invoice.ImportedSum, len(documents))
	for _, sum := range documents {
		storedDocuments[sum.Year] = sum
	}
	storedReceipts := make(map[int]cashreceipt.ImportedSum, len(receipts))
	for _, sum := range receipts {
		storedReceipts[sum.Year] = sum
	}
	for _, year := range years {
		document := storedDocuments[year.year]
		document.Year = year.year
		receipt := storedReceipts[year.year]
		receipt.Year = year.year
		wantedDocument := invoice.ImportedSum{
			Year: year.year, Documents: year.invoices + year.creditNotes,
			GrossCents: year.invoicedCents, PaidCents: year.paidCents,
		}
		wantedReceipt := cashreceipt.ImportedSum{Year: year.year, Receipts: year.receipts, GrossCents: year.receiptCents}
		if document != wantedDocument || receipt != wantedReceipt {
			return apperr.New(apperr.ErrInternal, "stored totals differ from the file", slog.Int("year", year.year))
		}
	}
	return nil
}
