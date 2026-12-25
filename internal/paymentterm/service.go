package paymentterm

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/defaultrow"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
)

const (
	descriptionIndex = "payment_terms_description_key"
	daysPerMonth     = 30
)

const (
	termColumns = `SELECT id, description, days, end_of_month, is_default, archived_at IS NOT NULL AS archived, version
		FROM payment_terms`
	selectTerms = termColumns + `
		WHERE :status = 'all' OR (archived_at IS NOT NULL) = (:status = 'archived')
		ORDER BY days, end_of_month, description COLLATE italian, id`
	selectTerm        = termColumns + ` WHERE id = :id`
	lockTerm          = selectTerm + " FOR UPDATE"
	selectAppliedTerm = termColumns + `
		WHERE CASE WHEN CAST(:id AS bigint) IS NULL THEN is_default ELSE id = CAST(:id AS bigint) END`
	lockArchived = `SELECT archived_at IS NOT NULL FROM payment_terms WHERE id = :id FOR SHARE`
	lockTerms    = `SELECT id, is_default, archived_at IS NOT NULL AS archived FROM payment_terms
		ORDER BY id FOR NO KEY UPDATE`
	clearDefaultTerm = `UPDATE payment_terms SET is_default = false, version = version + 1, updated_at = now()
		WHERE is_default`
	setDefaultTerm = `UPDATE payment_terms SET is_default = true, version = version + 1, updated_at = now()
		WHERE id = :id`
	insertTerm = `INSERT INTO payment_terms (description, days, end_of_month)
		VALUES (:description, :days, :end_of_month) RETURNING id`
	updateTerm = `UPDATE payment_terms SET description = :description, days = :days, end_of_month = :end_of_month,
			version = version + 1, updated_at = now()
		WHERE id = :id`
	archiveTerm = `UPDATE payment_terms SET archived_at = now(), version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NULL`
	restoreTerm = `UPDATE payment_terms SET archived_at = NULL, version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NOT NULL`
)

type PaymentTerm struct {
	ID          int64  `json:"id" db:"id"`
	Description string `json:"description" db:"description"`
	Days        int    `json:"days" db:"days"`
	EndOfMonth  bool   `json:"end_of_month" db:"end_of_month"`
	Default     bool   `json:"default" db:"is_default"`
	Archived    bool   `json:"archived" db:"archived"`
	Version     int64  `json:"version" db:"version"`
}

type Draft struct {
	Description string
	Days        int
	EndOfMonth  bool
}

func (t PaymentTerm) DueDate(from time.Time) time.Time {
	if !t.EndOfMonth {
		return from.AddDate(0, 0, t.Days)
	}
	monthAfter := from.Month() + time.Month(t.Days/daysPerMonth) + 1
	return time.Date(from.Year(), monthAfter, 0, 0, 0, 0, 0, from.Location())
}

type listFilter struct {
	Status httpapi.Status `db:"status"`
}

type appliedKey struct {
	ID *int64 `db:"id"`
}

func termDefaults() defaultrow.Statements {
	return defaultrow.Statements{LockAll: lockTerms, Clear: clearDefaultTerm, Set: setDefaultTerm}
}

type Service struct {
	db *sqlx.DB
}

func NewService(db *sqlx.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List(ctx context.Context, status httpapi.Status) ([]PaymentTerm, error) {
	query, args, err := s.db.BindNamed(selectTerms, listFilter{Status: status})
	if err != nil {
		return nil, apperr.Wrap(err, "bind payment terms")
	}
	terms := []PaymentTerm{}
	if err := s.db.SelectContext(ctx, &terms, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read payment terms")
	}
	return terms, nil
}

func (s *Service) Get(ctx context.Context, id int64) (PaymentTerm, error) {
	query, args, err := s.db.BindNamed(selectTerm, PaymentTerm{ID: id})
	if err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "bind payment term")
	}
	var term PaymentTerm
	err = s.db.GetContext(ctx, &term, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return PaymentTerm{}, apperr.New(apperr.ErrNotFound, "no such payment term")
	}
	if err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "read payment term")
	}
	return term, nil
}

func (s *Service) Applied(ctx context.Context, id *int64) (PaymentTerm, error) {
	query, args, err := s.db.BindNamed(selectAppliedTerm, appliedKey{ID: id})
	if err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "bind applied payment term")
	}
	var term PaymentTerm
	if err := s.db.GetContext(ctx, &term, query, args...); err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "read applied payment term")
	}
	return term, nil
}

func (s *Service) Create(ctx context.Context, draft Draft, version int64) (PaymentTerm, error) {
	term, fields := normalize(draft)
	if version != 0 {
		fields = append(fields, apperr.FieldError{Location: "body.version", Code: apperr.FieldInvalid})
	}
	if len(fields) > 0 {
		return PaymentTerm{}, apperr.NewValidation("invalid payment term", fields)
	}
	query, args, err := s.db.BindNamed(insertTerm, term)
	if err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "bind new payment term")
	}
	var id int64
	if err := s.db.GetContext(ctx, &id, query, args...); err != nil {
		return PaymentTerm{}, storeFailure(err)
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, draft Draft, version int64) (PaymentTerm, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "begin payment term transaction")
	}
	if err := update(ctx, tx, id, draft, version); err != nil {
		return PaymentTerm{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back payment term transaction"))
	}
	if err := tx.Commit(); err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "commit payment term transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Archive(ctx context.Context, id int64) (PaymentTerm, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "begin payment term transaction")
	}
	if err := archive(ctx, tx, id); err != nil {
		return PaymentTerm{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back payment term transaction"))
	}
	if err := tx.Commit(); err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "commit payment term transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Restore(ctx context.Context, id int64) (PaymentTerm, error) {
	if _, err := s.db.NamedExecContext(ctx, restoreTerm, PaymentTerm{ID: id}); err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "restore payment term")
	}
	return s.Get(ctx, id)
}

func (s *Service) SetDefault(ctx context.Context, id int64) (PaymentTerm, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "begin payment term transaction")
	}
	if err := defaultrow.Make(ctx, tx, termDefaults(), id); err != nil {
		return PaymentTerm{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back payment term transaction"))
	}
	if err := tx.Commit(); err != nil {
		return PaymentTerm{}, apperr.Wrap(err, "commit payment term transaction")
	}
	return s.Get(ctx, id)
}

func LockUsable(ctx context.Context, tx *sqlx.Tx, id int64, keptID *int64) (bool, error) {
	query, args, err := tx.BindNamed(lockArchived, PaymentTerm{ID: id})
	if err != nil {
		return false, apperr.Wrap(err, "bind payment term lock")
	}
	var archived bool
	err = tx.GetContext(ctx, &archived, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, apperr.Wrap(err, "lock payment term")
	}
	return !archived || (keptID != nil && *keptID == id), nil
}

func archive(ctx context.Context, tx *sqlx.Tx, id int64) error {
	if err := defaultrow.CheckArchivable(ctx, tx, termDefaults(), id); err != nil {
		return err
	}
	if _, err := tx.NamedExecContext(ctx, archiveTerm, PaymentTerm{ID: id}); err != nil {
		return apperr.Wrap(err, "archive payment term")
	}
	return nil
}

func update(ctx context.Context, tx *sqlx.Tx, id int64, draft Draft, version int64) error {
	query, args, err := tx.BindNamed(lockTerm, PaymentTerm{ID: id})
	if err != nil {
		return apperr.Wrap(err, "bind payment term lock")
	}
	var current PaymentTerm
	err = tx.GetContext(ctx, &current, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.ErrNotFound, "no such payment term")
	}
	if err != nil {
		return apperr.Wrap(err, "lock payment term")
	}
	if current.Version != version {
		return apperr.New(apperr.ErrOutdated, "payment term changed since it was loaded")
	}
	term, fields := normalize(draft)
	term.ID = id
	if len(fields) > 0 {
		return apperr.NewValidation("invalid payment term", fields)
	}
	if _, err := tx.NamedExecContext(ctx, updateTerm, term); err != nil {
		return storeFailure(err)
	}
	return nil
}

func storeFailure(err error) error {
	if postgres.IsUniqueViolation(err, descriptionIndex) {
		return apperr.NewValidation("payment term already exists",
			[]apperr.FieldError{{Location: "body.description", Code: apperr.FieldAlreadyUsed}})
	}
	return apperr.Wrap(err, "store payment term")
}

func normalize(draft Draft) (PaymentTerm, []apperr.FieldError) {
	term := PaymentTerm{
		Description: strings.TrimSpace(draft.Description), Days: draft.Days, EndOfMonth: draft.EndOfMonth,
	}
	var fields []apperr.FieldError
	if term.Description == "" {
		fields = append(fields, apperr.FieldError{Location: "body.description", Code: apperr.FieldRequired})
	}
	if term.EndOfMonth && term.Days%daysPerMonth != 0 {
		fields = append(fields, apperr.FieldError{Location: "body.days", Code: apperr.FieldInvalid})
	}
	return term, fields
}
