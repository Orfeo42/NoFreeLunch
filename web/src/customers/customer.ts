import type { components } from "../api/schema";

export type Customer = components["schemas"]["Customer"];

export const CUSTOMERS_KEY = ["customers"] as const;

export const NEW_ID = "new";

export const NEW_CUSTOMER: Customer = {
  id: 0,
  kind: "business",
  name: "",
  vat_number: "",
  tax_code: "",
  address: { street: "", postal_code: "", city: "", province: "", country: "IT" },
  email: "",
  phone: "",
  notes: "",
  payment_terms_days: null,
  archived: false,
  version: 0,
};
