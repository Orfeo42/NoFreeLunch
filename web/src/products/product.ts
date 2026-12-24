import type { components } from "../api/schema";

export type Product = components["schemas"]["Product"];

export const PRODUCTS_KEY = ["products"] as const;

export const NEW_PRODUCT: Product = {
  id: 0,
  code: "",
  name: "",
  description: "",
  unit: "",
  net_unit_price: "",
  vat_rate: {
    id: 0,
    percentage: "",
    description: "",
    exemption_reason: "",
    archived: false,
    version: 0,
  },
  kind: "goods",
  track_stock: false,
  minimum_quantity: null,
  archived: false,
  version: 0,
};
