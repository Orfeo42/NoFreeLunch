package spreadsheet

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
)

const (
	textMarker   = "text:"
	customerName = "Rossi Prova"
	customers    = "Totale per Cliente"
)

type fixtureSheet struct {
	name     string
	headings []string
	rows     []sheetRow
}

func standardHeadings() []string {
	return []string{
		"Cliente", "Data Fattura", "Numero Fattura", "Numero Fattura E", "Importo Fattura", "Importo Pagato",
		"Data Pagamento", "Modalità pagamento", "Data Pagamento prevista", "Importo da pagare", "Note", "Stato",
	}
}

func serial(t *testing.T, date string) string {
	t.Helper()
	day, err := time.Parse(time.DateOnly, date)
	require.NoError(t, err)
	return strconv.Itoa(int(day.Sub(time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24))
}

func writeCell(t *testing.T, file *excelize.File, sheet string, column, line int, value string) {
	t.Helper()
	if value == "" {
		return
	}
	cell, err := excelize.CoordinatesToCellName(column, line)
	require.NoError(t, err)
	if text, marked := strings.CutPrefix(value, textMarker); marked {
		require.NoError(t, file.SetCellStr(sheet, cell, text))
		return
	}
	if day, err := time.Parse(time.DateOnly, value); err == nil {
		require.NoError(t, file.SetCellValue(sheet, cell, day))
		return
	}
	if number, err := strconv.ParseFloat(value, 64); err == nil {
		require.NoError(t, file.SetCellFloat(sheet, cell, number, -1, 64))
		return
	}
	require.NoError(t, file.SetCellStr(sheet, cell, value))
}

func writeSheet(t *testing.T, file *excelize.File, sheet fixtureSheet) {
	t.Helper()
	_, err := file.NewSheet(sheet.name)
	require.NoError(t, err)
	headings := sheet.headings
	if headings == nil {
		headings = standardHeadings()
	}
	for column, heading := range headings {
		writeCell(t, file, sheet.name, column+1, 1, heading)
	}
	for index, row := range sheet.rows {
		for column, value := range []string{
			row.customer, row.date, row.number, row.numberE, row.amount, row.paid, row.paidOn, row.method,
			row.expected, "", row.note, "",
		} {
			writeCell(t, file, sheet.name, column+1, index+2, value)
		}
	}
}

func newWorkbook(t *testing.T, names []string, sheets ...fixtureSheet) *excelize.File {
	t.Helper()
	file := excelize.NewFile()
	t.Cleanup(func() { require.NoError(t, file.Close()) })
	for _, sheet := range sheets {
		writeSheet(t, file, sheet)
	}
	_, err := file.NewSheet(customers)
	require.NoError(t, err)
	writeCell(t, file, customers, 1, 1, "Cliente")
	for index, name := range names {
		writeCell(t, file, customers, 1, index+2, name)
	}
	require.NoError(t, file.DeleteSheet("Sheet1"))
	return file
}

func content(t *testing.T, file *excelize.File) []byte {
	t.Helper()
	written, err := file.WriteToBuffer()
	require.NoError(t, err)
	return written.Bytes()
}
