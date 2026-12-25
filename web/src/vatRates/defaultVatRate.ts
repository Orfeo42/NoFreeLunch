import type { components } from "../api/schema";

type ManagedVatRate = components["schemas"]["ManagedVatRate"];

export const defaultVatRate = (rates: ManagedVatRate[]): ManagedVatRate | undefined =>
  rates.find((rate) => !rate.archived && rate.default);
