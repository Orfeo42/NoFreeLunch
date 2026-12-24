package spreadsheet

import (
	"errors"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	firstYear     = 2022
	lastYear      = 2026
	customerSheet = "totale per cliente"
	unzipLimit    = 512 << 20
)

const (
	headingCustomer = "cliente"
	headingDate     = "data fattura"
	headingNumber   = "numero fattura"
	headingNumberE  = "numero fattura e"
	headingAmount   = "importo fattura"
	headingPaid     = "importo pagato"
	headingPaidOn   = "data pagamento"
	headingMethod   = "modalità pagamento"
	headingExpected = "data pagamento prevista"
	headingOwed     = "importo da pagare"
	headingNote     = "note"
	headingState    = "stato"
)

type workbook struct {
	years     []yearSheet
	customers []string
	ignored   []string
	date1904  bool
}

type yearSheet struct {
	year int
	rows []sheetRow
}

type sheetRow struct {
	line     int
	customer string
	date     string
	number   string
	numberE  string
	amount   string
	paid     string
	paidOn   string
	method   string
	expected string
	note     string
}

type columns struct {
	customer, date, number, numberE, amount, paid, paidOn, method, expected, note int
}

func readWorkbook(file io.Reader) (workbook, error) {
	opened, err := excelize.OpenReader(file, excelize.Options{
		RawCellValue: true, UnzipSizeLimit: unzipLimit, UnzipXMLSizeLimit: unzipLimit,
	})
	if err != nil {
		return workbook{}, apperr.Wrap(err, "open workbook")
	}
	found, err := readSheets(opened)
	if err := errors.Join(err, apperr.Wrap(opened.Close(), "close workbook")); err != nil {
		return workbook{}, err
	}
	return found, nil
}

func readSheets(opened *excelize.File) (workbook, error) {
	props, err := opened.GetWorkbookProps()
	if err != nil {
		return workbook{}, apperr.Wrap(err, "read workbook properties")
	}
	found := workbook{date1904: props.Date1904 != nil && *props.Date1904}
	for _, name := range opened.GetSheetList() {
		if err := found.addSheet(opened, name); err != nil {
			return workbook{}, err
		}
	}
	if len(found.years) == 0 || found.customers == nil {
		return workbook{}, apperr.New(apperr.ErrValidation,
			"workbook needs a sheet named by year and the sheet Totale per Cliente")
	}
	slices.SortFunc(found.years, func(left, right yearSheet) int { return left.year - right.year })
	return found, nil
}

func (w *workbook) addSheet(opened *excelize.File, name string) error {
	visible, err := opened.GetSheetVisible(name)
	if err != nil {
		return apperr.Wrap(err, "read sheet visibility")
	}
	year, yearErr := strconv.Atoi(strings.TrimSpace(name))
	switch {
	case visible && yearErr == nil && year >= firstYear && year <= lastYear:
		sheet, err := readYear(opened, name, year)
		if err != nil {
			return err
		}
		w.years = append(w.years, sheet)
	case visible && normalized(name) == customerSheet:
		w.customers, err = readCustomers(opened, name)
		return err
	default:
		w.ignored = append(w.ignored, name)
	}
	return nil
}

func readYear(opened *excelize.File, name string, year int) (yearSheet, error) {
	rows, err := opened.Rows(name)
	if err != nil {
		return yearSheet{}, apperr.Wrap(err, "open year sheet", slog.String("sheet", name))
	}
	sheet := yearSheet{year: year}
	var at columns
	headed := false
	for line := 1; rows.Next(); line++ {
		cells, err := rows.Columns()
		if err != nil {
			return yearSheet{}, errors.Join(apperr.Wrap(err, "read year sheet", slog.String("sheet", name)),
				apperr.Wrap(rows.Close(), "close year sheet"))
		}
		switch {
		case headed:
			sheet.rows = append(sheet.rows, at.toRow(line, cells))
		case strings.TrimSpace(strings.Join(cells, "")) != "":
			at, err = findColumns(cells)
			if err != nil {
				return yearSheet{}, errors.Join(apperr.Wrap(err, "read year sheet", slog.String("sheet", name)),
					apperr.Wrap(rows.Close(), "close year sheet"))
			}
			headed = true
		}
	}
	if err := apperr.Wrap(rows.Close(), "close year sheet", slog.String("sheet", name)); err != nil {
		return yearSheet{}, err
	}
	if !headed {
		return yearSheet{}, apperr.New(apperr.ErrValidation, "year sheet has no headings", slog.String("sheet", name))
	}
	return sheet, nil
}

func findColumns(cells []string) (columns, error) {
	positions := make(map[string]int, len(cells))
	for index, cell := range cells {
		heading := normalized(cell)
		switch heading {
		case "importo fatura":
			heading = headingAmount
		case "data pagamenti":
			heading = headingPaidOn
		case "nunero fattura":
			heading = headingNumber
		}
		if _, taken := positions[heading]; !taken {
			positions[heading] = index
		}
	}
	for _, heading := range []string{
		headingCustomer, headingDate, headingNumber, headingNumberE, headingAmount, headingPaid, headingPaidOn,
		headingMethod, headingExpected, headingOwed, headingNote, headingState,
	} {
		if _, found := positions[heading]; !found {
			return columns{}, apperr.New(apperr.ErrValidation, "year sheet is missing a heading",
				slog.String("heading", heading))
		}
	}
	return columns{
		customer: positions[headingCustomer], date: positions[headingDate], number: positions[headingNumber],
		numberE: positions[headingNumberE], amount: positions[headingAmount], paid: positions[headingPaid],
		paidOn: positions[headingPaidOn], method: positions[headingMethod], expected: positions[headingExpected],
		note: positions[headingNote],
	}, nil
}

func (c columns) toRow(line int, cells []string) sheetRow {
	cells = append(cells, make([]string, max(0, slices.Max([]int{
		c.customer, c.date, c.number, c.numberE, c.amount, c.paid, c.paidOn, c.method, c.expected, c.note,
	})+1-len(cells)))...)
	return sheetRow{
		line:     line,
		customer: strings.TrimSpace(cells[c.customer]),
		date:     strings.TrimSpace(cells[c.date]),
		number:   strings.TrimSpace(cells[c.number]),
		numberE:  strings.TrimSpace(cells[c.numberE]),
		amount:   strings.TrimSpace(cells[c.amount]),
		paid:     strings.TrimSpace(cells[c.paid]),
		paidOn:   strings.TrimSpace(cells[c.paidOn]),
		method:   strings.TrimSpace(cells[c.method]),
		expected: strings.TrimSpace(cells[c.expected]),
		note:     strings.TrimSpace(cells[c.note]),
	}
}

func readCustomers(opened *excelize.File, name string) ([]string, error) {
	rows, err := opened.Rows(name)
	if err != nil {
		return nil, apperr.Wrap(err, "open customer sheet")
	}
	names := []string{}
	headed := false
	for rows.Next() {
		cells, err := rows.Columns()
		if err != nil {
			return nil, errors.Join(apperr.Wrap(err, "read customer sheet"),
				apperr.Wrap(rows.Close(), "close customer sheet"))
		}
		if len(cells) == 0 {
			continue
		}
		switch {
		case normalized(cells[0]) == headingCustomer:
			headed = true
		case headed && isCustomerName(cells[0]):
			names = append(names, strings.TrimSpace(cells[0]))
		}
	}
	if err := apperr.Wrap(rows.Close(), "close customer sheet"); err != nil {
		return nil, err
	}
	if !headed {
		return nil, apperr.New(apperr.ErrValidation, "customer sheet is missing the heading Cliente")
	}
	return names, nil
}

func normalized(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

func isCustomerName(text string) bool {
	switch key := normalized(text); key {
	case "", "totale", "totale complessivo", "totale generale", "total", "grand total", "(vuoto)", "(blank)",
		"#n/a":
		return false
	default:
		return !strings.HasPrefix(key, "#") || (!strings.HasSuffix(key, "!") && !strings.HasSuffix(key, "?"))
	}
}
