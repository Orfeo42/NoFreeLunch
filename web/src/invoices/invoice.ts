import type { components } from "../api/schema";
import { fromDocumentLine } from "../documents/documentLine";
import type { LineValues } from "../documents/documentLine";
import { i18n } from "../i18n/i18n";
import { orderNumber } from "../orders/order";
import type { Order } from "../orders/order";
import { decimalText } from "../ui/decimal";

export type Invoice = components["schemas"]["Invoice"];
export type InvoiceSummary = components["schemas"]["InvoiceSummary"];
export type InvoiceInput = components["schemas"]["InvoiceInput"];

export const INVOICES_KEY = ["invoices"] as const;
export const PROPOSED_DUE_DATE_KEY = ["proposed-due-date"] as const;
export const INVOICE_LIST_KEY = [...INVOICES_KEY, "list"] as const;

export const INVOICE_KINDS = ["all", "invoice", "credit_note"] as const;
export const INVOICE_STATUSES = ["all", "draft", "issued", "cancelled"] as const;
export const PAYMENT_STATUSES = [
  "all",
  "owed",
  "unpaid",
  "partly_paid",
  "overdue",
  "paid",
  "credit_left",
] as const;

export const CANCEL_BLOCKED_TEXTS = {
  payments: "payments.reverseFirst",
  credits: "creditNotes.reverseFirst",
  credit_notes: "creditNotes.blocksCancel",
  credit_used: "creditNotes.usedFirst",
} as const satisfies Record<NonNullable<Invoice["cancel_block"]>, string>;

export const NEW_INVOICE: Invoice = {
  id: 0,
  order_id: null,
  order_number: null,
  order_year: null,
  customer_id: 0,
  customer_name: "",
  date: "",
  due_date: null,
  status: "draft",
  notes: "",
  lines: [],
  totals: { net_cents: 0, vat_cents: 0, gross_cents: 0, vat_summary: [] },
  gross_cents: 0,
  version: 0,
  number: null,
  number_mark: "",
  imported: false,
  year: null,
  issued_at: null,
  cancelled_at: null,
  cancel_reason: "",
  company: null,
  customer: null,
  paid_cents: 0,
  owed_cents: 0,
  payment_status: null,
  payments: [],
  kind: "invoice",
  credited_invoice: null,
  credit_notes: [],
  credited_cents: 0,
  credit_uses: [],
  cancel_block: null,
  actions: [],
};

export const invoiceNumber = ({
  number,
  number_mark,
  year,
}: Pick<Invoice, "number" | "number_mark" | "year">): string | null => {
  if (number === null || year === null) {
    return null;
  }
  return number_mark === ""
    ? orderNumber({ number, year })
    : `${String(number)}/${number_mark}/${String(year)}`;
};

export const fromInvoiceLine = (
  line: Invoice["lines"][number],
  proposal: components["schemas"]["CreditableLine"]["proposal"],
): LineValues => ({
  ...fromDocumentLine({ ...line, ...proposal }, `credit-line-${String(line.id)}`),
  id: null,
  credited_line_id: line.id,
  returned: false,
});

export const fromOrderLine = (line: Order["lines"][number], quantity: string): LineValues => ({
  ...fromDocumentLine(line, `order-line-${String(line.id)}`),
  id: null,
  order_line_id: line.id,
  quantity: decimalText(quantity, i18n.resolvedLanguage ?? "it"),
});
