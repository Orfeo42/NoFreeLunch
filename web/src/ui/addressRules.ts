import { hasLength, isNotEmpty } from "@mantine/form";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";

const STREET_LENGTH = 200;
const POSTAL_CODE_LENGTH = 16;
const CITY_LENGTH = 100;
const PROVINCE_LENGTH = 50;

type Rules = Record<keyof components["schemas"]["Address"], ReturnType<typeof hasLength>>;

export const addressRules = (): Rules => {
  const tooLong = i18n.t("fieldErrors.too_long");
  return {
    street: hasLength({ max: STREET_LENGTH }, tooLong),
    postal_code: hasLength({ max: POSTAL_CODE_LENGTH }, tooLong),
    city: hasLength({ max: CITY_LENGTH }, tooLong),
    province: hasLength({ max: PROVINCE_LENGTH }, tooLong),
    country: isNotEmpty(i18n.t("fieldErrors.required")),
  };
};
