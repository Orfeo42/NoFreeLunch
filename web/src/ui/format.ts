import { i18n } from "../i18n/i18n";

const CENTS_DECIMALS = 2;
const PRICE_MIN_DECIMALS = 2;
const PRICE_MAX_DECIMALS = 4;
const QUANTITY_DECIMALS = 3;
const PERCENTAGE_DECIMALS = 2;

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

const formatters = new Map<string, Intl.NumberFormat>();

const isNumericText = (text: string): text is Intl.StringNumericLiteral =>
  /^-?\d+(\.\d+)?$/.test(text);

const formatDecimal = (text: string, options: Intl.NumberFormatOptions): string => {
  if (!isNumericText(text)) {
    return text;
  }
  const key = `${locale()} ${JSON.stringify(options)}`;
  const formatter =
    formatters.get(key) ?? new Intl.NumberFormat(locale(), { useGrouping: "always", ...options });
  formatters.set(key, formatter);
  return formatter.format(text);
};

const decimalOfCents = (cents: number): string => {
  const digits = String(Math.abs(cents)).padStart(CENTS_DECIMALS + 1, "0");
  const sign = cents < 0 ? "-" : "";
  return `${sign}${digits.slice(0, -CENTS_DECIMALS)}.${digits.slice(-CENTS_DECIMALS)}`;
};

export const formatAmount = (cents: number): string =>
  formatDecimal(decimalOfCents(cents), { style: "currency", currency: "EUR" });

export const formatCompactAmount = (cents: number): string =>
  formatDecimal(decimalOfCents(cents), {
    style: "currency",
    currency: "EUR",
    notation: "compact",
    minimumFractionDigits: 0,
    maximumFractionDigits: 2,
  });

export const formatMonth = (month: string, style: "short" | "long"): string =>
  new Intl.DateTimeFormat(locale(), {
    month: style,
    year: style === "short" ? "2-digit" : "numeric",
    timeZone: "UTC",
  }).format(new Date(`${month}-01T00:00:00Z`));

export const formatPrice = (value: string): string =>
  formatDecimal(value, {
    style: "currency",
    currency: "EUR",
    minimumFractionDigits: PRICE_MIN_DECIMALS,
    maximumFractionDigits: PRICE_MAX_DECIMALS,
  });

export const formatQuantity = (value: string): string =>
  formatDecimal(value, { maximumFractionDigits: QUANTITY_DECIMALS });

export const formatStockQuantity = (value: string, unit: string): string =>
  unit === "" ? formatQuantity(value) : `${formatQuantity(value)} ${unit}`;

export const formatPercentage = (value: string): string =>
  formatDecimal(value, {
    style: "unit",
    unit: "percent",
    maximumFractionDigits: PERCENTAGE_DECIMALS,
  });
