package spreadsheet

import (
	"errors"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	firstYear     = 2000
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
	headingNote     = "note"
)

type workbook struct {
	leftOut

	years         []yearSheet
	customers     []string
	customersFrom string
	date1904      bool
}

type leftOut struct {
	ignored []ignoredSheet
	hidden  []string
}

type ignoredSheet struct {
	name string
	rows int
}

type yearSheet struct {
	year int
	name string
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
	asText   textCells
	typed    bool
}

type textCells struct {
	date, amount, paid, paidOn, expected bool
}

type columns struct {
	customer, date, number, numberE, amount, paid, paidOn, method, expected, note int
}

func readWorkbook(file io.Reader, currentYear int) (workbook, error) {
	opened, err := excelize.OpenReader(file, excelize.Options{
		RawCellValue: true, UnzipSizeLimit: unzipLimit, UnzipXMLSizeLimit: unzipLimit,
	})
	if err != nil {
		return workbook{}, apperr.Wrap(err, "open workbook")
	}
	found, err := readSheets(opened, currentYear)
	if err := errors.Join(err, apperr.Wrap(opened.Close(), "close workbook")); err != nil {
		return workbook{}, err
	}
	return found, nil
}

func readSheets(opened *excelize.File, currentYear int) (workbook, error) {
	props, err := opened.GetWorkbookProps()
	if err != nil {
		return workbook{}, apperr.Wrap(err, "read workbook properties")
	}
	found := workbook{date1904: props.Date1904 != nil && *props.Date1904}
	for _, name := range opened.GetSheetList() {
		if err := found.addSheet(opened, name, currentYear); err != nil {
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

func (w *workbook) addSheet(opened *excelize.File, name string, currentYear int) error {
	visible, err := opened.GetSheetVisible(name)
	if err != nil {
		return apperr.Wrap(err, "read sheet visibility")
	}
	if !visible {
		w.hidden = append(w.hidden, name)
		return nil
	}
	year, isYear := toYear(name)
	switch {
	case isYear && year >= firstYear && year <= currentYear:
		return w.addYear(opened, name, year)
	case normalized(name) == customerSheet:
		if w.customers != nil {
			return apperr.New(apperr.ErrValidation, "two customer sheets",
				slog.String("sheet", w.customersFrom), slog.String("other_sheet", name))
		}
		w.customersFrom = name
		w.customers, err = readCustomers(opened, name)
		return apperr.Wrap(err, "read customers", slog.String("sheet", name))
	default:
		rows, err := countRows(opened, name)
		if err != nil {
			return apperr.Wrap(err, "count rows", slog.String("sheet", name))
		}
		w.ignored = append(w.ignored, ignoredSheet{name: name, rows: rows})
	}
	return nil
}

func (w *workbook) addYear(opened *excelize.File, name string, year int) error {
	same := slices.IndexFunc(w.years, func(sheet yearSheet) bool { return sheet.year == year })
	if same >= 0 {
		return apperr.New(apperr.ErrValidation, "two sheets for the same year",
			slog.String("sheet", w.years[same].name), slog.String("other_sheet", name))
	}
	sheet, err := readYear(opened, name, year)
	if err != nil {
		return err
	}
	w.years = append(w.years, sheet)
	return nil
}

func toYear(name string) (int, bool) {
	trimmed := strings.TrimSpace(name)
	if !regexp.MustCompile(`^\d{4}$`).MatchString(trimmed) {
		return 0, false
	}
	year, err := strconv.Atoi(trimmed)
	return year, err == nil
}

func countRows(opened *excelize.File, name string) (int, error) {
	kinds, err := openKinds(opened, name)
	if err != nil {
		return 0, err
	}
	rows, err := opened.Rows(name)
	if err != nil {
		return 0, apperr.Wrap(err, "open ignored sheet")
	}
	count := 0
	for line := 1; rows.Next(); line++ {
		found, err := kinds.scan(rows, line)
		if err != nil {
			return 0, errors.Join(apperr.Wrap(err, "read ignored sheet"),
				apperr.Wrap(rows.Close(), "close ignored sheet"))
		}
		if strings.TrimSpace(strings.Join(found.cells, "")) != "" {
			count++
		}
	}
	return count, errors.Join(apperr.Wrap(kinds.finish(), "read ignored sheet"),
		apperr.Wrap(rows.Close(), "close ignored sheet"))
}

func readYear(opened *excelize.File, name string, year int) (yearSheet, error) {
	kinds, err := openKinds(opened, name)
	if err != nil {
		return yearSheet{}, err
	}
	rows, err := opened.Rows(name)
	if err != nil {
		return yearSheet{}, apperr.Wrap(err, "open year sheet", slog.String("sheet", name))
	}
	sheet := yearSheet{year: year, name: name}
	var at columns
	headed := false
	for line := 1; rows.Next(); line++ {
		found, err := kinds.scan(rows, line)
		if err != nil {
			return yearSheet{}, errors.Join(apperr.Wrap(err, "read year sheet", slog.String("sheet", name)),
				apperr.Wrap(rows.Close(), "close year sheet"))
		}
		switch {
		case headed:
			sheet.rows = append(sheet.rows, at.toRow(line, found))
		case strings.TrimSpace(strings.Join(found.cells, "")) != "":
			at, err = findColumns(found.cells)
			if err != nil {
				return yearSheet{}, errors.Join(apperr.Wrap(err, "read year sheet", slog.String("sheet", name)),
					apperr.Wrap(rows.Close(), "close year sheet"))
			}
			headed = true
		}
	}
	if err := errors.Join(apperr.Wrap(kinds.finish(), "read year sheet", slog.String("sheet", name)),
		apperr.Wrap(rows.Close(), "close year sheet", slog.String("sheet", name))); err != nil {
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
		headingMethod, headingExpected, headingNote,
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

func (c columns) toRow(line int, found scannedRow) sheetRow {
	kinds := found.kinds
	cells := found.cells
	cells = append(cells, make([]string, max(0, slices.Max([]int{
		c.customer, c.date, c.number, c.numberE, c.amount, c.paid, c.paidOn, c.method, c.expected, c.note,
	})+1-len(found.cells)))...)
	row := sheetRow{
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
		asText: textCells{
			date: kinds[c.date].notNumber, amount: kinds[c.amount].notNumber, paid: kinds[c.paid].notNumber,
			paidOn: kinds[c.paidOn].notNumber, expected: kinds[c.expected].notNumber,
		},
	}
	for _, column := range []int{c.paid, c.paidOn, c.method, c.expected, c.note} {
		text := strings.TrimSpace(cells[column])
		value, isNumber := toDecimal(text)
		if text != "" && !kinds[column].computed && (!isNumber || value != 0) {
			row.typed = true
		}
	}
	return row
}

func readCustomers(opened *excelize.File, name string) ([]string, error) {
	kinds, err := openKinds(opened, name)
	if err != nil {
		return nil, err
	}
	rows, err := opened.Rows(name)
	if err != nil {
		return nil, apperr.Wrap(err, "open customer sheet")
	}
	names := []string{}
	headed := false
	for line := 1; rows.Next(); line++ {
		found, err := kinds.scan(rows, line)
		if err != nil {
			return nil, errors.Join(apperr.Wrap(err, "read customer sheet"),
				apperr.Wrap(rows.Close(), "close customer sheet"))
		}
		first := append(found.cells, "")[0]
		switch {
		case normalized(first) == headingCustomer:
			headed = true
		case headed && isCustomerName(first):
			names = append(names, strings.TrimSpace(first))
		}
	}
	if err := errors.Join(apperr.Wrap(kinds.finish(), "read customer sheet"),
		apperr.Wrap(rows.Close(), "close customer sheet")); err != nil {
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
