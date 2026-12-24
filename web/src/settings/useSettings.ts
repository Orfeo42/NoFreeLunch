import { useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { SETTINGS_KEY } from "./queryKeys";

export const useSettings = (): UseQueryResult<components["schemas"]["SettingList"]> =>
  useQuery({
    queryKey: SETTINGS_KEY,
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/settings", { signal });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
  });
