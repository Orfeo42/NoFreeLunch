import type { components } from "../api/schema";

export type Order = components["schemas"]["Order"];
export type OrderSummary = components["schemas"]["OrderSummary"];
export type OrderInput = components["schemas"]["OrderInput"];

export const ORDERS_KEY = ["orders"] as const;
export const ORDER_LIST_KEY = [...ORDERS_KEY, "list"] as const;

export const ORDER_STATUSES = [
  "all",
  "to_invoice",
  "open",
  "partly_invoiced",
  "invoiced",
  "closed",
  "cancelled",
] as const;

export const NEW_ORDER: Order = {
  id: 0,
  number: 0,
  year: 0,
  customer_id: 0,
  customer_name: "",
  date: "",
  expected_delivery_date: null,
  notes: "",
  status: "open",
  actions: ["edit"],
  lines: [],
  totals: { net_cents: 0, vat_cents: 0, gross_cents: 0, vat_summary: [] },
  version: 0,
};

export const orderNumber = ({ number, year }: Pick<Order, "number" | "year">): string =>
  `${String(number)}/${String(year)}`;
