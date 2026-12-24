import { useSearchParams } from "react-router";
import type { Sort } from "./DataTable";
import { parseWholeNumber } from "./wholeNumber";

export const LIST_PAGE_SIZE = 20;
export const SEARCH_LENGTH = 100;
export const STATUSES = ["active", "archived", "all"] as const;
const DIRECTIONS = ["asc", "desc"] as const;

export type Status = (typeof STATUSES)[number];

export type ListState<S extends string = string> = {
  search: string;
  status: Status;
  sort: S;
  direction: Sort["direction"];
  page: number;
  setSearch: (search: string) => void;
  setStatus: (status: string) => void;
  setSort: (sort: Sort) => void;
  setPage: (page: number) => void;
  replacePage: (page: number) => void;
  clear: () => void;
};

export const useListParams = <S extends string>(
  sorts: readonly [S, ...S[]],
  defaultDirection: Sort["direction"] = "asc",
): ListState<S> => {
  const [params, setParams] = useSearchParams();
  const search = params.get("search") ?? "";
  const page = parseWholeNumber(params.get("page") ?? "");
  const current = {
    search: search.length > SEARCH_LENGTH ? "" : search,
    status: STATUSES.find((status) => status === params.get("status")) ?? STATUSES[0],
    sort: sorts.find((sort) => sort === params.get("sort")) ?? sorts[0],
    direction:
      DIRECTIONS.find((direction) => direction === params.get("direction")) ?? defaultDirection,
    page: page === null || page < 1 ? 1 : page,
  };

  const write = (change: Partial<typeof current>, replace: boolean): void => {
    const next = { ...current, page: 1, ...change };
    const query = new URLSearchParams();
    if (next.search !== "") {
      query.set("search", next.search);
    }
    if (next.status !== STATUSES[0]) {
      query.set("status", next.status);
    }
    if (next.sort !== sorts[0]) {
      query.set("sort", next.sort);
    }
    if (next.direction !== defaultDirection) {
      query.set("direction", next.direction);
    }
    if (next.page !== 1) {
      query.set("page", String(next.page));
    }
    setParams(query, { replace, preventScrollReset: true });
  };

  return {
    ...current,
    setSearch: (value) => {
      write({ search: value }, true);
    },
    setStatus: (value) => {
      write({ status: STATUSES.find((status) => status === value) ?? STATUSES[0] }, false);
    },
    setSort: ({ field, direction }) => {
      write({ sort: sorts.find((sort) => sort === field) ?? sorts[0], direction }, false);
    },
    setPage: (value) => {
      write({ page: value }, false);
    },
    replacePage: (value) => {
      write({ page: value }, true);
    },
    clear: () => {
      write({ search: "", status: STATUSES[0] }, false);
    },
  };
};
