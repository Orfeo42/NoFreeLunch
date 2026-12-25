import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";

type PaymentTerm = components["schemas"]["PaymentTerm"];
type TermLength = Pick<PaymentTerm, "days" | "end_of_month">;

export const termLength = ({ days, end_of_month }: TermLength): string => {
  if (end_of_month && days === 0) {
    return i18n.t("termLength.endOfMonth");
  }
  const length = i18n.t("termLength.days", { count: days });
  return end_of_month ? i18n.t("termLength.withEndOfMonth", { length }) : length;
};

export const termName = (term: TermLength & Pick<PaymentTerm, "description">): string => {
  const length = termLength(term);
  return term.description.toLowerCase() === length.toLowerCase()
    ? term.description
    : i18n.t("termLength.named", { description: term.description, length });
};
