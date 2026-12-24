import { parseWholeNumber } from "../ui/wholeNumber";

const isId = (text: string): boolean => (parseWholeNumber(text) ?? 0) > 0;

const isDate = (text: string): boolean => {
  const date = new Date(`${text}T00:00:00Z`);
  return !Number.isNaN(date.getTime()) && date.toISOString().startsWith(`${text}T`);
};

export const DOCUMENT_FILTERS = { customer_id: isId, from: isDate, to: isDate };
