import { i18n } from "../i18n/i18n";
import { ApiError, NetworkError } from "./client";

export const errorMessage = (error: unknown): string => {
  if (error instanceof NetworkError) {
    return i18n.t("apiError.unreachable");
  }
  if (error instanceof ApiError && error.problem !== null) {
    return i18n.t(`errors.${error.problem.code}`);
  }
  return i18n.t("apiError.generic");
};
