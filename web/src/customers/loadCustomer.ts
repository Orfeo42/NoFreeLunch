import { api, ApiError } from "../api/client";
import type { Customer } from "./customer";

export const loadCustomer = async (id: number, signal: AbortSignal): Promise<Customer> => {
  const { data, response } = await api.GET("/api/v1/customers/{id}", {
    params: { path: { id } },
    signal,
  });
  if (data === undefined) {
    throw new ApiError(response.status, null);
  }
  return data;
};
