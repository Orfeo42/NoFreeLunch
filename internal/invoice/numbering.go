package invoice

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
)

const (
	numberingMarkConstraint  = "numberings_mark_key"
	numberingCaseIndex       = "numberings_mark_ignoring_case"
	numberingForeignKey      = "invoices_numbering"
	numberingMarkLocation    = "body.mark"
	invalidNumberingMessage  = "invalid numbering"
	noSuchNumberingMessage   = "no such numbering"
	defaultNumberingIsNeeded = "the default numbering cannot be archived"
	outdatedNumberingMessage = "numbering changed since it was loaded"
)

var markFormat = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 .-]*$`)

const (
	numberingColumns = `SELECT n.id, n.mark, n.description, n.is_default, n.archived_at IS NOT NULL AS archived,
			EXISTS (SELECT 1 FROM invoices AS i WHERE i.number_mark = n.mark AND i.issued_at IS NOT NULL) AS used,
			(SELECT coalesce(max(i.number), 0) + 1 FROM invoices AS i
				WHERE i.year = :year AND i.number_mark = n.mark) AS next_number,
			n.version
		FROM numberings AS n`
	selectNumberings = numberingColumns + `
		WHERE :status = 'all' OR (n.archived_at IS NOT NULL) = (:status = 'archived')
		ORDER BY n.mark <> '', n.mark COLLATE italian, n.id`
	selectNumbering = numberingColumns + ` WHERE n.id = :id`
	numberingState  = `SELECT id, mark, is_default, archived_at IS NOT NULL AS archived, version FROM numberings`
	lockNumbering   = numberingState + ` WHERE id = :id FOR UPDATE`
	lockNumberings  = numberingState + ` ORDER BY id FOR NO KEY UPDATE`
	clearDefault    = `UPDATE numberings SET is_default = false, version = version + 1, updated_at = now()
		WHERE is_default`
	setDefault = `UPDATE numberings SET is_default = true, version = version + 1, updated_at = now()
		WHERE id = :id`
	lockIssuingMark     = `SELECT mark FROM numberings WHERE id = :id AND archived_at IS NULL FOR SHARE`
	selectNumberingUsed = `SELECT EXISTS (SELECT 1 FROM invoices WHERE number_mark = :mark AND issued_at IS NOT NULL)`
	insertNumbering     = `INSERT INTO numberings (mark, description) VALUES (:mark, :description) RETURNING id`
	updateNumbering     = `UPDATE numberings SET mark = :mark, description = :description,
			version = version + 1, updated_at = now()
		WHERE id = :id`
	archiveNumbering = `UPDATE numberings SET archived_at = now(), version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NULL`
	restoreNumbering = `UPDATE numberings SET archived_at = NULL, version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NOT NULL`
)

type Numbering struct {
	ID          int64  `json:"id" db:"id"`
	Mark        string `json:"mark" db:"mark"`
	Description string `json:"description" db:"description"`
	Default     bool   `json:"default" db:"is_default"`
	Archived    bool   `json:"archived" db:"archived"`
	Used        bool   `json:"used" db:"used"`
	NextNumber  int64  `json:"next_number" db:"next_number"`
	Version     int64  `json:"version" db:"version"`
}

type NumberingList struct {
	Year  int         `json:"year"`
	Items []Numbering `json:"items" nullable:"false"`
}

type NumberingDraft struct {
	Mark        string
	Description string
}

type numberingKey struct {
	ID     int64          `db:"id"`
	Year   int            `db:"year"`
	Status httpapi.Status `db:"status"`
}

func (s *Service) ListNumberings(ctx context.Context, status httpapi.Status, year int) (NumberingList, error) {
	if year == 0 {
		today, err := s.stocks.Today()
		if err != nil {
			return NumberingList{}, err
		}
		year = today.Year()
	}
	query, args, err := s.db.BindNamed(selectNumberings, numberingKey{Status: status, Year: year})
	if err != nil {
		return NumberingList{}, apperr.Wrap(err, "bind numberings")
	}
	list := NumberingList{Year: year, Items: []Numbering{}}
	if err := s.db.SelectContext(ctx, &list.Items, query, args...); err != nil {
		return NumberingList{}, apperr.Wrap(err, "read numberings")
	}
	return list, nil
}

func (s *Service) GetNumbering(ctx context.Context, id int64) (Numbering, error) {
	today, err := s.stocks.Today()
	if err != nil {
		return Numbering{}, err
	}
	query, args, err := s.db.BindNamed(selectNumbering, numberingKey{ID: id, Year: today.Year()})
	if err != nil {
		return Numbering{}, apperr.Wrap(err, "bind numbering")
	}
	var found Numbering
	err = s.db.GetContext(ctx, &found, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return Numbering{}, apperr.New(apperr.ErrNotFound, noSuchNumberingMessage)
	}
	if err != nil {
		return Numbering{}, apperr.Wrap(err, "read numbering")
	}
	return found, nil
}

func (s *Service) CreateNumbering(ctx context.Context, draft NumberingDraft, version int64) (Numbering, error) {
	made := Numbering{Mark: strings.TrimSpace(draft.Mark), Description: strings.TrimSpace(draft.Description)}
	var fields []apperr.FieldError
	if code := checkNewMark(made.Mark); code != "" {
		fields = append(fields, apperr.FieldError{Location: numberingMarkLocation, Code: code})
	}
	if version != 0 {
		fields = append(fields, apperr.FieldError{Location: "body.version", Code: apperr.FieldInvalid})
	}
	if len(fields) > 0 {
		return Numbering{}, apperr.NewValidation(invalidNumberingMessage, fields)
	}
	query, args, err := s.db.BindNamed(insertNumbering, made)
	if err != nil {
		return Numbering{}, apperr.Wrap(err, "bind new numbering")
	}
	var id int64
	if err := s.db.GetContext(ctx, &id, query, args...); err != nil {
		return Numbering{}, numberingFailure(err, "store numbering")
	}
	return s.GetNumbering(ctx, id)
}

func (s *Service) UpdateNumbering(ctx context.Context, id int64, draft NumberingDraft, version int64) (
	Numbering, error,
) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Numbering{}, apperr.Wrap(err, "begin numbering transaction")
	}
	if err := saveNumbering(ctx, tx, id, draft, version); err != nil {
		return Numbering{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back numbering transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Numbering{}, apperr.Wrap(err, "commit numbering transaction")
	}
	return s.GetNumbering(ctx, id)
}

func (s *Service) SetDefaultNumbering(ctx context.Context, id int64) (Numbering, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Numbering{}, apperr.Wrap(err, "begin numbering transaction")
	}
	if err := makeDefault(ctx, tx, id); err != nil {
		return Numbering{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back numbering transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Numbering{}, apperr.Wrap(err, "commit numbering transaction")
	}
	return s.GetNumbering(ctx, id)
}

func (s *Service) ArchiveNumbering(ctx context.Context, id int64) (Numbering, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Numbering{}, apperr.Wrap(err, "begin numbering transaction")
	}
	if err := archive(ctx, tx, id); err != nil {
		return Numbering{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back numbering transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Numbering{}, apperr.Wrap(err, "commit numbering transaction")
	}
	return s.GetNumbering(ctx, id)
}

func (s *Service) RestoreNumbering(ctx context.Context, id int64) (Numbering, error) {
	if _, err := s.db.NamedExecContext(ctx, restoreNumbering, numberingKey{ID: id}); err != nil {
		return Numbering{}, apperr.Wrap(err, "restore numbering")
	}
	return s.GetNumbering(ctx, id)
}

func makeDefault(ctx context.Context, tx *sqlx.Tx, id int64) error {
	var all []Numbering
	if err := tx.SelectContext(ctx, &all, lockNumberings); err != nil {
		return apperr.Wrap(err, "lock numberings")
	}
	index := slices.IndexFunc(all, func(found Numbering) bool { return found.ID == id })
	if index < 0 {
		return apperr.New(apperr.ErrNotFound, noSuchNumberingMessage)
	}
	if all[index].Archived {
		return apperr.New(apperr.ErrNumberingArchived, "an archived numbering cannot be the default")
	}
	if all[index].Default {
		return nil
	}
	if _, err := tx.ExecContext(ctx, clearDefault); err != nil {
		return apperr.Wrap(err, "clear default numbering")
	}
	if _, err := tx.NamedExecContext(ctx, setDefault, all[index]); err != nil {
		return apperr.Wrap(err, "store default numbering")
	}
	return nil
}

func archive(ctx context.Context, tx *sqlx.Tx, id int64) error {
	current, err := lockCurrentNumbering(ctx, tx, id)
	if err != nil {
		return err
	}
	if current.Default {
		return apperr.New(apperr.ErrNumberingRequired, defaultNumberingIsNeeded)
	}
	if _, err := tx.NamedExecContext(ctx, archiveNumbering, current); err != nil {
		return apperr.Wrap(err, "archive numbering")
	}
	return nil
}

func lockCurrentNumbering(ctx context.Context, tx *sqlx.Tx, id int64) (Numbering, error) {
	query, args, err := tx.BindNamed(lockNumbering, numberingKey{ID: id})
	if err != nil {
		return Numbering{}, apperr.Wrap(err, "bind numbering lock")
	}
	var current Numbering
	err = tx.GetContext(ctx, &current, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return Numbering{}, apperr.New(apperr.ErrNotFound, noSuchNumberingMessage)
	}
	if err != nil {
		return Numbering{}, apperr.Wrap(err, "lock numbering")
	}
	return current, nil
}

func saveNumbering(ctx context.Context, tx *sqlx.Tx, id int64, draft NumberingDraft, version int64) error {
	current, err := lockCurrentNumbering(ctx, tx, id)
	if err != nil {
		return err
	}
	if current.Version != version {
		return apperr.New(apperr.ErrOutdated, outdatedNumberingMessage)
	}
	saved := Numbering{ID: id, Mark: strings.TrimSpace(draft.Mark), Description: strings.TrimSpace(draft.Description)}
	if saved.Mark != current.Mark {
		if err := checkMarkChange(ctx, tx, current, saved.Mark); err != nil {
			return err
		}
	}
	if _, err := tx.NamedExecContext(ctx, updateNumbering, saved); err != nil {
		return numberingFailure(err, "store numbering")
	}
	return nil
}

func checkMarkChange(ctx context.Context, tx *sqlx.Tx, current Numbering, mark string) error {
	query, args, err := tx.BindNamed(selectNumberingUsed, current)
	if err != nil {
		return apperr.Wrap(err, "bind numbering usage")
	}
	var used bool
	if err := tx.GetContext(ctx, &used, query, args...); err != nil {
		return apperr.Wrap(err, "read numbering usage")
	}
	code := checkNewMark(mark)
	if current.Mark == "" || used {
		code = apperr.FieldInUse
	}
	if code == "" {
		return nil
	}
	return apperr.NewValidation(invalidNumberingMessage,
		[]apperr.FieldError{{Location: numberingMarkLocation, Code: code}})
}

func checkNewMark(mark string) apperr.FieldCode {
	switch {
	case mark == "":
		return apperr.FieldRequired
	case !markFormat.MatchString(mark):
		return apperr.FieldInvalid
	}
	return ""
}

func numberingFailure(err error, msg string) error {
	if postgres.IsUniqueViolation(err, numberingMarkConstraint) || postgres.IsUniqueViolation(err, numberingCaseIndex) {
		return apperr.NewValidation("numbering already exists",
			[]apperr.FieldError{{Location: numberingMarkLocation, Code: apperr.FieldAlreadyUsed}})
	}
	if postgres.IsForeignKeyViolation(err, numberingForeignKey) {
		return apperr.NewValidation("numbering in use",
			[]apperr.FieldError{{Location: numberingMarkLocation, Code: apperr.FieldInUse}})
	}
	return apperr.Wrap(err, msg)
}

func lockMark(ctx context.Context, tx *sqlx.Tx, id int64) (string, error) {
	query, args, err := tx.BindNamed(lockIssuingMark, numberingKey{ID: id})
	if err != nil {
		return "", apperr.Wrap(err, "bind issuing numbering")
	}
	var mark string
	err = tx.GetContext(ctx, &mark, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return "", apperr.NewValidation("numbering not usable",
			[]apperr.FieldError{{Location: "body.numbering_id", Code: apperr.FieldInvalid}})
	}
	if err != nil {
		return "", apperr.Wrap(err, "lock issuing numbering")
	}
	return mark, nil
}
