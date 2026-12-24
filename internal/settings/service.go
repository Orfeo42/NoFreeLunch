package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	lockSettings   = "LOCK TABLE settings IN SHARE ROW EXCLUSIVE MODE"
	selectSettings = "SELECT key, value FROM settings"
	upsertSetting  = `INSERT INTO settings (key, value, updated_at) VALUES (:key, :value, now())
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`
	deleteSetting = "DELETE FROM settings WHERE key = :key"
	insertChange  = `INSERT INTO setting_changes (key, old_value, new_value)
		VALUES (:key, :old_value, :new_value)`
	countChanges  = "SELECT count(*) FROM setting_changes WHERE key = ANY(:keys)"
	selectChanges = `SELECT id, key, old_value, new_value, changed_at FROM setting_changes
		WHERE key = ANY(:keys)
		ORDER BY changed_at DESC, id DESC
		LIMIT :limit OFFSET :offset`
)

type Setting struct {
	Key          Key     `json:"key"`
	Section      Section `json:"section"`
	Type         Type    `json:"type"`
	Value        Value   `json:"value"`
	DefaultValue Value   `json:"default_value"`
	Minimum      *int    `json:"minimum,omitempty"`
	Maximum      *int    `json:"maximum,omitempty"`
}

type Update struct {
	Key   Key
	Value Value
}

type Change struct {
	ID        int64
	Key       Key
	OldValue  Value
	NewValue  Value
	ChangedAt time.Time
}

type ChangePage struct {
	Items []Change
	Total int
}

type settingRow struct {
	Key   Key    `db:"key"`
	Value []byte `db:"value"`
}

type changeRow struct {
	ID        int64     `db:"id"`
	Key       Key       `db:"key"`
	OldValue  []byte    `db:"old_value"`
	NewValue  []byte    `db:"new_value"`
	ChangedAt time.Time `db:"changed_at"`
}

type changeFilter struct {
	Keys   []string `db:"keys"`
	Limit  int      `db:"limit"`
	Offset int      `db:"offset"`
}

type Service struct {
	db *sqlx.DB
}

func NewService(db *sqlx.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List(ctx context.Context) ([]Setting, error) {
	values, err := effectiveValues(ctx, s.db)
	if err != nil {
		return nil, err
	}
	list := make([]Setting, 0, len(values))
	for _, defined := range definitions() {
		list = append(list, Setting{
			Key:          defined.key,
			Section:      defined.section,
			Type:         defined.kind,
			Value:        values[defined.key],
			DefaultValue: defined.fallback,
			Minimum:      defined.minimum,
			Maximum:      defined.maximum,
		})
	}
	return list, nil
}

func (s *Service) PaymentTermsDays(ctx context.Context) (int, error) {
	values, err := effectiveValues(ctx, s.db)
	if err != nil {
		return 0, err
	}
	return values[KeyPaymentTermsDays].Number, nil
}

func (s *Service) AllowNegativeStock(ctx context.Context, queryer sqlx.QueryerContext) (bool, error) {
	values, err := effectiveValues(ctx, queryer)
	if err != nil {
		return false, err
	}
	return values[KeyAllowNegativeStock].Flag, nil
}

func (s *Service) Update(ctx context.Context, updates []Update) (err error) {
	if fields := validate(updates); len(fields) > 0 {
		return apperr.NewValidation("invalid settings", fields)
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return apperr.Wrap(err, "begin settings transaction")
	}
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, apperr.Wrap(rollbackErr, "roll back settings transaction"))
		}
	}()
	if _, err := tx.ExecContext(ctx, lockSettings); err != nil {
		return apperr.Wrap(err, "lock settings")
	}
	values, err := effectiveValues(ctx, tx)
	if err != nil {
		return err
	}
	defined := definitionsByKey()
	for _, update := range updates {
		if err := apply(ctx, tx, defined[update.Key], values[update.Key], update.Value); err != nil {
			return apperr.Wrap(err, "apply setting", slog.String("key", string(update.Key)))
		}
	}
	return apperr.Wrap(tx.Commit(), "commit settings transaction")
}

func (s *Service) Changes(ctx context.Context, page httpapi.Paging) (ChangePage, error) {
	filter := changeFilter{Limit: page.Limit(), Offset: page.Offset()}
	for _, defined := range definitions() {
		filter.Keys = append(filter.Keys, string(defined.key))
	}

	query, args, err := s.db.BindNamed(countChanges, filter)
	if err != nil {
		return ChangePage{}, apperr.Wrap(err, "bind setting change count")
	}
	var total int
	if err := s.db.GetContext(ctx, &total, query, args...); err != nil {
		return ChangePage{}, apperr.Wrap(err, "count setting changes")
	}

	query, args, err = s.db.BindNamed(selectChanges, filter)
	if err != nil {
		return ChangePage{}, apperr.Wrap(err, "bind setting changes")
	}
	var rows []changeRow
	if err := s.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return ChangePage{}, apperr.Wrap(err, "read setting changes")
	}

	items := make([]Change, 0, len(rows))
	for _, row := range rows {
		change := Change{ID: row.ID, Key: row.Key, ChangedAt: row.ChangedAt.UTC()}
		if err := errors.Join(
			json.Unmarshal(row.OldValue, &change.OldValue),
			json.Unmarshal(row.NewValue, &change.NewValue),
		); err != nil {
			return ChangePage{}, apperr.Wrap(err, "decode setting change", slog.Int64("id", row.ID))
		}
		items = append(items, change)
	}
	return ChangePage{Items: items, Total: total}, nil
}

func validate(updates []Update) []apperr.FieldError {
	var fields []apperr.FieldError
	defined := definitionsByKey()
	seen := make(map[Key]bool, len(updates))
	for index, update := range updates {
		location := "body.values[" + strconv.Itoa(index) + "]"
		found, known := defined[update.Key]
		if !known || seen[update.Key] {
			fields = append(fields, apperr.FieldError{Location: location + ".key", Code: apperr.FieldInvalid})
			continue
		}
		seen[update.Key] = true
		if code := found.violation(update.Value); code != "" {
			fields = append(fields, apperr.FieldError{Location: location + ".value", Code: code})
		}
	}
	return fields
}

func effectiveValues(ctx context.Context, queryer sqlx.QueryerContext) (map[Key]Value, error) {
	var rows []settingRow
	if err := sqlx.SelectContext(ctx, queryer, &rows, selectSettings); err != nil {
		return nil, apperr.Wrap(err, "read settings")
	}
	defined := definitionsByKey()
	values := make(map[Key]Value, len(defined))
	for key, found := range defined {
		values[key] = found.fallback
	}
	for _, row := range rows {
		found, known := defined[row.Key]
		if !known {
			continue
		}
		var value Value
		if err := json.Unmarshal(row.Value, &value); err != nil || found.violation(value) != "" {
			slog.LogAttrs(ctx, slog.LevelWarn, "stored setting ignored", slog.String("key", string(row.Key)))
			continue
		}
		values[row.Key] = value
	}
	return values, nil
}

func apply(ctx context.Context, tx *sqlx.Tx, defined definition, current, next Value) error {
	encoded, err := json.Marshal(next)
	if err != nil {
		return apperr.Wrap(err, "encode setting value")
	}
	row := settingRow{Key: defined.key, Value: encoded}
	statement := upsertSetting
	if next == defined.fallback {
		statement = deleteSetting
	}
	if _, err := tx.NamedExecContext(ctx, statement, row); err != nil {
		return apperr.Wrap(err, "store setting")
	}
	if next == current {
		return nil
	}
	previous, err := json.Marshal(current)
	if err != nil {
		return apperr.Wrap(err, "encode previous setting value")
	}
	if _, err := tx.NamedExecContext(ctx, insertChange,
		changeRow{Key: defined.key, OldValue: previous, NewValue: encoded}); err != nil {
		return apperr.Wrap(err, "record setting change")
	}
	return nil
}
