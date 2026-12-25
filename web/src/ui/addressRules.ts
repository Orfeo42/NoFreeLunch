import { hasLength, isNotEmpty } from "@mantine/form";
import type { ReactNode } from "react";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";

const STREET_LENGTH = 200;
const POSTAL_CODE_LENGTH = 16;
const CITY_LENGTH = 100;
const PROVINCE_LENGTH = 50;

const ITALY = "IT";

export const needsItalianData = (country: string): boolean => country === ITALY || country === "";

type Address = components["schemas"]["Address"];

type Rule = (value: string, values: { address: Address }) => ReactNode;

export const addressRules = (
  postalCodeRequired: "always" | "in_italy",
): Record<keyof Address, Rule> => {
  const required = i18n.t("fieldErrors.required");
  const tooLong = i18n.t("fieldErrors.too_long");
  const street = hasLength({ max: STREET_LENGTH }, tooLong);
  const postalCode = hasLength({ max: POSTAL_CODE_LENGTH }, tooLong);
  const city = hasLength({ max: CITY_LENGTH }, tooLong);
  return {
    street: (value) => (value.trim() === "" ? required : street(value)),
    postal_code: (value, { address }) =>
      value.trim() === "" && (postalCodeRequired === "always" || needsItalianData(address.country))
        ? required
        : postalCode(value),
    city: (value) => (value.trim() === "" ? required : city(value)),
    province: hasLength({ max: PROVINCE_LENGTH }, tooLong),
    country: isNotEmpty(required),
  };
};
