import { i18n } from "../i18n/i18n";
import { decimalText, parseDecimal } from "../ui/decimal";
import { decimalError } from "../ui/decimalError";

export const NOTE_LENGTH = 500;
const AMOUNT_DECIMALS = 2;
const CENTS = 100;

const language = (): string => i18n.resolvedLanguage ?? "it";

export const amountText = (cents: number): string =>
  decimalText((cents / CENTS).toFixed(AMOUNT_DECIMALS), language());

export const amountCents = (text: string): number | null => {
  const amount = parseDecimal(text, AMOUNT_DECIMALS, language());
  return amount === null ? null : Math.round(Number(amount) * CENTS);
};

export const amountError = (value: string): string | null => {
  if (value.trim() === "") {
    return i18n.t("fieldErrors.required");
  }
  return (
    decimalError(value, AMOUNT_DECIMALS, language()) ??
    (amountCents(value) === 0 ? i18n.t("fieldErrors.invalid") : null)
  );
};
