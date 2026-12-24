import { i18n } from "../i18n/i18n";
import { ApiError } from "./client";
import type { components } from "./schema";

export type FieldTexts = Partial<
  Record<string, Partial<Record<components["schemas"]["FieldError"]["code"], string>>>
>;

export const fieldErrors = (error: unknown, texts: FieldTexts = {}): Record<string, string> => {
  if (!(error instanceof ApiError)) {
    return {};
  }
  return Object.fromEntries(
    (error.problem?.errors ?? []).map(({ location, code }) => {
      const path = location.replace(/^body\./, "").replace(/\[(\d+)\]/g, ".$1");
      return [path, texts[path]?.[code] ?? i18n.t(`fieldErrors.${code}`)];
    }),
  );
};
