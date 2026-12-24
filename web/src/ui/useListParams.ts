import { useSearchParams } from "react-router";
import type { Sort } from "./DataTable";
import { parseWholeNumber } from "./wholeNumber";

export const LIST_PAGE_SIZE = 20;
export const SEARCH_LENGTH = 100;
export const STATUSES = ["active", "archived", "all"] as const;
const DIRECTIONS = ["asc", "desc"] as const;
const STATUS_FILTER = "status";

export type Status = (typeof STATUSES)[number];

type FilterRule = readonly [string, ...string[]] | ((text: string) => boolean);

type FilterRules = Record<string, FilterRule>;

type FilterValue<R> = R extends readonly string[] ? R[number] : string;

type Filters<F extends FilterRules, A extends boolean> = {
  [K in keyof F]: FilterValue<F[K]>;
} & (A extends true ? { status: Status } : unknown);

export type ListState<S extends string = string> = {
  search: string;
  sort: S;
  direction: Sort["direction"];
  page: number;
  archive: boolean;
  filters: Record<string, string>;
  setFilter: (name: string, value: string) => void;
  setSearch: (search: string) => void;
  setSort: (sort: Sort) => void;
  setPage: (page: number) => void;
  replacePage: (page: number) => void;
  clear: () => void;
  filtered: boolean;
};

type Options<S extends string, F extends FilterRules, A extends boolean> = {
  sorts: readonly [S, ...S[]];
  direction?: Sort["direction"];
  archive?: A;
  filters?: F;
};

const emptyValue = (rule: FilterRule): string => (typeof rule === "function" ? "" : rule[0]);

const readValue = (rule: FilterRule, text: string): string => {
  if (typeof rule === "function") {
    return rule(text) ? text : "";
  }
  return rule.find((value) => value === text) ?? rule[0];
};

export const useListParams = <
  S extends string,
  const F extends FilterRules = FilterRules,
  const A extends boolean = false,
>({
  sorts,
  direction: defaultDirection = "asc",
  archive,
  filters: filterRules,
}: Options<S, F, A>): ListState<S> & { filters: Filters<F, A> } => {
  const [params, setParams] = useSearchParams();
  const search = params.get("search") ?? "";
  const page = parseWholeNumber(params.get("page") ?? "");
  const rules: FilterRules = {
    ...(archive === true ? { [STATUS_FILTER]: STATUSES } : {}),
    ...filterRules,
  };
  const filters: Record<string, string> = Object.fromEntries(
    Object.entries(rules).map(([name, rule]) => [name, readValue(rule, params.get(name) ?? "")]),
  );
  const defaults: Record<string, string> = Object.fromEntries(
    Object.entries(rules).map(([name, rule]) => [name, emptyValue(rule)]),
  );
  const current = {
    search: search.length > SEARCH_LENGTH ? "" : search,
    sort: sorts.find((sort) => sort === params.get("sort")) ?? sorts[0],
    direction:
      DIRECTIONS.find((direction) => direction === params.get("direction")) ?? defaultDirection,
    page: page === null || page < 1 ? 1 : page,
    filters,
  };

  const write = (change: Partial<typeof current>, replace: boolean, flushSync = false): void => {
    const next = { ...current, page: 1, ...change };
    const query = new URLSearchParams();
    const writeFilter = (name: string): void => {
      const value = next.filters[name];
      if (value !== undefined && value !== defaults[name]) {
        query.set(name, value);
      }
    };
    if (next.search !== "") {
      query.set("search", next.search);
    }
    if (archive === true) {
      writeFilter(STATUS_FILTER);
    }
    if (next.sort !== sorts[0]) {
      query.set("sort", next.sort);
    }
    if (next.direction !== defaultDirection) {
      query.set("direction", next.direction);
    }
    Object.keys(rules)
      .filter((name) => archive !== true || name !== STATUS_FILTER)
      .forEach(writeFilter);
    if (next.page !== 1) {
      query.set("page", String(next.page));
    }
    setParams(query, { replace, preventScrollReset: true, flushSync });
  };

  return {
    ...current,
    archive: archive === true,
    filters: current.filters as Filters<F, A>,
    filtered:
      current.search !== "" ||
      Object.entries(current.filters).some(([name, value]) => value !== defaults[name]),
    setFilter: (name, value) => {
      const rule = rules[name];
      if (rule !== undefined) {
        write(
          { filters: { ...current.filters, [name]: readValue(rule, value) } },
          typeof rule === "function",
          typeof rule === "function",
        );
      }
    },
    setSearch: (value) => {
      write({ search: value }, true);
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
      write({ search: "", filters: defaults }, false);
    },
  };
};
