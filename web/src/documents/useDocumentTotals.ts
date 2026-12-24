import { useDebouncedValue } from "@mantine/hooks";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { priceSignature, pricedLine } from "./documentLine";
import type { LineValues, TotalsLine } from "./documentLine";

const DELAY_MS = 300;

export type Totals = components["schemas"]["DocumentTotals"];

export type DocumentTotalsState = {
  totals: Totals | undefined;
  amounts: ReadonlyMap<string, number>;
  incomplete: boolean;
  updating: boolean;
  failure: Error | null;
  retry: () => void;
};

const NO_AMOUNTS: ReadonlyMap<string, number> = new Map();

const totalsBody = (lines: LineValues[]): TotalsLine[] | null => {
  const priced = lines.map(pricedLine).filter((line) => line !== null);
  return lines.length > 0 && priced.length === lines.length ? priced : null;
};

export const useDocumentTotals = (lines: LineValues[]): DocumentTotalsState => {
  const [settled] = useDebouncedValue(lines, DELAY_MS);
  const body = totalsBody(settled);
  const query = useQuery({
    queryKey: ["document-totals", body],
    queryFn: async ({ signal }) => {
      const sent = body ?? [];
      const { data, response } = await api.POST("/api/v1/document-totals", {
        body: { lines: sent },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return {
        totals: data.totals,
        amounts: new Map(
          sent.map((line, index) => [priceSignature(line), data.line_net_cents[index] ?? 0]),
        ),
      };
    },
    enabled: body !== null,
    staleTime: Infinity,
    gcTime: 0,
    placeholderData: keepPreviousData,
  });
  const current = totalsBody(lines);
  const behind = JSON.stringify(current) !== JSON.stringify(body);
  const failure = behind ? null : query.error;

  return {
    totals: current === null || failure !== null ? undefined : query.data?.totals,
    amounts: query.data?.amounts ?? NO_AMOUNTS,
    incomplete: current === null,
    updating: current !== null && (behind || query.isFetching),
    failure,
    retry: () => {
      void query.refetch();
    },
  };
};
