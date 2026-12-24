package spreadsheet

import (
	"archive/zip"
	"bytes"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const currentYear = 2026

func opened(t *testing.T, file *excelize.File) workbook {
	t.Helper()
	found, err := readWorkbook(bytes.NewReader(content(t, file)), currentYear)
	require.NoError(t, err)
	return found
}

func refused(t *testing.T, file *excelize.File) {
	t.Helper()
	_, err := readWorkbook(bytes.NewReader(content(t, file)), currentYear)
	require.ErrorIs(t, err, apperr.ErrValidation)
}

func TestReadWorkbook(t *testing.T) {
	t.Run("reads the year sheets in order and lists the others", func(t *testing.T) {
		file := newWorkbook(t, nil,
			fixtureSheet{name: "2025"}, fixtureSheet{name: "2000"}, fixtureSheet{name: "1999"},
			fixtureSheet{name: "Appunti"}, fixtureSheet{name: "2027"}, fixtureSheet{name: "2023"})
		writeCell(t, file, "Appunti", 1, 3, "uno")
		writeCell(t, file, "Appunti", 2, 5, "due")
		require.NoError(t, file.SetSheetVisible("2023", false))

		found := opened(t, file)

		require.Len(t, found.years, 2)
		assert.Equal(t, 2000, found.years[0].year)
		assert.Equal(t, 2025, found.years[1].year)
		assert.Equal(t, []ignoredSheet{
			{name: "1999", rows: 1}, {name: "Appunti", rows: 3}, {name: "2027", rows: 1},
		}, found.ignored)
		assert.Equal(t, []string{"2023"}, found.hidden)
		assert.False(t, found.date1904)
	})

	t.Run("does not require the owed and state headings", func(t *testing.T) {
		headings := standardHeadings()
		headings[9], headings[11] = "", ""

		assert.Len(t, opened(t, newWorkbook(t, nil, fixtureSheet{name: "2024", headings: headings})).years, 1)
	})

	t.Run("tells numbers from texts and errors in the amount and date columns", func(t *testing.T) {
		file := newWorkbook(t, nil, fixtureSheet{name: "2024", rows: []sheetRow{{
			date: textMarker + "45000", amount: textMarker + "12", paid: textMarker + "3",
			paidOn: textMarker + "45001", expected: textMarker + "45002",
		}, {date: testDate, amount: "12", paid: "3", paidOn: testDate, expected: testDate}}})
		rows := opened(t, file).years[0].rows

		assert.Equal(t, textCells{date: true, amount: true, paid: true, paidOn: true, expected: true}, rows[0].asText)
		assert.Equal(t, textCells{}, rows[1].asText)
	})

	t.Run("knows which rows hold a typed value", func(t *testing.T) {
		file := newWorkbook(t, nil, fixtureSheet{name: "2024", rows: []sheetRow{
			{date: testDate}, {note: "n"}, {paid: "5"}, {}, {paid: "0.0"},
		}})
		require.NoError(t, file.SetCellFormula("2024", "F5", "1+1"))

		rows := opened(t, file).years[0].rows

		require.Len(t, rows, 5)
		assert.False(t, rows[0].typed)
		assert.True(t, rows[1].typed)
		assert.True(t, rows[2].typed)
		assert.False(t, rows[3].typed)
		assert.False(t, rows[4].typed)
	})

	t.Run("finds the columns by heading with the known variants", func(t *testing.T) {
		headings := []string{
			"stato", "note", "Importo da pagare", "data  pagamento prevista", "MODALITÀ PAGAMENTO", "Data Pagamenti",
			"Importo Pagato", "Importo Fatura", "Numero Fattura E", "Nunero  Fattura", "Data Fattura", "Cliente",
		}
		file := newWorkbook(t, nil, fixtureSheet{name: "2024", headings: headings})
		for column, value := range []string{"s", "n", "o", "1", "m", "2", "3", "4", "5", "6", "7", " c "} {
			writeCell(t, file, "2024", column+1, 2, textMarker+value)
		}

		found := opened(t, file)

		assert.Equal(t, []sheetRow{{
			line: 2, customer: "c", date: "7", number: "6", numberE: "5", amount: "4", paid: "3", paidOn: "2",
			method: "m", expected: "1", note: "n", typed: true,
			asText: textCells{date: true, amount: true, paid: true, paidOn: true, expected: true},
		}}, found.years[0].rows)
	})

	t.Run("keeps the sheet row numbers and reads raw values", func(t *testing.T) {
		file := newWorkbook(t, nil, fixtureSheet{name: "2024"})
		writeCell(t, file, "2024", 2, 4, testDate)
		writeCell(t, file, "2024", 5, 4, "1234.5")
		require.NoError(t, file.SetCellFormula("2024", "J4", "E4"))

		rows := opened(t, file).years[0].rows

		require.Len(t, rows, 3)
		assert.Equal(t, sheetRow{line: 2}, rows[0])
		assert.Equal(t, sheetRow{line: 4, date: serial(t, testDate), amount: "1234.5"}, rows[2])
	})

	t.Run("skips headings, totals and errors of the customer sheet", func(t *testing.T) {
		file := newWorkbook(t, []string{"Alfa", "Totale complessivo", formatted, "#N/A", "(vuoto)", "", "Cliente", "Beta"},
			fixtureSheet{name: "2024"})

		assert.Equal(t, []string{"Alfa", "Beta"}, opened(t, file).customers)
	})

	t.Run("knows the 1904 date system", func(t *testing.T) {
		file := newWorkbook(t, nil, fixtureSheet{name: "2024"})
		date1904 := true
		require.NoError(t, file.SetWorkbookProps(&excelize.WorkbookPropsOptions{Date1904: &date1904}))

		assert.True(t, opened(t, file).date1904)
	})

	t.Run("refuses a year sheet with a missing heading", func(t *testing.T) {
		refused(t, newWorkbook(t, nil, fixtureSheet{name: "2024", headings: standardHeadings()[1:]}))
	})

	t.Run("refuses a year sheet without headings", func(t *testing.T) {
		refused(t, newWorkbook(t, nil, fixtureSheet{name: "2024", headings: []string{""}}))
	})

	t.Run("refuses a workbook without a year sheet", func(t *testing.T) {
		refused(t, newWorkbook(t, nil, fixtureSheet{name: "Appunti"}))
	})

	t.Run("refuses a workbook without the customer sheet", func(t *testing.T) {
		file := newWorkbook(t, nil, fixtureSheet{name: "2024"})
		require.NoError(t, file.DeleteSheet(customers))
		refused(t, file)
	})

	t.Run("refuses a customer sheet without its heading", func(t *testing.T) {
		file := newWorkbook(t, nil, fixtureSheet{name: "2024"})
		require.NoError(t, file.SetCellStr(customers, "A1", "Nome"))
		refused(t, file)
	})

	t.Run("refuses two sheets for the same year", func(t *testing.T) {
		file := newWorkbook(t, nil, fixtureSheet{name: "2024"}, fixtureSheet{name: "2024 "})

		_, err := readWorkbook(bytes.NewReader(content(t, file)), currentYear)

		require.ErrorIs(t, err, apperr.ErrValidation)
		require.ErrorContains(t, err, "two sheets for the same year")
		assert.Subset(t, apperr.Attrs(err), []slog.Attr{slog.String("sheet", "2024"), slog.String("other_sheet", "2024 ")})
	})

	t.Run("refuses two customer sheets", func(t *testing.T) {
		file := newWorkbook(t, nil, fixtureSheet{name: "2024"},
			fixtureSheet{name: "Totale  per Cliente", headings: []string{"Cliente"}})

		_, err := readWorkbook(bytes.NewReader(content(t, file)), currentYear)

		require.ErrorIs(t, err, apperr.ErrValidation)
		require.ErrorContains(t, err, "two customer sheets")
		assert.Subset(t, apperr.Attrs(err),
			[]slog.Attr{slog.String("sheet", "Totale  per Cliente"), slog.String("other_sheet", "Totale per Cliente")})
	})

	t.Run("refuses a file that is not a workbook", func(t *testing.T) {
		_, err := readWorkbook(bytes.NewReader([]byte("not a workbook")), currentYear)

		require.ErrorContains(t, err, "open workbook")
	})
}

func patched(t *testing.T, workbookContent []byte, part, old, replacement string) []byte {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(workbookContent), int64(len(workbookContent)))
	require.NoError(t, err)
	var written bytes.Buffer
	target := zip.NewWriter(&written)
	for _, entry := range archive.File {
		source, err := entry.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(source)
		require.NoError(t, err)
		require.NoError(t, source.Close())
		if entry.Name == part {
			require.Contains(t, string(data), old)
			data = []byte(strings.Replace(string(data), old, replacement, 1))
		}
		copied, err := target.Create(entry.Name)
		require.NoError(t, err)
		_, err = copied.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, target.Close())
	return written.Bytes()
}

func TestDamagedSheet(t *testing.T) {
	const (
		yearPart     = "xl/worksheets/sheet2.xml"
		ignoredPart  = "xl/worksheets/sheet3.xml"
		customerPart = "xl/worksheets/sheet4.xml"
		thirdRow     = `<row r="3"`
		rowsStart    = `<sheetData>`
		earlyEnd     = `<sheetData></sheetData><sheetData>`
		menuPart     = "xl/worksheets/sheet4.xml"
		anchored     = `<oleObjects><oleObject><objectPr><anchor><from>` +
			`<xdr:row xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing">1</xdr:row>` +
			`</from></anchor></objectPr></oleObject></oleObjects></worksheet>`
	)
	whole := func(t *testing.T) []byte {
		t.Helper()
		rows := []sheetRow{{amount: "1"}, {amount: "2"}}
		file := newWorkbook(t, []string{"Alfa", "Beta"},
			fixtureSheet{name: "2024", rows: rows}, fixtureSheet{name: "Appunti", rows: rows})
		return content(t, file)
	}
	read := func(workbookContent []byte) error {
		_, err := readWorkbook(bytes.NewReader(workbookContent), currentYear)
		return err
	}

	t.Run("reads the untouched workbook", func(t *testing.T) {
		require.NoError(t, read(whole(t)))
	})

	t.Run("fails on broken XML in a year sheet", func(t *testing.T) {
		require.ErrorContains(t, read(patched(t, whole(t), yearPart, thirdRow, `<row r="3"<`)), "read year sheet")
	})

	t.Run("fails on rows after the end of the sheet data", func(t *testing.T) {
		require.ErrorContains(t, read(patched(t, whole(t), yearPart, rowsStart, earlyEnd)), "rows after its end")
	})

	t.Run("fails on an unclosed year sheet", func(t *testing.T) {
		require.ErrorContains(t, read(patched(t, whole(t), yearPart, `</worksheet>`, "")), "read year sheet")
	})

	t.Run("fails on a damaged customer sheet", func(t *testing.T) {
		require.ErrorContains(t, read(patched(t, whole(t), customerPart, rowsStart, earlyEnd)), "rows after its end")
	})

	t.Run("fails on a damaged ignored sheet", func(t *testing.T) {
		err := read(patched(t, whole(t), ignoredPart, thirdRow, `<row r="3"<`))

		require.ErrorContains(t, err, "read ignored sheet")
		assert.Contains(t, apperr.Attrs(err), slog.String("sheet", "Appunti"))
	})

	t.Run("accepts an empty sheet with an embedded object", func(t *testing.T) {
		file := newWorkbook(t, nil, fixtureSheet{name: "2024", rows: []sheetRow{{amount: "1"}}})
		_, err := file.NewSheet("Menu")
		require.NoError(t, err)

		require.NoError(t, read(patched(t, content(t, file), menuPart, `</worksheet>`, anchored)))
	})
}
