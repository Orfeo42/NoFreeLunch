import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { VAT_RATE_LIST_KEY } from "./queryKeys";

type VatRateList = components["schemas"]["VatRateList"];

export const useVatRates = (status: "active" | "archived" | "all"): UseQueryResult<VatRateList> =>
  useQuery({
    queryKey: [...VAT_RATE_LIST_KEY, status],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/vat-rates", {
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
