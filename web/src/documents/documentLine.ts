import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { decimalText, parseDecimal } from "../ui/decimal";
import { decimalError } from "../ui/decimalError";
import { defaultVatRate } from "../vatRates/defaultVatRate";

export const MAX_LINES = 200;
export const DESCRIPTION_LENGTH = 500;
export const UNIT_LENGTH = 20;
export const QUANTITY_DECIMALS = 3;
export const PRICE_DECIMALS = 4;
const DEFAULT_QUANTITY = "1";

export type DocumentLine = Omit<
  components["schemas"]["OrderLine"],
  "invoiced_quantity" | "remaining_quantity"
>;
export type DocumentLineInput = components["schemas"]["OrderLineInput"];
export type VatRate = components["schemas"]["VatRate"];
export type ManagedVatRate = components["schemas"]["ManagedVatRate"];
export type TotalsLine = components["schemas"]["TotalsLineInput"];

export type LineValues = {
  key: string;
  id: number | null;
  order_line_id?: number | null;
  credited_line_id?: number | null;
  returned?: boolean;
  product_id: number | null;
  product_code: string;
  description: string;
  quantity: string;
  unit: string;
  net_unit_price: string;
  vat_rate_id: string;
  kept_rate: VatRate | null;
  picked_rate: VatRate | null;
};

export const LINE_FIELDS = [
  "product_id",
  "description",
  "quantity",
  "unit",
  "net_unit_price",
  "vat_rate_id",
] as const;

export type LineErrors = Partial<Record<(typeof LINE_FIELDS)[number] | "line", string>>;

const language = (): string => i18n.resolvedLanguage ?? "it";

let lineCount = 0;

export const blankLine = (rates: ManagedVatRate[], key?: string): LineValues => {
  lineCount += 1;
  const rate = defaultVatRate(rates);
  return {
    key: key ?? `new-${String(Date.now())}-${String(lineCount)}`,
    id: null,
    product_id: null,
    product_code: "",
    description: "",
    quantity: DEFAULT_QUANTITY,
    unit: "",
    net_unit_price: "",
    vat_rate_id: rate === undefined ? "" : String(rate.id),
    kept_rate: null,
    picked_rate: null,
  };
};

export const fromDocumentLine = (line: DocumentLine, key: string): LineValues => ({
  key,
  id: line.id,
  product_id: line.product_id,
  product_code: line.product_code,
  description: line.description,
  quantity: decimalText(line.quantity, language()),
  unit: line.unit,
  net_unit_price: decimalText(line.net_unit_price, language()),
  vat_rate_id: String(line.vat_rate.id),
  kept_rate: line.vat_rate,
  picked_rate: null,
});

export const pricedLine = (line: LineValues): TotalsLine | null => {
  const quantity = parseDecimal(line.quantity, QUANTITY_DECIMALS, language());
  const price = parseDecimal(line.net_unit_price, PRICE_DECIMALS, language());
  if (quantity === null || price === null || Number(quantity) <= 0 || line.vat_rate_id === "") {
    return null;
  }
  return { quantity, net_unit_price: price, vat_rate_id: Number(line.vat_rate_id) };
};

export const priceSignature = ({ quantity, net_unit_price, vat_rate_id }: TotalsLine): string =>
  `${quantity}|${net_unit_price}|${String(vat_rate_id)}`;

export const toLineInput = (line: LineValues): DocumentLineInput => {
  const priced = pricedLine(line);
  if (priced === null) {
    throw new Error("line not validated");
  }
  return {
    ...priced,
    id: line.id,
    product_id: line.product_id,
    description: line.description,
    unit: line.unit,
  };
};

const requiredDecimal = (value: string, decimals: number): string | null =>
  value.trim() === "" ? i18n.t("fieldErrors.required") : decimalError(value, decimals, language());

export const lineRules = {
  description: (value: string): string | null => {
    if (value.trim() === "") {
      return i18n.t("fieldErrors.required");
    }
    return value.length > DESCRIPTION_LENGTH ? i18n.t("fieldErrors.too_long") : null;
  },
  quantity: (value: string): string | null =>
    requiredDecimal(value, QUANTITY_DECIMALS) ??
    (Number(parseDecimal(value, QUANTITY_DECIMALS, language())) > 0
      ? null
      : i18n.t("fieldErrors.out_of_range")),
  unit: (value: string): string | null =>
    value.length > UNIT_LENGTH ? i18n.t("fieldErrors.too_long") : null,
  net_unit_price: (value: string): string | null => requiredDecimal(value, PRICE_DECIMALS),
  vat_rate_id: (value: string): string | null =>
    value === "" ? i18n.t("fieldErrors.required") : null,
};
