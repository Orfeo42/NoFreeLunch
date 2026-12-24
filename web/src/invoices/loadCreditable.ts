import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";

export const loadCreditable = async (
  id: number,
  signal: AbortSignal,
): Promise<components["schemas"]["Creditable"]> => {
  const { data, response } = await api.GET("/api/v1/invoices/{id}/creditable", {
    params: { path: { id } },
    signal,
  });
  if (data === undefined) {
    throw new ApiError(response.status, null);
  }
  return data;
};
