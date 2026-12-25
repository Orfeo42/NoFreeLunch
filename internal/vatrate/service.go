package vatrate

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/defaultrow"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
)

const activeRateIndex = "vat_rates_active_key"

const (
	selectRates = `SELECT id, percentage, description, exemption_reason, archived_at IS NOT NULL AS archived, version,
			is_default
		FROM vat_rates
		WHERE :status = 'all' OR (archived_at IS NOT NULL) = (:status = 'archived')
		ORDER BY percentage DESC, description COLLATE italian, id`
	selectRate = `SELECT id, percentage, description, exemption_reason, archived_at IS NOT NULL AS archived, version,
			is_default
		FROM vat_rates WHERE id = :id`
	lockRate  = selectRate + " FOR UPDATE"
	lockRates = `SELECT id, is_default, archived_at IS NOT NULL AS archived FROM vat_rates
		ORDER BY id FOR NO KEY UPDATE`
	clearDefaultRate = `UPDATE vat_rates SET is_default = false, version = version + 1, updated_at = now()
		WHERE is_default`
	setDefaultRate = `UPDATE vat_rates SET is_default = true, version = version + 1, updated_at = now()
		WHERE id = :id`
	insertRate = `INSERT INTO vat_rates (percentage, description, exemption_reason)
		VALUES (:percentage, :description, :exemption_reason)
		RETURNING id`
	updateRate = `UPDATE vat_rates SET percentage = :percentage, description = :description,
			exemption_reason = :exemption_reason, version = version + 1, updated_at = now()
		WHERE id = :id`
	archiveRate = `UPDATE vat_rates SET archived_at = now(), version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NULL`
	restoreRate = `UPDATE vat_rates SET archived_at = NULL, version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NOT NULL`
	selectRateInUse = `SELECT EXISTS (SELECT 1 FROM products WHERE vat_rate_id = :id)
		OR EXISTS (SELECT 1 FROM order_lines WHERE vat_rate_id = :id)
		OR EXISTS (SELECT 1 FROM invoice_lines WHERE vat_rate_id = :id)
		OR EXISTS (SELECT 1 FROM cash_receipts WHERE vat_rate_id = :id)`
)

type VatRate struct {
	ID              int64             `json:"id" db:"id"`
	Percentage      amount.Percentage `json:"percentage" db:"percentage"`
	Description     string            `json:"description" db:"description"`
	ExemptionReason string            `json:"exemption_reason" db:"exemption_reason"`
	Archived        bool              `json:"archived" db:"archived"`
	Version         int64             `json:"version" db:"version"`
}

type ManagedVatRate struct {
	VatRate

	Default bool `json:"default" db:"is_default"`
}

func rateDefaults() defaultrow.Statements {
	return defaultrow.Statements{LockAll: lockRates, Clear: clearDefaultRate, Set: setDefaultRate}
}

type Draft struct {
	Percentage      string
	Description     string
	ExemptionReason string
}

type listFilter struct {
	Status httpapi.Status `db:"status"`
}

type Service struct {
	db *sqlx.DB
}

func NewService(db *sqlx.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List(ctx context.Context, status httpapi.Status) ([]ManagedVatRate, error) {
	query, args, err := s.db.BindNamed(selectRates, listFilter{Status: status})
	if err != nil {
		return nil, apperr.Wrap(err, "bind vat rates")
	}
	rates := []ManagedVatRate{}
	if err := s.db.SelectContext(ctx, &rates, query, args...); err != nil {
		return nil, apperr.Wrap(err, "read vat rates")
	}
	return rates, nil
}

func (s *Service) Get(ctx context.Context, id int64) (ManagedVatRate, error) {
	query, args, err := s.db.BindNamed(selectRate, VatRate{ID: id})
	if err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "bind vat rate")
	}
	var rate ManagedVatRate
	err = s.db.GetContext(ctx, &rate, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return ManagedVatRate{}, apperr.New(apperr.ErrNotFound, "no such vat rate")
	}
	if err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "read vat rate")
	}
	return rate, nil
}

func (s *Service) Create(ctx context.Context, draft Draft, version int64) (ManagedVatRate, error) {
	rate, fields := normalize(draft)
	if version != 0 {
		fields = append(fields, apperr.FieldError{Location: "body.version", Code: apperr.FieldInvalid})
	}
	if len(fields) > 0 {
		return ManagedVatRate{}, apperr.NewValidation("invalid vat rate", fields)
	}
	query, args, err := s.db.BindNamed(insertRate, rate)
	if err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "bind new vat rate")
	}
	var id int64
	if err := s.db.GetContext(ctx, &id, query, args...); err != nil {
		return ManagedVatRate{}, storeFailure(err, "store vat rate")
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, draft Draft, version int64) (ManagedVatRate, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "begin vat rate transaction")
	}
	if err := update(ctx, tx, id, draft, version); err != nil {
		return ManagedVatRate{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back vat rate transaction"))
	}
	if err := tx.Commit(); err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "commit vat rate transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Archive(ctx context.Context, id int64) (ManagedVatRate, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "begin vat rate transaction")
	}
	if err := archive(ctx, tx, id); err != nil {
		return ManagedVatRate{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back vat rate transaction"))
	}
	if err := tx.Commit(); err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "commit vat rate transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Restore(ctx context.Context, id int64) (ManagedVatRate, error) {
	if _, err := s.db.NamedExecContext(ctx, restoreRate, VatRate{ID: id}); err != nil {
		return ManagedVatRate{}, storeFailure(err, "restore vat rate")
	}
	return s.Get(ctx, id)
}

func (s *Service) SetDefault(ctx context.Context, id int64) (ManagedVatRate, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "begin vat rate transaction")
	}
	if err := defaultrow.Make(ctx, tx, rateDefaults(), id); err != nil {
		return ManagedVatRate{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back vat rate transaction"))
	}
	if err := tx.Commit(); err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "commit vat rate transaction")
	}
	return s.Get(ctx, id)
}

func archive(ctx context.Context, tx *sqlx.Tx, id int64) error {
	if err := defaultrow.CheckArchivable(ctx, tx, rateDefaults(), id); err != nil {
		return err
	}
	if _, err := tx.NamedExecContext(ctx, archiveRate, VatRate{ID: id}); err != nil {
		return apperr.Wrap(err, "archive vat rate")
	}
	return nil
}

func update(ctx context.Context, tx *sqlx.Tx, id int64, draft Draft, version int64) error {
	current, err := lockCurrent(ctx, tx, id, version)
	if err != nil {
		return err
	}
	rate, fields := normalize(draft)
	rate.ID = id
	percentage, code := amount.ParsePercentage(draft.Percentage)
	if code == "" && percentage != current.Percentage {
		used, err := isUsed(ctx, tx, rate)
		if err != nil {
			return err
		}
		if used {
			fields = append(fields, apperr.FieldError{Location: "body.percentage", Code: apperr.FieldInUse})
		}
	}
	if len(fields) > 0 {
		return apperr.NewValidation("invalid vat rate", fields)
	}
	if _, err := tx.NamedExecContext(ctx, updateRate, rate); err != nil {
		return storeFailure(err, "store vat rate")
	}
	return nil
}

func lockCurrent(ctx context.Context, tx *sqlx.Tx, id, version int64) (ManagedVatRate, error) {
	query, args, err := tx.BindNamed(lockRate, VatRate{ID: id})
	if err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "bind vat rate lock")
	}
	var current ManagedVatRate
	err = tx.GetContext(ctx, &current, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return ManagedVatRate{}, apperr.New(apperr.ErrNotFound, "no such vat rate")
	}
	if err != nil {
		return ManagedVatRate{}, apperr.Wrap(err, "lock vat rate")
	}
	if current.Version != version {
		return ManagedVatRate{}, apperr.New(apperr.ErrOutdated, "vat rate changed since it was loaded")
	}
	return current, nil
}

func isUsed(ctx context.Context, tx *sqlx.Tx, rate VatRate) (bool, error) {
	query, args, err := tx.BindNamed(selectRateInUse, rate)
	if err != nil {
		return false, apperr.Wrap(err, "bind vat rate usage")
	}
	var used bool
	if err := tx.GetContext(ctx, &used, query, args...); err != nil {
		return false, apperr.Wrap(err, "read vat rate usage")
	}
	return used, nil
}

func storeFailure(err error, msg string) error {
	if postgres.IsUniqueViolation(err, activeRateIndex) {
		return apperr.NewValidation("vat rate already exists",
			[]apperr.FieldError{{Location: "body.description", Code: apperr.FieldAlreadyUsed}})
	}
	return apperr.Wrap(err, msg)
}

func normalize(draft Draft) (VatRate, []apperr.FieldError) {
	rate := VatRate{
		Description:     strings.TrimSpace(draft.Description),
		ExemptionReason: strings.TrimSpace(draft.ExemptionReason),
	}
	var fields []apperr.FieldError
	percentage, code := amount.ParsePercentage(draft.Percentage)
	rate.Percentage = percentage
	if code != "" {
		fields = append(fields, apperr.FieldError{Location: "body.percentage", Code: code})
	}
	if rate.Description == "" {
		fields = append(fields, apperr.FieldError{Location: "body.description", Code: apperr.FieldRequired})
	}
	switch {
	case code != "":
	case percentage == 0 && rate.ExemptionReason == "":
		fields = append(fields, apperr.FieldError{Location: "body.exemption_reason", Code: apperr.FieldRequired})
	case percentage != 0 && rate.ExemptionReason != "":
		fields = append(fields, apperr.FieldError{Location: "body.exemption_reason", Code: apperr.FieldInvalid})
	}
	return rate, fields
}
