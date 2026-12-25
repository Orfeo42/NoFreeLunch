import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { PAYMENT_TERM_LIST_KEY } from "./queryKeys";

type PaymentTermList = components["schemas"]["PaymentTermList"];

export const usePaymentTerms = (
  status: "active" | "archived" | "all",
): UseQueryResult<PaymentTermList> =>
  useQuery({
    queryKey: [...PAYMENT_TERM_LIST_KEY, status],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/payment-terms", {
        params: { query: { status } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    placeholderData: keepPreviousData,
  });
