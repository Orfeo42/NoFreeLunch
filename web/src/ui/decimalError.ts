import { i18n } from "../i18n/i18n";
import { decimalText, isAmbiguousDecimal, parseDecimal } from "./decimal";

export const decimalError = (
  text: string,
  decimals: number,
  language: string,
  signed = false,
): string | null => {
  if (isAmbiguousDecimal(text, decimals, language, signed)) {
    const [whole = "", fraction = ""] = text.trim().split(/[.,]/);
    return i18n.t("decimalInput.ambiguous", {
      whole: `${whole}${fraction}`,
      decimal: decimalText(`${whole}.${fraction}`, language),
    });
  }
  return parseDecimal(text, decimals, language, signed) === null
    ? i18n.t("fieldErrors.invalid")
    : null;
};
