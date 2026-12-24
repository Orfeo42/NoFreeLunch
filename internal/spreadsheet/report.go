package spreadsheet

import (
	"fmt"
	"strings"

	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
)

func toReport(made plan, ignored []string, customers matching, taken []invoice.Number) string {
	var text strings.Builder
	if len(ignored) > 0 {
		fmt.Fprintf(&text, "Ignored sheets: %s\n", strings.Join(ignored, ", "))
	}
	for _, year := range made.years {
		writeYear(&text, year)
	}
	fmt.Fprintf(&text, "\nCustomers: %d new, %d matched\n", len(customers.created), customers.matched)
	if len(customers.similar) > 0 {
		text.WriteString("\nSimilar customer names, not merged:\n")
		for _, group := range customers.similar {
			fmt.Fprintf(&text, "  %s\n", strings.Join(group, " | "))
		}
	}
	if len(made.issues) > 0 {
		text.WriteString("\nRows to check (sheet row: reason):\n")
		for _, found := range made.issues {
			fmt.Fprintf(&text, "  %d %d: %s\n", found.year, found.line, found.reason)
		}
	}
	if len(taken) > 0 {
		text.WriteString("\nNumbers of the file already in the database:\n")
		for _, number := range taken {
			fmt.Fprintf(&text, "  %s\n", number)
		}
	}
	return text.String()
}

func writeYear(text *strings.Builder, year yearTotals) {
	fmt.Fprintf(text, "\nYear %d\n", year.year)
	fmt.Fprintf(text, "  rows read: %d\n", year.read)
	fmt.Fprintf(text, "  empty rows: %d\n", year.empty)
	fmt.Fprintf(text, "  invoices: %d\n", year.invoices)
	fmt.Fprintf(text, "  credit notes: %d\n", year.creditNotes)
	fmt.Fprintf(text, "  cash receipts: %d\n", year.receipts)
	fmt.Fprintf(text, "  unusable rows: %d\n", year.unusable)
	fmt.Fprintf(text, "  payments without a date in the file: %d\n", year.missingPaidOn)
	fmt.Fprintf(text, "  amounts in the file: %s\n", year.fileCents)
	fmt.Fprintf(text, "  invoiced total: %s\n", year.invoicedCents)
	fmt.Fprintf(text, "  cash receipt total: %s\n", year.receiptCents)
	fmt.Fprintf(text, "  amounts not taken over: %s\n", year.notTakenCents)
	fmt.Fprintf(text, "  paid amounts in the file: %s\n", year.filePaidCents)
	fmt.Fprintf(text, "  paid total: %s\n", year.paidCents)
	fmt.Fprintf(text, "  paid amounts on cash receipt rows: %s\n", year.receiptPaidCents)
	fmt.Fprintf(text, "  paid amounts not taken over: %s\n", year.notTakenPaidCents)
}
