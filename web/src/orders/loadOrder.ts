import { api, ApiError } from "../api/client";
import type { Order } from "./order";

export const loadOrder = async (id: number, signal: AbortSignal): Promise<Order> => {
  const { data, response } = await api.GET("/api/v1/orders/{id}", {
    params: { path: { id } },
    signal,
  });
  if (data === undefined) {
    throw new ApiError(response.status, null);
  }
  return data;
};
