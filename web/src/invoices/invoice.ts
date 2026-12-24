import type { components } from "../api/schema";
import { fromDocumentLine, PRICE_DECIMALS, QUANTITY_DECIMALS } from "../documents/documentLine";
import type { LineValues } from "../documents/documentLine";
import { i18n } from "../i18n/i18n";
import { orderNumber } from "../orders/order";
import type { Order } from "../orders/order";
import { decimalText } from "../ui/decimal";

export type Invoice = components["schemas"]["Invoice"];
export type InvoiceSummary = components["schemas"]["InvoiceSummary"];
export type InvoiceInput = components["schemas"]["InvoiceInput"];

const QUANTITY_UNITS = 10 ** QUANTITY_DECIMALS;
const PRICE_UNITS = 10 ** PRICE_DECIMALS;
const CENTS = 100;
const PRICE_UNITS_PER_CENT = PRICE_UNITS / CENTS;

export const INVOICES_KEY = ["invoices"] as const;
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
  number: null,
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
  can_credit: false,
};

export const invoiceNumber = ({ number, year }: Pick<Invoice, "number" | "year">): string | null =>
  number === null || year === null ? null : orderNumber({ number, year });

export const fromInvoiceLine = (
  line: Invoice["lines"][number],
  remainingNetCents: number,
): LineValues => {
  const values: LineValues = {
    ...fromDocumentLine(line, `credit-line-${String(line.id)}`),
    id: null,
    credited_line_id: line.id,
    returned: false,
  };
  if (Math.abs(remainingNetCents) >= Math.abs(line.net_cents)) {
    return values;
  }
  const language = i18n.resolvedLanguage ?? "it";
  const remaining = Math.abs(remainingNetCents) * PRICE_UNITS_PER_CENT * QUANTITY_UNITS;
  const price = Math.round(Number(line.net_unit_price) * PRICE_UNITS);
  const quantity = price === 0 ? 0 : Math.floor(remaining / Math.abs(price));
  if (quantity > 0) {
    return { ...values, quantity: decimalText(String(quantity / QUANTITY_UNITS), language) };
  }
  const lowered = Math.floor(remaining / Math.round(Number(line.quantity) * QUANTITY_UNITS));
  return {
    ...values,
    net_unit_price: decimalText(String((Math.sign(price) * lowered) / PRICE_UNITS), language),
  };
};

export const fromOrderLine = (line: Order["lines"][number], quantity: string): LineValues => ({
  ...fromDocumentLine(line, `order-line-${String(line.id)}`),
  id: null,
  order_line_id: line.id,
  quantity: decimalText(quantity, i18n.resolvedLanguage ?? "it"),
});
