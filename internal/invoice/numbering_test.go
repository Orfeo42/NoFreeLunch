package invoice_test

import (
	"errors"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	shared       = int64(12)
	lastYear     = 2025
	lastYearDay  = "2025-03-10"
	staleVersion = int64(9)

	holdIssuing = "SELECT mark FROM numberings WHERE id = 3 FOR SHARE"
	issueAsHeld = `UPDATE invoices SET number = 12, year = 2026, number_mark = 'bis', issued_at = now(),
		document = '{}'`
	countUnlisted = `SELECT count(*) FROM invoices AS i
		WHERE NOT EXISTS (SELECT 1 FROM numberings AS n WHERE n.mark = i.number_mark)`
)

func seeded(t *testing.T, db *sqlx.DB) *invoice.Service {
	t.Helper()
	ready(t, db)
	execute(t, db, "TRUNCATE numberings RESTART IDENTITY CASCADE")
	execute(t, db, "INSERT INTO numberings (mark, is_default) VALUES ('', true), ('E', false), ('bis', false)")
	return newService(db)
}

func numbered(number, numberingID int64) invoice.IssueNumber {
	return invoice.IssueNumber{Number: number, NumberingID: numberingID}
}

func issueAs(t *testing.T, service *invoice.Service, made invoice.Draft, asked invoice.IssueNumber) invoice.Invoice {
	t.Helper()
	issued, err := service.Issue(t.Context(), create(t, service, made).ID, asked, 1)
	require.NoError(t, err)
	assert.Equal(t, asked.Number, *issued.Number)
	return issued
}

func refusedIssue(t *testing.T, service *invoice.Service, asked invoice.IssueNumber, want apperr.FieldError) {
	t.Helper()
	made := create(t, service, draft(free("1")))
	_, err := service.Issue(t.Context(), made.ID, asked, 1)
	assertFields(t, err, want)
	assert.Nil(t, get(t, service, made.ID).Number)
}

func addNumbering(t *testing.T, service *invoice.Service, mark string) invoice.Numbering {
	t.Helper()
	made, err := service.CreateNumbering(t.Context(), invoice.NumberingDraft{Mark: mark}, 0)
	require.NoError(t, err)
	return made
}

func numbering(t *testing.T, service *invoice.Service, id int64) invoice.Numbering {
	t.Helper()
	found, err := service.GetNumbering(t.Context(), id)
	require.NoError(t, err)
	return found
}

func listed(t *testing.T, service *invoice.Service, status httpapi.Status, year int) invoice.NumberingList {
	t.Helper()
	list, err := service.ListNumberings(t.Context(), status, year)
	require.NoError(t, err)
	return list
}

func marksOf(list invoice.NumberingList) []string {
	marks := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		marks = append(marks, item.Mark)
	}
	return marks
}

func begin(t *testing.T, db *sqlx.DB, statements ...string) *sqlx.Tx {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	for _, statement := range statements {
		_, err = tx.ExecContext(t.Context(), statement)
		require.NoError(t, err)
	}
	return tx
}

func TestListNumberings(t *testing.T) {
	db := testdb.New(t)

	t.Run("starts with the three seeded, the normal one first", func(t *testing.T) {
		list := listed(t, newService(db), httpapi.StatusActive, 0)

		assert.Equal(t, 2026, list.Year)
		assert.Equal(t, []string{"", "bis", "E"}, marksOf(list))
		assert.Equal(t, invoice.Numbering{ID: 1, Default: true, NextNumber: 1, Version: 1}, list.Items[0])
	})

	t.Run("filters by status and sorts by mark", func(t *testing.T) {
		service := seeded(t, db)
		added := addNumbering(t, service, "A")
		_, err := service.ArchiveNumbering(t.Context(), added.ID)
		require.NoError(t, err)

		assert.Equal(t, []string{"", "bis", "E"}, marksOf(listed(t, service, httpapi.StatusActive, 0)))
		assert.Equal(t, []string{"A"}, marksOf(listed(t, service, httpapi.StatusArchived, 0)))
		assert.Equal(t, []string{"", "A", "bis", "E"}, marksOf(listed(t, service, httpapi.StatusAll, 0)))
	})

	t.Run("counts the next number per numbering and year", func(t *testing.T) {
		service := seeded(t, db)
		old := draft(free("1"))
		old.Date = lastYearDay
		issueAs(t, service, old, numbered(40, normalNumbering))
		issueAs(t, service, draft(free("1")), numbered(7, normalNumbering))
		issueAs(t, service, draft(free("1")), numbered(2, eNumbering))

		current := listed(t, service, httpapi.StatusAll, 0)
		previous := listed(t, service, httpapi.StatusAll, lastYear)

		assert.Equal(t, []int64{8, 1, 3}, []int64{
			current.Items[0].NextNumber, current.Items[1].NextNumber, current.Items[2].NextNumber,
		})
		assert.Equal(t, lastYear, previous.Year)
		assert.Equal(t, int64(41), previous.Items[0].NextNumber)
		assert.Equal(t, int64(1), previous.Items[2].NextNumber)
	})

	t.Run("a draft does not use a numbering", func(t *testing.T) {
		service := seeded(t, db)
		create(t, service, draft(free("1")))

		assert.False(t, numbering(t, service, normalNumbering).Used)
	})

	t.Run("a cancelled document still counts", func(t *testing.T) {
		service := seeded(t, db)
		issued := issueAs(t, service, draft(free("1")), numbered(5, eNumbering))
		cancel(t, service, issued.ID)

		found := numbering(t, service, eNumbering)

		assert.True(t, found.Used)
		assert.Equal(t, int64(6), found.NextNumber)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).ListNumberings(t.Context(), httpapi.StatusAll, 0)

		require.Error(t, err)
	})
}

func TestGetNumbering(t *testing.T) {
	db := testdb.New(t)

	t.Run("gives the next number of the current year", func(t *testing.T) {
		service := seeded(t, db)
		old := draft(free("1"))
		old.Date = lastYearDay
		issueAs(t, service, old, numbered(40, normalNumbering))

		assert.Equal(t, int64(1), numbering(t, service, normalNumbering).NextNumber)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := seeded(t, db).GetNumbering(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).GetNumbering(t.Context(), normalNumbering)

		require.Error(t, err)
		require.NotErrorIs(t, err, apperr.ErrNotFound)
	})
}

func TestCreateNumbering(t *testing.T) {
	db := testdb.New(t)

	t.Run("stores it trimmed with version one", func(t *testing.T) {
		made, err := seeded(t, db).CreateNumbering(t.Context(),
			invoice.NumberingDraft{Mark: " PA.2 - x ", Description: " Public "}, 0)

		require.NoError(t, err)
		assert.Equal(t, invoice.Numbering{
			ID: 4, Mark: "PA.2 - x", Description: "Public", NextNumber: 1, Version: 1,
		}, made)
	})

	t.Run("an empty mark", func(t *testing.T) {
		_, err := seeded(t, db).CreateNumbering(t.Context(), invoice.NumberingDraft{Mark: "  "}, 0)

		assertFields(t, err, field("body.mark", apperr.FieldRequired))
	})

	t.Run("a mark that starts with a digit", func(t *testing.T) {
		_, err := seeded(t, db).CreateNumbering(t.Context(), invoice.NumberingDraft{Mark: "1A"}, 0)

		assertFields(t, err, field("body.mark", apperr.FieldInvalid))
	})

	t.Run("a mark with a slash and a version", func(t *testing.T) {
		_, err := seeded(t, db).CreateNumbering(t.Context(), invoice.NumberingDraft{Mark: "A/B"}, 1)

		assertFields(t, err, field("body.mark", apperr.FieldInvalid), field("body.version", apperr.FieldInvalid))
	})

	t.Run("an existing mark in another case", func(t *testing.T) {
		_, err := seeded(t, db).CreateNumbering(t.Context(), invoice.NumberingDraft{Mark: "BIS"}, 0)

		assertFields(t, err, field("body.mark", apperr.FieldAlreadyUsed))
	})

	t.Run("the mark of an archived numbering", func(t *testing.T) {
		service := seeded(t, db)
		_, err := service.ArchiveNumbering(t.Context(), eNumbering)
		require.NoError(t, err)

		_, err = service.CreateNumbering(t.Context(), invoice.NumberingDraft{Mark: "E"}, 0)

		assertFields(t, err, field("body.mark", apperr.FieldAlreadyUsed))
	})

	t.Run("the same mark at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := seeded(t, db)
		holder := begin(t, db, "INSERT INTO numberings (mark) VALUES ('pa')")
		done := make(chan error, 1)
		go func() {
			_, err := service.CreateNumbering(t.Context(), invoice.NumberingDraft{Mark: "PA"}, 0)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.mark", apperr.FieldAlreadyUsed))
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).CreateNumbering(t.Context(), invoice.NumberingDraft{Mark: "PA"}, 0)

		require.Error(t, err)
	})
}

func TestUpdateNumbering(t *testing.T) {
	db := testdb.New(t)

	t.Run("changes an unused mark and raises the version", func(t *testing.T) {
		service := seeded(t, db)

		saved, err := service.UpdateNumbering(t.Context(), bisNumbering,
			invoice.NumberingDraft{Mark: "ter", Description: "Third"}, 1)

		require.NoError(t, err)
		assert.Equal(t, invoice.Numbering{
			ID: bisNumbering, Mark: "ter", Description: "Third", NextNumber: 1, Version: 2,
		}, saved)
	})

	t.Run("an old version", func(t *testing.T) {
		_, err := seeded(t, db).UpdateNumbering(t.Context(), bisNumbering,
			invoice.NumberingDraft{Mark: "bis"}, staleVersion)

		require.ErrorIs(t, err, apperr.ErrOutdated)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := seeded(t, db).UpdateNumbering(t.Context(), unknownID, invoice.NumberingDraft{Mark: "x"}, 1)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("an emptied mark", func(t *testing.T) {
		_, err := seeded(t, db).UpdateNumbering(t.Context(), bisNumbering, invoice.NumberingDraft{}, 1)

		assertFields(t, err, field("body.mark", apperr.FieldRequired))
	})

	t.Run("a mark in a wrong format", func(t *testing.T) {
		_, err := seeded(t, db).UpdateNumbering(t.Context(), bisNumbering, invoice.NumberingDraft{Mark: "_"}, 1)

		assertFields(t, err, field("body.mark", apperr.FieldInvalid))
	})

	t.Run("the mark of another numbering", func(t *testing.T) {
		_, err := seeded(t, db).UpdateNumbering(t.Context(), bisNumbering, invoice.NumberingDraft{Mark: "e"}, 1)

		assertFields(t, err, field("body.mark", apperr.FieldAlreadyUsed))
	})

	t.Run("the mark of the normal numbering", func(t *testing.T) {
		_, err := seeded(t, db).UpdateNumbering(t.Context(), normalNumbering, invoice.NumberingDraft{Mark: "N"}, 1)

		assertFields(t, err, field("body.mark", apperr.FieldInUse))
	})

	t.Run("the description of the normal numbering", func(t *testing.T) {
		saved, err := seeded(t, db).UpdateNumbering(t.Context(), normalNumbering,
			invoice.NumberingDraft{Description: "Normal"}, 1)

		require.NoError(t, err)
		assert.Equal(t, "Normal", saved.Description)
	})

	t.Run("keeps the mark of a used numbering", func(t *testing.T) {
		service := seeded(t, db)
		issueAs(t, service, draft(free("1")), numbered(1, eNumbering))

		_, refused := service.UpdateNumbering(t.Context(), eNumbering, invoice.NumberingDraft{Mark: "e"}, 1)
		renamed, err := service.UpdateNumbering(t.Context(), eNumbering,
			invoice.NumberingDraft{Mark: " E ", Description: "Exports"}, 1)

		assertFields(t, refused, field("body.mark", apperr.FieldInUse))
		require.NoError(t, err)
		assert.Equal(t, "Exports", renamed.Description)
		assert.True(t, renamed.Used)
	})

	t.Run("a mark that a row not issued refers to", func(t *testing.T) {
		service := seeded(t, db)
		create(t, service, draft(free("1")))
		execute(t, db, "UPDATE invoices SET number_mark = 'bis'")

		_, err := service.UpdateNumbering(t.Context(), bisNumbering, invoice.NumberingDraft{Mark: "ter"}, 1)

		assertFields(t, err, field("body.mark", apperr.FieldInUse))
	})

	t.Run("a document being issued at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := seeded(t, db)
		create(t, service, draft(free("1")))
		holder := begin(t, db, holdIssuing, issueAsHeld)
		done := make(chan error, 1)
		go func() {
			_, err := service.UpdateNumbering(t.Context(), bisNumbering, invoice.NumberingDraft{Mark: "ter"}, 1)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.mark", apperr.FieldInUse))
	})

	t.Run("an issue that starts while the mark changes", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := seeded(t, db)
		made := create(t, service, draft(free("1")))
		holder := begin(t, db, "UPDATE numberings SET mark = 'ter' WHERE id = 3")
		done := make(chan invoice.Invoice, 1)
		go func() {
			issued, err := service.Issue(t.Context(), made.ID, numbered(1, bisNumbering), 1)
			assert.NoError(t, err)
			done <- issued
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assert.Equal(t, "ter", (<-done).NumberMark)
	})

	t.Run("an issue and a mark change in parallel", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := seeded(t, db)
		made := create(t, service, draft(free("1")))

		failures := together(
			func() error {
				_, err := service.Issue(t.Context(), made.ID, numbered(1, bisNumbering), 1)
				return err
			},
			func() error {
				_, err := service.UpdateNumbering(t.Context(), bisNumbering, invoice.NumberingDraft{Mark: "ter"}, 1)
				return err
			},
		)

		require.NoError(t, failures[1])
		if failures[0] != nil {
			assertFields(t, failures[0], field("body.mark", apperr.FieldInUse))
		}
		var unlisted int
		require.NoError(t, db.GetContext(t.Context(), &unlisted, countUnlisted))
		assert.Zero(t, unlisted)
		assert.Equal(t, numbering(t, service, bisNumbering).Mark, get(t, service, made.ID).NumberMark)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).UpdateNumbering(t.Context(), 1, invoice.NumberingDraft{}, 1)

		require.Error(t, err)
	})
}

func TestArchiveNumbering(t *testing.T) {
	db := testdb.New(t)

	t.Run("raises the version only once", func(t *testing.T) {
		service := seeded(t, db)

		first, firstErr := service.ArchiveNumbering(t.Context(), eNumbering)
		again, againErr := service.ArchiveNumbering(t.Context(), eNumbering)

		require.NoError(t, firstErr)
		require.NoError(t, againErr)
		assert.True(t, first.Archived)
		assert.Equal(t, int64(2), first.Version)
		assert.Equal(t, first, again)
	})

	t.Run("keeps the numbers of its documents", func(t *testing.T) {
		service := seeded(t, db)
		issued := issueAs(t, service, draft(free("1")), numbered(1, eNumbering))

		_, err := service.ArchiveNumbering(t.Context(), eNumbering)

		require.NoError(t, err)
		assert.Equal(t, "E", get(t, service, issued.ID).NumberMark)
	})

	t.Run("the default numbering", func(t *testing.T) {
		service := seeded(t, db)

		_, err := service.ArchiveNumbering(t.Context(), normalNumbering)

		require.ErrorIs(t, err, apperr.ErrNumberingRequired)
		assert.False(t, numbering(t, service, normalNumbering).Archived)
	})

	t.Run("the normal numbering after another became the default", func(t *testing.T) {
		service := seeded(t, db)
		_, err := service.SetDefaultNumbering(t.Context(), eNumbering)
		require.NoError(t, err)

		archived, err := service.ArchiveNumbering(t.Context(), normalNumbering)

		require.NoError(t, err)
		assert.True(t, archived.Archived)
		made := create(t, service, draft(free("1")))
		_, err = service.Update(t.Context(), made.ID, draft(free("2")), made.Version)
		require.NoError(t, err)
		refusedIssue(t, service, numbered(1, normalNumbering), field("body.numbering_id", apperr.FieldInvalid))
	})

	t.Run("made the default at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := seeded(t, db)
		holder := begin(t, db,
			"UPDATE numberings SET is_default = false WHERE is_default",
			"UPDATE numberings SET is_default = true WHERE id = 2")
		done := make(chan error, 1)
		go func() {
			_, err := service.ArchiveNumbering(t.Context(), eNumbering)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrNumberingRequired)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := seeded(t, db).ArchiveNumbering(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).ArchiveNumbering(t.Context(), eNumbering)

		require.Error(t, err)
	})
}

func defaults(t *testing.T, service *invoice.Service) []int64 {
	t.Helper()
	found := []int64{}
	for _, item := range listed(t, service, httpapi.StatusAll, 0).Items {
		if item.Default {
			found = append(found, item.ID)
		}
	}
	return found
}

func TestSetDefaultNumbering(t *testing.T) {
	db := testdb.New(t)

	t.Run("moves the default and raises both versions", func(t *testing.T) {
		service := seeded(t, db)

		chosen, err := service.SetDefaultNumbering(t.Context(), eNumbering)

		require.NoError(t, err)
		assert.True(t, chosen.Default)
		assert.Equal(t, int64(2), chosen.Version)
		assert.Equal(t, int64(2), numbering(t, service, normalNumbering).Version)
		assert.Equal(t, int64(1), numbering(t, service, bisNumbering).Version)
		assert.Equal(t, []int64{eNumbering}, defaults(t, service))
	})

	t.Run("the current default again", func(t *testing.T) {
		service := seeded(t, db)

		chosen, err := service.SetDefaultNumbering(t.Context(), normalNumbering)

		require.NoError(t, err)
		assert.True(t, chosen.Default)
		assert.Equal(t, int64(1), chosen.Version)
	})

	t.Run("an archived numbering", func(t *testing.T) {
		service := seeded(t, db)
		_, err := service.ArchiveNumbering(t.Context(), eNumbering)
		require.NoError(t, err)

		_, err = service.SetDefaultNumbering(t.Context(), eNumbering)

		require.ErrorIs(t, err, apperr.ErrNumberingArchived)
		assert.Equal(t, []int64{normalNumbering}, defaults(t, service))
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := seeded(t, db).SetDefaultNumbering(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("archived at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := seeded(t, db)
		holder := begin(t, db, "UPDATE numberings SET archived_at = now() WHERE id = 2")
		done := make(chan error, 1)
		go func() {
			_, err := service.SetDefaultNumbering(t.Context(), eNumbering)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrNumberingArchived)
	})

	t.Run("two at the same time", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := seeded(t, db)

		failures := together(
			func() error { _, err := service.SetDefaultNumbering(t.Context(), eNumbering); return err },
			func() error { _, err := service.SetDefaultNumbering(t.Context(), bisNumbering); return err },
		)

		require.NoError(t, failures[0])
		require.NoError(t, failures[1])
		assert.Len(t, defaults(t, service), 1)
		assert.NotEqual(t, []int64{normalNumbering}, defaults(t, service))
	})

	t.Run("default and archive at the same time", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := seeded(t, db)

		failures := together(
			func() error { _, err := service.SetDefaultNumbering(t.Context(), eNumbering); return err },
			func() error { _, err := service.ArchiveNumbering(t.Context(), eNumbering); return err },
		)

		require.NoError(t, failures[1])
		if !errors.Is(failures[0], apperr.ErrNumberingArchived) {
			require.ErrorIs(t, failures[0], apperr.ErrNumberingRequired)
		}
		assert.Len(t, defaults(t, service), 1)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).SetDefaultNumbering(t.Context(), eNumbering)

		require.Error(t, err)
	})
}

func TestRestoreNumbering(t *testing.T) {
	db := testdb.New(t)

	t.Run("raises the version only when something changes", func(t *testing.T) {
		service := seeded(t, db)
		untouched, err := service.RestoreNumbering(t.Context(), eNumbering)
		require.NoError(t, err)
		_, err = service.ArchiveNumbering(t.Context(), eNumbering)
		require.NoError(t, err)

		restored, err := service.RestoreNumbering(t.Context(), eNumbering)

		require.NoError(t, err)
		assert.Equal(t, int64(1), untouched.Version)
		assert.False(t, restored.Archived)
		assert.Equal(t, int64(3), restored.Version)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := seeded(t, db).RestoreNumbering(t.Context(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).RestoreNumbering(t.Context(), eNumbering)

		require.Error(t, err)
	})
}

func TestIssueNumberings(t *testing.T) {
	db := testdb.New(t)

	t.Run("an invoice as E", func(t *testing.T) {
		issued := issueAs(t, seeded(t, db), draft(free("1")), numbered(1, eNumbering))

		assert.Equal(t, "E", issued.NumberMark)
	})

	t.Run("a credit note as E", func(t *testing.T) {
		issued := issueAs(t, seeded(t, db), freeNote(free("1")), numbered(1, eNumbering))

		assert.Equal(t, "E", issued.NumberMark)
	})

	t.Run("an invoice as bis", func(t *testing.T) {
		issued := issueAs(t, seeded(t, db), draft(free("1")), numbered(shared, bisNumbering))

		assert.Equal(t, "bis", issued.NumberMark)
	})

	t.Run("a credit note as bis", func(t *testing.T) {
		issued := issueAs(t, seeded(t, db), freeNote(free("1")), numbered(shared, bisNumbering))

		assert.Equal(t, "bis", issued.NumberMark)
	})

	t.Run("an invoice in a new numbering", func(t *testing.T) {
		service := seeded(t, db)
		added := addNumbering(t, service, "PA")

		issued := issueAs(t, service, draft(free("1")), numbered(1, added.ID))

		assert.Equal(t, "PA", issued.NumberMark)
		assert.Equal(t, int64(2), numbering(t, service, added.ID).NextNumber)
		assert.Equal(t, int64(1), numbering(t, service, normalNumbering).NextNumber)
	})

	t.Run("a credit note in a new numbering", func(t *testing.T) {
		service := seeded(t, db)

		issued := issueAs(t, service, freeNote(free("1")), numbered(1, addNumbering(t, service, "PA").ID))

		assert.Equal(t, "PA", issued.NumberMark)
	})

	t.Run("the same number in two numberings", func(t *testing.T) {
		service := seeded(t, db)

		issueAs(t, service, draft(free("1")), numbered(shared, normalNumbering))
		issueAs(t, service, draft(free("1")), numbered(shared, bisNumbering))
	})

	t.Run("the same number twice in one numbering", func(t *testing.T) {
		service := seeded(t, db)
		issueAs(t, service, draft(free("1")), numbered(shared, bisNumbering))

		refusedIssue(t, service, numbered(shared, bisNumbering), field("body.number", apperr.FieldAlreadyUsed))
	})

	t.Run("an archived numbering", func(t *testing.T) {
		service := seeded(t, db)
		_, err := service.ArchiveNumbering(t.Context(), eNumbering)
		require.NoError(t, err)

		refusedIssue(t, service, numbered(1, eNumbering), field("body.numbering_id", apperr.FieldInvalid))
	})

	t.Run("an unknown numbering", func(t *testing.T) {
		refusedIssue(t, seeded(t, db), numbered(1, unknownID), field("body.numbering_id", apperr.FieldInvalid))
	})

	t.Run("a numbering archived at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := seeded(t, db)
		made := create(t, service, draft(free("1")))
		holder := begin(t, db, "UPDATE numberings SET archived_at = now() WHERE id = 2")
		done := make(chan error, 1)
		go func() {
			_, err := service.Issue(t.Context(), made.ID, numbered(1, eNumbering), 1)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, field("body.numbering_id", apperr.FieldInvalid))
	})

	t.Run("two at the same time with one number", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := seeded(t, db)
		first := create(t, service, draft(free("1")))
		second := create(t, service, freeNote(free("1")))
		asked := numbered(shared, bisNumbering)

		failures := together(
			func() error { _, err := service.Issue(t.Context(), first.ID, asked, 1); return err },
			func() error { _, err := service.Issue(t.Context(), second.ID, asked, 1); return err },
		)

		require.NoError(t, failures[1])
		assertFields(t, failures[0], field("body.number", apperr.FieldAlreadyUsed))
	})
}

func imported(number int64, mark string) invoice.Imported {
	return invoice.Imported{
		Number: invoice.Number{Year: 2024, Number: number, Mark: mark}, Kind: invoice.KindInvoice, CustomerID: 1,
		CustomerName: "Acme Example", CustomerKind: "business", Date: "2024-03-10", GrossCents: 100,
		Settlement: &invoice.Settlement{Date: "2024-03-10", AmountCents: 40, Method: "cash"},
	}
}

func TestImportedNumberings(t *testing.T) {
	db := testdb.New(t)
	store := func(t *testing.T, documents ...invoice.Imported) []int64 {
		t.Helper()
		tx := begin(t, db)
		ids, err := invoice.InsertImported(t.Context(), tx, documents)
		require.NoError(t, err)
		require.NoError(t, tx.Commit())
		return ids
	}

	t.Run("creates the missing ones archived", func(t *testing.T) {
		service := seeded(t, db)

		store(t, imported(1, ""), imported(1, "bis"), imported(1, "ter"), imported(2, "E bis"))

		assert.Equal(t, []string{"", "bis", "E"}, marksOf(listed(t, service, httpapi.StatusActive, 0)))
		assert.Equal(t, []string{"E bis", "ter"}, marksOf(listed(t, service, httpapi.StatusArchived, 0)))
	})

	t.Run("uses an existing one written in another case", func(t *testing.T) {
		service := seeded(t, db)
		_, err := service.UpdateNumbering(t.Context(), bisNumbering, invoice.NumberingDraft{Mark: "BIS"}, 1)
		require.NoError(t, err)

		ids := store(t, imported(1, "bis"))

		found := get(t, service, ids[0])
		assert.Equal(t, "BIS", found.NumberMark)
		assert.Equal(t, int64(40), int64(found.PaidCents))
		assert.Len(t, listed(t, service, httpapi.StatusAll, 0).Items, 3)
	})

	t.Run("finds a number taken in another case", func(t *testing.T) {
		service := seeded(t, db)
		_, err := service.UpdateNumbering(t.Context(), bisNumbering, invoice.NumberingDraft{Mark: "BIS"}, 1)
		require.NoError(t, err)
		issueAs(t, service, draft(free("1")), numbered(shared, bisNumbering))
		tx := begin(t, db)

		taken, err := invoice.TakenNumbers(t.Context(), tx,
			[]invoice.Number{{Year: 2026, Number: shared, Mark: "bis"}})

		require.NoError(t, err)
		require.NoError(t, tx.Rollback())
		assert.Equal(t, []invoice.Number{{Year: 2026, Number: shared, Mark: "BIS"}}, taken)
	})
}
