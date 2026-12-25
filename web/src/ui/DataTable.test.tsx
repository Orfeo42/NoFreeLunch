import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { i18n } from "../i18n/i18n";
import { DataTable } from "./DataTable";
import type { Sort } from "./DataTable";
import { testRender, testRoutes } from "./testRender";

type Row = {
  id: number;
  name: string;
};

const RECORDS: Row[] = [
  { id: 1, name: "Zeta" },
  { id: 2, name: "Alfa" },
  { id: 3, name: "Mira" },
];

const COLUMNS = [{ accessor: "name", title: "Nome", sortable: true }];

const BASE = {
  columns: COLUMNS,
  records: RECORDS,
  total: 9,
  page: 1,
  pageSize: 3,
  sort: null,
  loading: false,
  emptyText: "Nessuna voce",
  onPageChange: () => undefined,
  onSortChange: () => undefined,
};

const names = (): (string | null)[] =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((row) => within(row).getAllByRole("cell")[0]?.textContent ?? null);

describe("DataTable", () => {
  it("keeps the order of the records whatever the sort", () => {
    testRender(<DataTable {...BASE} sort={{ field: "name", direction: "asc" }} />);

    expect(names()).toEqual(["Zeta", "Alfa", "Mira"]);
    expect(screen.getByRole("columnheader", { name: /Nome/ })).toHaveAttribute(
      "aria-sort",
      "ascending",
    );
    expect(screen.getByRole("img", { name: "Ordine crescente" })).toBeInTheDocument();
  });

  it.each([
    { sort: null, direction: "asc" },
    { sort: { field: "name", direction: "asc" } satisfies Sort, direction: "desc" },
  ])("asks for $direction from the keyboard", async ({ sort, direction }) => {
    const user = userEvent.setup();
    const onSortChange = vi.fn();
    testRender(<DataTable {...BASE} sort={sort} onSortChange={onSortChange} />);

    screen.getByRole("button", { name: "Nome" }).focus();
    await user.keyboard("{Enter}");

    expect(onSortChange).toHaveBeenCalledWith({ field: "name", direction });
  });

  it("has no sort controls without a sort handler", () => {
    testRender(
      <DataTable
        columns={[{ accessor: "name", title: "Nome" }]}
        records={RECORDS}
        total={9}
        page={1}
        pageSize={3}
        onPageChange={() => undefined}
        loading={false}
        emptyText="Nessuna voce"
      />,
    );

    const header = screen.getByRole("columnheader", { name: "Nome" });
    expect(header).not.toHaveAttribute("aria-sort");
    expect(within(header).queryByRole("button")).not.toBeInTheDocument();
  });

  it("asks for another page with translated controls", async () => {
    const user = userEvent.setup();
    const onPageChange = vi.fn();
    testRender(<DataTable {...BASE} onPageChange={onPageChange} />);

    await user.click(screen.getByRole("button", { name: "Pagina successiva" }));
    await user.click(screen.getByRole("button", { name: "Pagina 3" }));

    expect(onPageChange.mock.calls).toEqual([[2], [3]]);
    expect(screen.getByRole("button", { name: "Pagina precedente" })).toBeDisabled();
    expect(screen.getByText("1 - 3 di 9")).toBeInTheDocument();
    expect(names()).toEqual(["Zeta", "Alfa", "Mira"]);
  });

  it("translates its texts in English", async () => {
    await i18n.changeLanguage("en");
    testRender(<DataTable {...BASE} />);

    expect(screen.getByRole("button", { name: "Next page" })).toBeInTheDocument();
    expect(screen.getByText("1 - 3 of 9")).toBeInTheDocument();
  });

  it("shows the empty text", () => {
    testRender(<DataTable {...BASE} records={[]} total={0} />);

    expect(screen.getByText("Nessuna voce")).toBeInTheDocument();
  });

  it("activates a row by click and by keyboard", async () => {
    const user = userEvent.setup();
    const onRowClick = vi.fn();
    testRender(<DataTable {...BASE} onRowClick={onRowClick} />);

    await user.click(screen.getByRole("cell", { name: "Alfa" }));
    screen.getByRole("row", { name: "Mira" }).focus();
    await user.keyboard("{Enter}");

    expect(onRowClick.mock.calls).toEqual([[RECORDS[1]], [RECORDS[2]]]);
  });

  it.each(["link", "cell"])("opens the row address through the %s", async (target) => {
    const user = userEvent.setup();
    const { router } = testRoutes([
      { path: "/", element: <DataTable {...BASE} rowHref={(row) => `/rows/${String(row.id)}`} /> },
      { path: "/rows/:id", element: <p>Dettaglio</p> },
    ]);

    const element =
      target === "link"
        ? screen.getByRole("link", { name: "Apri la riga 2" })
        : screen.getByRole("cell", { name: "Alfa" });
    await user.click(element);

    expect(await screen.findByText("Dettaglio")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/rows/2");
  });

  it.each(["button", "cell"])("does not open the row from the actions %s", async (target) => {
    const user = userEvent.setup();
    const { router } = testRoutes([
      {
        path: "/",
        element: (
          <DataTable
            {...BASE}
            rowHref={(row) => `/rows/${String(row.id)}`}
            rowActions={(row) => <button type="button">Azioni {row.name}</button>}
          />
        ),
      },
      { path: "/rows/:id", element: <p>Dettaglio</p> },
    ]);
    const button = screen.getByRole("button", { name: "Azioni Alfa" });

    await user.click(target === "button" ? button : (button.closest("td") ?? document.body));

    expect(router.state.location.pathname).toBe("/");
    expect(screen.queryByRole("link", { name: "Apri la riga 2" })).not.toBeInTheDocument();
  });

  it("has no paging footer when the list is not paged", () => {
    testRender(
      <DataTable columns={COLUMNS} records={RECORDS} loading={false} emptyText="Nessuna voce" />,
    );

    expect(names()).toEqual(["Zeta", "Alfa", "Mira"]);
    expect(screen.queryByRole("button", { name: "Pagina successiva" })).not.toBeInTheDocument();
    expect(screen.queryByText(/ di /)).not.toBeInTheDocument();
  });
});
