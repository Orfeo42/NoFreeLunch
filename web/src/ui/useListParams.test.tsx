import { act, screen } from "@testing-library/react";
import type { JSX } from "react";
import { describe, expect, it } from "vitest";
import userEvent from "@testing-library/user-event";
import { testRoutes } from "./testRender";
import { useListParams } from "./useListParams";
import type { ListState } from "./useListParams";

const CHANGES: Record<string, (list: ListState) => void> = {
  all: (list) => {
    list.setFilter("status", "all");
  },
  second: (list) => {
    list.setPage(2);
  },
  byCity: (list) => {
    list.setSort({ field: "city", direction: "desc" });
  },
  byName: (list) => {
    list.setSort({ field: "name", direction: "asc" });
  },
  clear: (list) => {
    list.clear();
  },
  search: (list) => {
    list.setSearch("ab");
  },
};

const Harness = (): JSX.Element => {
  const list = useListParams({ sorts: ["name", "city"], archive: true });
  const { search, sort, direction, page, filters } = list;
  const { status } = filters;

  return (
    <>
      <output>{JSON.stringify({ search, status, sort, direction, page })}</output>
      {Object.entries(CHANGES).map(([name, run]) => (
        <button
          key={name}
          type="button"
          onClick={() => {
            run(list);
          }}
        >
          {name}
        </button>
      ))}
    </>
  );
};

const open = (path: string): ReturnType<typeof testRoutes> =>
  testRoutes([{ path: "*", element: <Harness /> }], path);

const shown = (): unknown => JSON.parse(screen.getByRole("status").textContent);

const change = async (name: string): Promise<void> => {
  await userEvent.setup().click(screen.getByRole("button", { name }));
};

const DEFAULTS = { search: "", status: "active", sort: "name", direction: "asc", page: 1 };

describe("useListParams", () => {
  it("reads the state from the address", () => {
    open("/?search=abc&status=archived&sort=city&direction=desc&page=3");

    expect(shown()).toEqual({
      search: "abc",
      status: "archived",
      sort: "city",
      direction: "desc",
      page: 3,
    });
  });

  it("falls back to the defaults for invalid values", () => {
    open(`/?search=${"a".repeat(101)}&status=x&sort=email&direction=up&page=0`);

    expect(shown()).toEqual(DEFAULTS);
  });

  it("leaves defaults out and goes to page 1 when the choice changes", async () => {
    const { router } = open("/?page=3");

    await change("all");
    expect(router.state.location.search).toBe("?status=all");
    await change("second");
    await change("byCity");
    expect(router.state.location.search).toBe("?status=all&sort=city&direction=desc");
    await change("byName");
    await change("clear");
    expect(router.state.location.search).toBe("");
    expect(shown()).toEqual(DEFAULTS);
  });

  it("replaces the history entry for the search and adds one for the rest", async () => {
    const { router } = open("/?status=all");

    await change("second");
    await change("search");
    await act(() => router.navigate(-1));

    expect(shown()).toEqual({ ...DEFAULTS, status: "all" });
  });
});

const Descending = (): JSX.Element => {
  const list = useListParams({ sorts: ["date", "name"], direction: "desc" });

  return (
    <>
      <output>{list.direction}</output>
      {(["asc", "desc"] as const).map((direction) => (
        <button
          key={direction}
          type="button"
          onClick={() => {
            list.setSort({ field: "date", direction });
          }}
        >
          {direction}
        </button>
      ))}
    </>
  );
};

describe("useListParams with a descending default", () => {
  it("keeps the default direction out of the address", async () => {
    const { router } = testRoutes([{ path: "*", element: <Descending /> }], "/?direction=up");
    expect(screen.getByRole("status")).toHaveTextContent("desc");

    await change("asc");
    expect(router.state.location.search).toBe("?direction=asc");
    expect(screen.getByRole("status")).toHaveTextContent("asc");

    await change("desc");
    expect(router.state.location.search).toBe("");
    expect(screen.getByRole("status")).toHaveTextContent("desc");
  });
});

const Filtered = (): JSX.Element => {
  const list = useListParams({
    sorts: ["name"],
    filters: { below: ["false", "true"], paid: ["all", "yes", "no"] },
  });

  return (
    <>
      <output>
        {JSON.stringify({ ...list.filters, filtered: list.filtered, page: list.page })}
      </output>
      <button
        type="button"
        onClick={() => {
          list.setFilter("below", "true");
        }}
      >
        below
      </button>
      <button
        type="button"
        onClick={() => {
          list.setFilter("paid", "maybe");
        }}
      >
        invalid
      </button>
      <button type="button" onClick={list.clear}>
        clear
      </button>
    </>
  );
};

const openFiltered = (path: string): ReturnType<typeof testRoutes> =>
  testRoutes([{ path: "*", element: <Filtered /> }], path);

describe("useListParams with further filters", () => {
  it("keeps the first value of each out of the address", () => {
    openFiltered("/?below=perhaps");

    expect(shown()).toEqual({ below: "false", paid: "all", filtered: false, page: 1 });
  });

  it("sets one, goes to page 1 and clears all of them", async () => {
    const { router } = openFiltered("/?paid=no&page=3");
    expect(shown()).toEqual({ below: "false", paid: "no", filtered: true, page: 3 });

    await change("below");
    expect(router.state.location.search).toBe("?below=true&paid=no");
    expect(shown()).toEqual({ below: "true", paid: "no", filtered: true, page: 1 });
    await change("invalid");
    expect(router.state.location.search).toBe("?below=true");
    await change("clear");

    expect(router.state.location.search).toBe("");
    expect(shown()).toEqual({ below: "false", paid: "all", filtered: false, page: 1 });
  });
});
