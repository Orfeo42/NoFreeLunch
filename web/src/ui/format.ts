import { i18n } from "../i18n/i18n";

const CENTS_PER_UNIT = 100;
const QUANTITY_DECIMALS = 3;

const locale = (): string => (i18n.resolvedLanguage === "en" ? "en-GB" : "it-IT");

export const formatDate = (date: string): string =>
  new Intl.DateTimeFormat(locale(), {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    timeZone: "UTC",
  }).format(new Date(`${date}T00:00:00Z`));

export const formatDateTime = (instant: string): string =>
  new Intl.DateTimeFormat(locale(), {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(new Date(instant));

export const formatAmount = (cents: number): string =>
  new Intl.NumberFormat(locale(), {
    style: "currency",
    currency: "EUR",
    useGrouping: "always",
  }).format(cents / CENTS_PER_UNIT);

export const formatQuantity = (value: string | number): string =>
  new Intl.NumberFormat(locale(), {
    maximumFractionDigits: QUANTITY_DECIMALS,
    useGrouping: "always",
  }).format(Number(value));
