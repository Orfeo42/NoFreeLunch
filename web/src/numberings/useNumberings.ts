import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { NUMBERING_LIST_KEY } from "./queryKeys";

type NumberingList = components["schemas"]["NumberingList"];

export const useNumberings = (
  status: "active" | "archived" | "all",
  year: number | undefined,
  staleTime: number,
): UseQueryResult<NumberingList> =>
  useQuery({
    queryKey: [...NUMBERING_LIST_KEY, status, year ?? null],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/numberings", {
        params: { query: { status, year } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    placeholderData: keepPreviousData,
    staleTime,
    gcTime: 0,
  });
