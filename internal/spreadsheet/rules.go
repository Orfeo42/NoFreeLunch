package spreadsheet

import (
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/cashreceipt"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
)

const (
	longestEarlyDays = 365
	missingPaidOn    = "Data di pagamento mancante nel file"
	unreadablePaidOn = "Data di pagamento non leggibile nel file: "
	markE            = "E"
)

type plan struct {
	documents []invoice.Imported
	receipts  []cashreceipt.Imported
	years     []yearTotals
	issues    []issue
}

type issue struct {
	year   int
	line   int
	reason string
}

type yearTotals struct {
	year int

	read, empty, invoices, creditNotes, receipts, unusable, missingPaidOn, unreadablePaidOn int

	fileCents, invoicedCents, receiptCents, notTakenCents         amount.Money
	filePaidCents, paidCents, notTakenPaidCents, receiptPaidCents amount.Money
}

type numberKey struct {
	year   int
	number int64
	mark   string
}

type numberUse struct {
	firstLine int
	times     int
}

type planner struct {
	today    string
	date1904 bool
	numbers  map[numberKey]numberUse
	made     plan
}

type pending struct {
	row    sheetRow
	amount money
	paid   money
	date   string
	paidOn string
	due    string
}

func (p pending) isEmpty() bool {
	return p.amount.isNothing() && p.row.customer == "" && p.row.number == "" && p.row.numberE == ""
}

func toPlan(book workbook, today string) (plan, error) {
	planning := planner{today: today, date1904: book.date1904, numbers: map[numberKey]numberUse{}}
	for _, sheet := range book.years {
		totals := yearTotals{year: sheet.year}
		for _, row := range sheet.rows {
			totals.read++
			planning.add(row, &totals)
		}
		if err := totals.check(); err != nil {
			return plan{}, err
		}
		planning.made.years = append(planning.made.years, totals)
	}
	return planning.made, nil
}

func (t yearTotals) check() error {
	rows := t.empty + t.invoices + t.creditNotes + t.receipts + t.unusable
	amounts := t.invoicedCents + t.receiptCents + t.notTakenCents
	paid := t.paidCents + t.notTakenPaidCents + t.receiptPaidCents
	if t.read != rows || t.fileCents != amounts || t.filePaidCents != paid {
		return apperr.New(apperr.ErrInternal, "rows or totals of a year do not add up", slog.Int("year", t.year))
	}
	return nil
}

func (p *planner) add(row sheetRow, totals *yearTotals) {
	found := p.toPending(row)
	totals.fileCents += found.amount.cents
	totals.filePaidCents += found.paid.cents
	p.checkCells(totals, found)
	if found.isEmpty() {
		p.skip(totals, found)
		return
	}
	switch reason := refuseRow(found, totals.year, p.today); {
	case reason != "":
		p.reject(totals, found, reason)
	case row.number == "" && row.numberE == "":
		p.addReceipt(totals, found)
	default:
		p.addDocument(totals, found)
	}
}

func (p *planner) toPending(row sheetRow) pending {
	found := pending{
		row: row, amount: toMoney(row.amount, row.asText.amount), paid: toMoney(row.paid, row.asText.paid),
	}
	found.date, _ = toDate(row.date, row.asText.date, p.date1904)
	earliest := ""
	if from, err := time.Parse(time.DateOnly, found.date); err == nil {
		earliest = from.AddDate(0, 0, -longestEarlyDays).Format(time.DateOnly)
	}
	paidOn, ok := toDate(row.paidOn, row.asText.paidOn, p.date1904)
	if ok && paidOn >= earliest && paidOn <= p.today {
		found.paidOn = paidOn
	}
	if found.date == "" {
		found.due, _ = toDate(row.expected, row.asText.expected, p.date1904)
		return found
	}
	found.due, _ = toDueDate(row.expected, found.date, row.asText.expected, p.date1904)
	return found
}

func (p *planner) checkCells(totals *yearTotals, found pending) {
	if found.paid.state == cellText || found.paid.state == cellTooLarge {
		p.report(totals, found.row, "paid amount is not a usable number, payment not imported")
	}
	if found.row.paidOn != "" && found.paidOn == "" {
		p.report(totals, found.row, "payment date unusable")
	}
	if found.row.paidOn != "" && found.paid.isNothing() {
		p.report(totals, found.row, "payment date without a paid amount")
	}
	if found.row.expected != "" && found.due == "" {
		p.report(totals, found.row, "expected payment date unusable, no due date")
	}
}

func (p *planner) skip(totals *yearTotals, found pending) {
	if found.row.typed {
		p.reject(totals, found, "no customer, number and amount")
		return
	}
	totals.empty++
	totals.notTakenPaidCents += found.paid.cents
	if found.paid.cents != 0 {
		p.report(totals, found.row, "empty row with a paid amount, not imported")
	}
}

func refuseRow(found pending, year int, today string) string {
	switch {
	case found.amount.state == cellEmpty:
		return "no amount"
	case found.amount.state == cellText:
		return "text in the amount cell"
	case found.amount.state == cellTooLarge:
		return "amount out of range"
	case found.amount.cents == 0:
		return "amount zero"
	case found.row.date == "":
		return "no invoice date"
	case found.date == "":
		return "invoice date is not a date"
	case !strings.HasPrefix(found.date, strconv.Itoa(year)+"-"):
		return "invoice date not in the year of the sheet"
	case found.date > today:
		return "invoice date after today"
	}
	return ""
}

func (p *planner) report(totals *yearTotals, row sheetRow, reason string) {
	p.made.issues = append(p.made.issues, issue{year: totals.year, line: row.line, reason: reason})
}

func (p *planner) reject(totals *yearTotals, found pending, reason string) {
	totals.unusable++
	totals.notTakenCents += found.amount.cents
	totals.notTakenPaidCents += found.paid.cents
	p.report(totals, found.row, reason)
}

func (p *planner) addReceipt(totals *yearTotals, found pending) {
	if found.amount.cents < 0 {
		p.reject(totals, found, "negative cash receipt")
		return
	}
	if found.amount.rounded {
		p.report(totals, found.row, "rounded to cents")
	}
	if found.paid.state == cellNumber && !found.paid.isNothing() && found.paid.cents != found.amount.cents {
		p.report(totals, found.row, "paid amount differs from the cash receipt, not taken over")
	}
	method, known := toMethod(found.row.method)
	totals.receipts++
	totals.receiptCents += found.amount.cents
	totals.receiptPaidCents += found.paid.cents
	p.made.receipts = append(p.made.receipts, cashreceipt.Imported{
		Date: found.date, GrossCents: found.amount.cents, Method: method, Note: toNotes(found.row, known),
	})
}

func (p *planner) addDocument(totals *yearTotals, found pending) {
	if !isCustomerName(found.row.customer) {
		p.reject(totals, found, "number without a customer name")
		return
	}
	key, ok := toNumberKey(found.row, totals.year)
	if !ok {
		p.reject(totals, found, "number is not a positive whole number")
		return
	}
	if found.amount.rounded || (found.paid.rounded && found.paid.cents != 0) {
		p.report(totals, found.row, "rounded to cents")
	}
	document := invoice.Imported{
		Number:       p.claimNumber(totals, found.row, key),
		Kind:         invoice.KindInvoice,
		CustomerName: found.row.customer,
		Date:         found.date,
		GrossCents:   found.amount.cents,
	}
	if found.amount.cents < 0 {
		document.Kind = invoice.KindCreditNote
		totals.creditNotes++
	} else {
		totals.invoices++
	}
	totals.invoicedCents += found.amount.cents
	method, known := toMethod(found.row.method)
	document.Notes = toNotes(found.row, known)
	document.Settlement = p.settle(totals, found, method)
	document.DueDate = found.due
	p.made.documents = append(p.made.documents, document)
}

func toNumberKey(row sheetRow, year int) (numberKey, bool) {
	if row.number != "" {
		number, ok := toNumber(row.number)
		return numberKey{year: year, number: number}, ok
	}
	number, ok := toNumberE(row.numberE)
	return numberKey{year: year, number: number, mark: markE}, ok
}

func (p *planner) claimNumber(totals *yearTotals, row sheetRow, key numberKey) invoice.Number {
	use := p.numbers[key]
	number := invoice.Number{Year: key.year, Number: key.number, Mark: key.mark}
	if use.times == 0 {
		p.numbers[key] = numberUse{firstLine: row.line, times: 1}
		return number
	}
	use.times++
	p.numbers[key] = use
	number.Mark = strings.TrimSpace(key.mark + " " + repeatMark(use.times))
	p.report(totals, row, "same number as row "+strconv.Itoa(use.firstLine)+", stored as "+number.String())
	return number
}

func repeatMark(times int) string {
	marks := []string{"bis", "ter", "quater", "quinquies", "sexies", "septies", "octies", "novies", "decies"}
	if times-2 < len(marks) {
		return marks[times-2]
	}
	return "n." + strconv.Itoa(times)
}

func (p *planner) settle(totals *yearTotals, found pending, method invoice.PaymentMethod) *invoice.Settlement {
	paid, gross := found.paid.cents, found.amount.cents
	switch {
	case found.paid.state == cellText || found.paid.state == cellTooLarge:
		return nil
	case paid == 0:
		return nil
	case (paid < 0) != (gross < 0):
		totals.notTakenPaidCents += paid
		p.report(totals, found.row, "paid amount has the opposite sign, payment not imported")
		return nil
	}
	taken := paid
	if max(paid, -paid) > max(gross, -gross) {
		taken = gross
		totals.notTakenPaidCents += paid - gross
		p.report(totals, found.row, "paid amount above the invoice, "+(paid-gross).String()+" not taken over")
	}
	totals.paidCents += taken
	settlement := invoice.Settlement{AmountCents: max(taken, -taken), Method: method}
	switch {
	case found.paidOn != "":
		settlement.Date = found.paidOn
	case found.row.paidOn != "":
		totals.unreadablePaidOn++
		settlement.Date, settlement.Note = found.date, unreadablePaidOn+p.written(found.row)
	default:
		totals.missingPaidOn++
		settlement.Date, settlement.Note = found.date, missingPaidOn
	}
	return &settlement
}

func (p *planner) written(row sheetRow) string {
	if date, ok := toDate(row.paidOn, row.asText.paidOn, p.date1904); ok {
		return date
	}
	return row.paidOn
}

func toNotes(row sheetRow, knownMethod bool) string {
	notes := []string{row.note}
	if row.number != "" && row.numberE != "" {
		notes = append(notes, "Numero Fattura E: "+row.numberE)
	}
	if !knownMethod && row.method != "" {
		notes = append(notes, "Modalità pagamento: "+row.method)
	}
	if row.number == "" && row.numberE == "" && isCustomerName(row.customer) {
		notes = append(notes, "Cliente: "+row.customer)
	}
	return strings.Join(slices.DeleteFunc(notes, func(note string) bool { return note == "" }), "\n")
}
