package spreadsheet

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
)

const (
	today     = "2026-03-10"
	testYear  = 2024
	testDate  = "2024-03-01"
	formatted = "#REF!"
)

func invoiceRow(t *testing.T) sheetRow {
	t.Helper()
	return sheetRow{line: 2, customer: customerName, date: serial(t, testDate), number: "1", amount: "100"}
}

func planned(t *testing.T, rows ...sheetRow) plan {
	t.Helper()
	made, err := toPlan(workbook{years: []yearSheet{{year: testYear, rows: rows}}}, today)
	require.NoError(t, err)
	require.Len(t, made.years, 1)
	return made
}

func onlyDocument(t *testing.T, made plan) invoice.Imported {
	t.Helper()
	require.Len(t, made.documents, 1)
	return made.documents[0]
}

func reasons(made plan) []string {
	found := make([]string, 0, len(made.issues))
	for _, one := range made.issues {
		found = append(found, one.reason)
	}
	return found
}

func assertUnusable(t *testing.T, row sheetRow, reason string) {
	t.Helper()
	made := planned(t, row)
	assert.Equal(t, 1, made.years[0].unusable)
	assert.Empty(t, made.documents)
	assert.Empty(t, made.receipts)
	assert.Equal(t, []string{reason}, reasons(made))
	assert.Equal(t, made.years[0].fileCents, made.years[0].notTakenCents)
}

func TestToPlan(t *testing.T) {
	t.Run("rule 1: a row with a date only is empty", func(t *testing.T) {
		made := planned(t, sheetRow{line: 2, date: "1"})

		assert.Equal(t, 1, made.years[0].empty)
		assert.Empty(t, made.issues)
	})

	t.Run("rule 1: an amount of zero without customer and numbers is empty", func(t *testing.T) {
		made := planned(t, sheetRow{line: 2, amount: "0"})

		assert.Equal(t, 1, made.years[0].empty)
		assert.Empty(t, made.issues)
	})

	t.Run("rule 1: a computed paid amount on an empty row is reported", func(t *testing.T) {
		made := planned(t, sheetRow{line: 2, paid: "5"})

		assert.Equal(t, 1, made.years[0].empty)
		assert.Equal(t, amount.Money(500), made.years[0].notTakenPaidCents)
		assert.Equal(t, []string{"empty row with a paid amount, not imported"}, reasons(made))
	})

	t.Run("rule 1: a typed value without customer, number and amount is listed", func(t *testing.T) {
		made := planned(t, sheetRow{line: 2, paid: "5", note: "stray", typed: true})

		assert.Equal(t, 1, made.years[0].unusable)
		assert.Zero(t, made.years[0].empty)
		assert.Equal(t, amount.Money(500), made.years[0].notTakenPaidCents)
		assert.Equal(t, []string{"no customer, number and amount"}, reasons(made))
	})

	t.Run("rule 1: digits as text in the amount cell are text", func(t *testing.T) {
		row := invoiceRow(t)
		row.asText.amount = true
		assertUnusable(t, row, "text in the amount cell")
	})

	t.Run("rule 2: digits as text in the date cell are not a date", func(t *testing.T) {
		row := invoiceRow(t)
		row.asText.date = true
		assertUnusable(t, row, "invoice date is not a date")
	})

	t.Run("rule 2: a date after today on an invoice", func(t *testing.T) {
		row := sheetRow{line: 2, customer: customerName, date: serial(t, "2026-03-11"), number: "1", amount: "1"}

		made, err := toPlan(workbook{years: []yearSheet{{year: 2026, rows: []sheetRow{row}}}}, today)

		require.NoError(t, err)
		assert.Empty(t, made.documents)
		assert.Equal(t, []string{"invoice date after today"}, reasons(made))
	})

	t.Run("rule 2: a date after today on a cash receipt", func(t *testing.T) {
		row := sheetRow{line: 2, date: serial(t, "2026-03-11"), amount: "1"}

		made, err := toPlan(workbook{years: []yearSheet{{year: 2026, rows: []sheetRow{row}}}}, today)

		require.NoError(t, err)
		assert.Empty(t, made.receipts)
		assert.Equal(t, []string{"invoice date after today"}, reasons(made))
	})

	t.Run("rule 1: no amount", func(t *testing.T) {
		row := invoiceRow(t)
		row.amount = ""
		assertUnusable(t, row, "no amount")
	})

	t.Run("rule 1: text in the amount cell", func(t *testing.T) {
		row := invoiceRow(t)
		row.amount = formatted
		assertUnusable(t, row, "text in the amount cell")
	})

	t.Run("rule 1: amount zero", func(t *testing.T) {
		row := invoiceRow(t)
		row.amount = "0.001"
		assertUnusable(t, row, "amount zero")
	})

	t.Run("rule 1: amount out of range", func(t *testing.T) {
		row := invoiceRow(t)
		row.amount = "1e12"
		assertUnusable(t, row, "amount out of range")
	})

	t.Run("rule 2: date missing", func(t *testing.T) {
		row := invoiceRow(t)
		row.date = ""
		assertUnusable(t, row, "no invoice date")
	})

	t.Run("rule 2: date as text", func(t *testing.T) {
		row := invoiceRow(t)
		row.date = "01/03/2024"
		assertUnusable(t, row, "invoice date is not a date")
	})

	t.Run("rule 2: date outside the year of the sheet", func(t *testing.T) {
		row := invoiceRow(t)
		row.date = serial(t, "2023-12-31")
		assertUnusable(t, row, "invoice date not in the year of the sheet")
	})

	t.Run("rule 3: amounts are rounded half away from zero and reported", func(t *testing.T) {
		row := invoiceRow(t)
		row.amount = "1.005"

		made := planned(t, row)

		assert.Equal(t, amount.Money(101), onlyDocument(t, made).GrossCents)
		assert.Equal(t, []string{"rounded to cents"}, reasons(made))
	})

	t.Run("rule 3: float noise is not reported", func(t *testing.T) {
		row := invoiceRow(t)
		row.amount = "0.30000000000000004"

		made := planned(t, row)

		assert.Equal(t, amount.Money(30), onlyDocument(t, made).GrossCents)
		assert.Empty(t, made.issues)
	})

	t.Run("rule 4: no number makes a cash receipt", func(t *testing.T) {
		row := invoiceRow(t)
		row.number, row.method, row.note, row.paid = "", "Contanti", "banco", "100"

		made := planned(t, row)

		require.Len(t, made.receipts, 1)
		assert.Equal(t, testDate, made.receipts[0].Date)
		assert.Equal(t, amount.Money(10000), made.receipts[0].GrossCents)
		assert.Equal(t, invoice.MethodCash, made.receipts[0].Method)
		assert.Equal(t, "banco\nCliente: "+customerName, made.receipts[0].Note)
		assert.Equal(t, amount.Money(10000), made.years[0].receiptPaidCents)
	})

	t.Run("rule 4: a negative cash receipt is unusable", func(t *testing.T) {
		row := invoiceRow(t)
		row.number, row.amount = "", "-3"
		assertUnusable(t, row, "negative cash receipt")
	})

	t.Run("rule 5: a number without a customer", func(t *testing.T) {
		row := invoiceRow(t)
		row.customer = formatted
		assertUnusable(t, row, "number without a customer name")
	})

	t.Run("rule 6: the E column forms give the mark E", func(t *testing.T) {
		first, second, third, fourth := invoiceRow(t), invoiceRow(t), invoiceRow(t), invoiceRow(t)
		first.number, first.numberE = "", "5"
		second.number, second.numberE = "", "6E"
		third.number, third.numberE = "", "7/e"
		fourth.number, fourth.numberE = "", "E8"

		made := planned(t, first, second, third, fourth)

		require.Len(t, made.documents, 4)
		assert.Equal(t, "5/E/2024", made.documents[0].String())
		assert.Equal(t, "6/E/2024", made.documents[1].String())
		assert.Equal(t, "7/E/2024", made.documents[2].String())
		assert.Equal(t, "8/E/2024", made.documents[3].String())
	})

	t.Run("rule 6: digits stored as text are a number", func(t *testing.T) {
		row := invoiceRow(t)
		row.number = "007"

		assert.Equal(t, "7/2024", onlyDocument(t, planned(t, row)).String())
	})

	t.Run("rule 6: the normal number wins and the E text goes into the note", func(t *testing.T) {
		row := invoiceRow(t)
		row.numberE = "9E"

		document := onlyDocument(t, planned(t, row))

		assert.Equal(t, "1/2024", document.String())
		assert.Equal(t, "Numero Fattura E: 9E", document.Notes)
	})

	t.Run("rule 6: a number that is not a positive whole number", func(t *testing.T) {
		row := invoiceRow(t)
		row.number = "1.5"
		assertUnusable(t, row, "number is not a positive whole number")
	})

	t.Run("rule 6: an unknown E text", func(t *testing.T) {
		row := invoiceRow(t)
		row.number, row.numberE = "", "A5"
		assertUnusable(t, row, "number is not a positive whole number")
	})

	t.Run("rule 7: repeated numbers get marks and report both rows", func(t *testing.T) {
		rows := []sheetRow{invoiceRow(t), invoiceRow(t), invoiceRow(t), invoiceRow(t), invoiceRow(t)}
		for index := range rows {
			rows[index].line = index + 2
		}
		rows[3].number, rows[3].numberE = "", "1"
		rows[4].number, rows[4].numberE = "", "1"

		made := planned(t, rows...)

		require.Len(t, made.documents, 5)
		assert.Equal(t, "1/bis/2024", made.documents[1].String())
		assert.Equal(t, "1/ter/2024", made.documents[2].String())
		assert.Equal(t, "1/E/2024", made.documents[3].String())
		assert.Equal(t, "1/E bis/2024", made.documents[4].String())
		assert.Equal(t, "same number as row 2, stored as 1/bis/2024", made.issues[0].reason)
		assert.Equal(t, 3, made.issues[0].line)
	})

	t.Run("rule 8: a negative amount is a credit note", func(t *testing.T) {
		row := invoiceRow(t)
		row.amount = "-50"

		made := planned(t, row)

		document := onlyDocument(t, made)
		assert.Equal(t, invoice.KindCreditNote, document.Kind)
		assert.Equal(t, amount.Money(-5000), document.GrossCents)
		assert.Equal(t, 1, made.years[0].creditNotes)
		assert.Nil(t, document.Settlement)
	})

	t.Run("rule 9: paid zero is no payment", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid = "0"

		assert.Nil(t, onlyDocument(t, planned(t, row)).Settlement)
	})

	t.Run("rule 9: paid text imports the document without payment", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid = "saldato"

		made := planned(t, row)

		assert.Nil(t, onlyDocument(t, made).Settlement)
		assert.Equal(t, []string{"paid amount is not a usable number, payment not imported"}, reasons(made))
	})

	t.Run("rule 9: paid with the opposite sign", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid = "-10"

		made := planned(t, row)

		assert.Nil(t, onlyDocument(t, made).Settlement)
		assert.Equal(t, amount.Money(-1000), made.years[0].notTakenPaidCents)
	})

	t.Run("rule 9: paid above the amount", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid, row.paidOn = "120", serial(t, testDate)

		made := planned(t, row)

		assert.Equal(t, amount.Money(10000), onlyDocument(t, made).Settlement.AmountCents)
		assert.Equal(t, amount.Money(2000), made.years[0].notTakenPaidCents)
		assert.Equal(t, []string{"paid amount above the invoice, 20.00 not taken over"}, reasons(made))
	})

	t.Run("rule 9: a paid credit note is paid back", func(t *testing.T) {
		row := invoiceRow(t)
		row.amount, row.paid, row.paidOn = "-50", "-60", serial(t, testDate)

		made := planned(t, row)

		assert.Equal(t, amount.Money(5000), onlyDocument(t, made).Settlement.AmountCents)
		assert.Equal(t, amount.Money(-5000), made.years[0].paidCents)
		assert.Equal(t, amount.Money(-1000), made.years[0].notTakenPaidCents)
	})

	t.Run("rule 10: a usable payment date is kept", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid, row.paidOn = "10", serial(t, "2025-01-02")

		settlement := onlyDocument(t, planned(t, row)).Settlement

		assert.Equal(t, "2025-01-02", settlement.Date)
		assert.Empty(t, settlement.Note)
	})

	t.Run("rule 9: digits as text in the paid cell are no payment", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid, row.asText.paid = "10", true

		made := planned(t, row)

		assert.Nil(t, onlyDocument(t, made).Settlement)
		assert.Equal(t, []string{"paid amount is not a usable number, payment not imported"}, reasons(made))
	})

	t.Run("rule 10: an unreadable payment date is noted and counted apart", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid, row.paidOn, row.asText.paidOn = "10", "primavera", true

		made := planned(t, row)

		settlement := onlyDocument(t, made).Settlement
		assert.Equal(t, testDate, settlement.Date)
		assert.Equal(t, "Data di pagamento non leggibile nel file: primavera", settlement.Note)
		assert.Equal(t, 1, made.years[0].unreadablePaidOn)
		assert.Zero(t, made.years[0].missingPaidOn)
		assert.Equal(t, []string{"payment date unusable"}, reasons(made))
	})

	t.Run("rule 10: a payment date without a paid amount is listed", func(t *testing.T) {
		row := invoiceRow(t)
		row.paidOn = serial(t, testDate)

		assert.Equal(t, []string{"payment date without a paid amount"}, reasons(planned(t, row)))
	})

	t.Run("every cell of a cash receipt is checked", func(t *testing.T) {
		row := invoiceRow(t)
		row.number, row.paid, row.paidOn, row.expected = "", "saldato", "ieri", "domani"

		made := planned(t, row)

		require.Len(t, made.receipts, 1)
		assert.Equal(t, []string{
			"paid amount is not a usable number, payment not imported", "payment date unusable",
			"expected payment date unusable, no due date",
		}, reasons(made))
	})

	t.Run("the cells of a refused row are listed before the refusal", func(t *testing.T) {
		row := invoiceRow(t)
		row.date, row.paid, row.expected = "", "saldato", "domani"

		assert.Equal(t, []string{
			"paid amount is not a usable number, payment not imported",
			"expected payment date unusable, no due date", "no invoice date",
		}, reasons(planned(t, row)))
	})

	t.Run("rule 10: no payment date takes the invoice date without listing", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid = "10"

		made := planned(t, row)

		settlement := onlyDocument(t, made).Settlement
		assert.Equal(t, testDate, settlement.Date)
		assert.Equal(t, missingPaidOn, settlement.Note)
		assert.Equal(t, 1, made.years[0].missingPaidOn)
		assert.Empty(t, made.issues)
	})

	t.Run("rule 10: a payment date in the future is listed", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid, row.paidOn = "10", serial(t, "2026-03-11")

		made := planned(t, row)

		settlement := onlyDocument(t, made).Settlement
		assert.Equal(t, testDate, settlement.Date)
		assert.Equal(t, "Data di pagamento non leggibile nel file: 2026-03-11", settlement.Note)
		assert.Equal(t, []string{"payment date unusable"}, reasons(made))
	})

	t.Run("rule 10: a payment date 365 days before the invoice is usable", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid, row.paidOn = "10", serial(t, "2023-03-02")

		made := planned(t, row)

		assert.Equal(t, "2023-03-02", onlyDocument(t, made).Settlement.Date)
		assert.Empty(t, made.issues)
	})

	t.Run("rule 10: a payment date earlier than that is listed", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid, row.paidOn = "10", serial(t, "2023-03-01")

		made := planned(t, row)

		assert.Equal(t, testDate, onlyDocument(t, made).Settlement.Date)
		assert.Equal(t, []string{"payment date unusable"}, reasons(made))
	})

	t.Run("rule 10: a payment three years before the invoice", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid, row.paidOn = "10", serial(t, "2021-03-01")

		settlement := onlyDocument(t, planned(t, row)).Settlement

		assert.Equal(t, testDate, settlement.Date)
		assert.Equal(t, "Data di pagamento non leggibile nel file: 2021-03-01", settlement.Note)
	})

	t.Run("rule 10: a payment in the year of an old sheet", func(t *testing.T) {
		row := sheetRow{
			line: 2, customer: customerName, date: serial(t, "2019-03-01"), number: "1", amount: "10", paid: "10",
			paidOn: serial(t, "2019-04-01"),
		}

		made, err := toPlan(workbook{years: []yearSheet{{year: 2019, rows: []sheetRow{row}}}}, today)

		require.NoError(t, err)
		assert.Equal(t, "2019-04-01", onlyDocument(t, made).Settlement.Date)
		assert.Empty(t, made.issues)
	})

	t.Run("a paid amount that differs from the cash receipt is listed", func(t *testing.T) {
		row := invoiceRow(t)
		row.number, row.paid = "", "40"

		made := planned(t, row)

		require.Len(t, made.receipts, 1)
		assert.Equal(t, amount.Money(10000), made.receipts[0].GrossCents)
		assert.Equal(t, amount.Money(4000), made.years[0].receiptPaidCents)
		assert.Equal(t, []string{"paid amount differs from the cash receipt, not taken over"}, reasons(made))
	})

	t.Run("a cash receipt without a paid amount is not listed", func(t *testing.T) {
		row := invoiceRow(t)
		row.number = ""

		assert.Empty(t, planned(t, row).issues)

		row.paid = "0"
		assert.Empty(t, planned(t, row).issues)
	})

	t.Run("rule 11: an unknown method is other with the text in the note", func(t *testing.T) {
		row := invoiceRow(t)
		row.paid, row.method, row.note = "10", "bonifco", "prima"

		document := onlyDocument(t, planned(t, row))

		assert.Equal(t, invoice.MethodOther, document.Settlement.Method)
		assert.Equal(t, "prima\nModalità pagamento: bonifco", document.Notes)
	})

	t.Run("rule 12: an expected date within 400 days is the due date", func(t *testing.T) {
		row := invoiceRow(t)
		row.expected = serial(t, "2025-04-05")

		assert.Equal(t, "2025-04-05", onlyDocument(t, planned(t, row)).DueDate)
	})

	t.Run("rule 12: an expected date after 400 days is listed", func(t *testing.T) {
		row := invoiceRow(t)
		row.expected = serial(t, "2025-04-06")

		made := planned(t, row)

		assert.Empty(t, onlyDocument(t, made).DueDate)
		assert.Equal(t, []string{"expected payment date unusable, no due date"}, reasons(made))
	})

	t.Run("rule 12: an expected date before the invoice", func(t *testing.T) {
		row := invoiceRow(t)
		row.expected = serial(t, "2024-02-29")

		assert.Empty(t, onlyDocument(t, planned(t, row)).DueDate)
	})

	t.Run("rule 12: no expected date is not listed", func(t *testing.T) {
		made := planned(t, invoiceRow(t))

		assert.Empty(t, onlyDocument(t, made).DueDate)
		assert.Empty(t, made.issues)
	})

	t.Run("rule 13: the note goes into the notes", func(t *testing.T) {
		row := invoiceRow(t)
		row.note = "consegnato"

		assert.Equal(t, "consegnato", onlyDocument(t, planned(t, row)).Notes)
	})

	t.Run("totals of a year add up", func(t *testing.T) {
		paid, unusable, receipt := invoiceRow(t), invoiceRow(t), invoiceRow(t)
		paid.paid = "150"
		unusable.date, unusable.paid = "", "7"
		receipt.number, receipt.amount = "", "25"

		totals := planned(t, paid, unusable, receipt, sheetRow{line: 5}).years[0]

		assert.Equal(t, yearTotals{
			year: testYear, read: 4, empty: 1, invoices: 1, receipts: 1, unusable: 1, missingPaidOn: 1,
			fileCents: 22500, invoicedCents: 10000, receiptCents: 2500, notTakenCents: 10000,
			filePaidCents: 15700, paidCents: 10000, notTakenPaidCents: 5700,
		}, totals)
	})
}

func TestRepeatMark(t *testing.T) {
	t.Run("fourth", func(t *testing.T) {
		assert.Equal(t, "quater", repeatMark(4))
	})

	t.Run("past the named marks", func(t *testing.T) {
		assert.Equal(t, "n.11", repeatMark(11))
	})
}

func TestCheck(t *testing.T) {
	t.Run("refuses rows that do not add up", func(t *testing.T) {
		require.Error(t, yearTotals{read: 1}.check())
	})

	t.Run("refuses amounts that do not add up", func(t *testing.T) {
		require.Error(t, yearTotals{fileCents: 1}.check())
	})
}
