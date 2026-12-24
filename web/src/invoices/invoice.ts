import type { components } from "../api/schema";
import { fromDocumentLine } from "../documents/documentLine";
import type { LineValues } from "../documents/documentLine";
import { i18n } from "../i18n/i18n";
import type { Order } from "../orders/order";
import { decimalText } from "../ui/decimal";

export type Invoice = components["schemas"]["Invoice"];
export type InvoiceSummary = components["schemas"]["InvoiceSummary"];
export type InvoiceInput = components["schemas"]["InvoiceInput"];

export const INVOICES_KEY = ["invoices"] as const;
export const INVOICE_LIST_KEY = [...INVOICES_KEY, "list"] as const;

const THOUSANDTHS = 1000;

export const NEW_INVOICE: Invoice = {
  id: 0,
  order_id: null,
  order_number: null,
  order_year: null,
  customer_id: 0,
  customer_name: "",
  date: "",
  due_date: "",
  status: "draft",
  notes: "",
  lines: [],
  totals: { net_cents: 0, vat_cents: 0, gross_cents: 0, vat_summary: [] },
  version: 0,
};

export const fromOrderLine = (line: Order["lines"][number], quantity: string): LineValues => ({
  ...fromDocumentLine(line, `order-line-${String(line.id)}`),
  id: null,
  order_line_id: line.id,
  quantity: decimalText(quantity, i18n.resolvedLanguage ?? "it"),
});

export const availableQuantity = (line: Order["lines"][number], invoice: Invoice): string => {
  const thousandths = invoice.lines
    .filter((held) => held.order_line_id === line.id)
    .reduce(
      (sum, held) => sum + Math.round(Number(held.quantity) * THOUSANDTHS),
      Math.round(Number(line.remaining_quantity) * THOUSANDTHS),
    );
  return String(thousandths / THOUSANDTHS);
};
