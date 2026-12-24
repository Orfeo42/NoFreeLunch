import { i18n } from "../i18n/i18n";
import { ApiError } from "./client";

export const fieldErrors = (error: unknown): Record<string, string> => {
  if (!(error instanceof ApiError)) {
    return {};
  }
  return Object.fromEntries(
    (error.problem?.errors ?? []).map(({ location, code }) => [
      location.replace(/^body\./, "").replace(/\[(\d+)\]/g, ".$1"),
      i18n.t(`fieldErrors.${code}`),
    ]),
  );
};
