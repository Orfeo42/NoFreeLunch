import type { components } from "../api/schema";

const DEFAULT_PERCENTAGE = "22";

type VatRate = components["schemas"]["VatRate"];

export const defaultVatRate = (rates: VatRate[]): VatRate | undefined =>
  rates.find((rate) => !rate.archived && rate.percentage === DEFAULT_PERCENTAGE);
