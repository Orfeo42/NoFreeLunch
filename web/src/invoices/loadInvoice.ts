import { api, ApiError } from "../api/client";
import type { Invoice } from "./invoice";

export const loadInvoice = async (id: number, signal: AbortSignal): Promise<Invoice> => {
  const { data, response } = await api.GET("/api/v1/invoices/{id}", {
    params: { path: { id } },
    signal,
  });
  if (data === undefined) {
    throw new ApiError(response.status, null);
  }
  return data;
};
