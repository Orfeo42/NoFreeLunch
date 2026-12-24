import type { components } from "../api/schema";

export type CashReceipt = components["schemas"]["CashReceipt"];

export const CASH_RECEIPT_KEY = ["cash-receipts"] as const;

export const CASH_RECEIPT_STATUSES = ["all", "active", "cancelled"] as const;
