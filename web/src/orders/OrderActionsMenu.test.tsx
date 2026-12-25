import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { NEW_ORDER } from "./order";
import type { Order, OrderSummary } from "./order";

const NOT_FOUND = 404;
const CONFLICT = 409;

const record = (change: Partial<Order> = {}): Order => ({
  ...NEW_ORDER,
  id: 4,
  number: 5,
  year: 2026,
  customer_id: 1,
  customer_name: "Alfa",
  date: "2026-03-05",
  status: "open",
  actions: ["cancel", "edit", "invoice"],
  version: 1,
  ...change,
});

const summarize = (order: Order): OrderSummary => ({
  id: order.id,
  number: order.number,
  year: order.year,
  customer_id: order.customer_id,
  customer_name: order.customer_name,
  date: order.date,
  expected_delivery_date: order.expected_delivery_date,
  status: order.status,
  gross_cents: order.totals.gross_cents,
});

const server = {
  order: record(),
  others: [] as Order[],
  shown: null as OrderSummary["status"] | null,
  gone: false,
  held: null as Promise<void> | null,
  lists: [] as string[],
  sent: [] as string[],
  write: null as (() => Response) | null,
};

const AFTER = {
  close: { status: "closed", actions: ["reopen"] },
  cancel: { status: "cancelled", actions: [] },
  reopen: { status: "open", actions: ["cancel", "edit", "invoice"] },
} satisfies Record<string, Pick<Order, "status" | "actions">>;

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  const path = url.pathname.replace("/api/v1/", "");
  if (request.method === "POST") {
    server.sent.push(path);
    await server.held;
    if (server.write !== null) {
      return server.write();
    }
    const action = path.endsWith("/close")
      ? "close"
      : path.endsWith("/cancel")
        ? "cancel"
        : "reopen";
    server.order = { ...server.order, ...AFTER[action] };
    return Response.json(server.order);
  }
  if (path === "orders") {
    server.lists.push(url.search);
    const status = url.searchParams.get("status");
    const items = [server.order, ...server.others]
      .filter((order) => status === "all" || status === order.status)
      .map((order) => ({ ...summarize(order), status: server.shown ?? order.status }));
    return Response.json({ items, total: items.length });
  }
  const id = /^orders\/(\d+)$/.exec(path)?.[1];
  if (id !== undefined) {
    return server.gone
      ? Response.json(
          { title: "x", status: NOT_FOUND, code: "not_found", errors: null },
          { status: NOT_FOUND },
        )
      : Response.json([server.order, ...server.others].find((order) => order.id === Number(id)));
  }
  if (path === "customers") {
    return Response.json({ items: [], total: 0 });
  }
  return Response.json({ version: "1.2.3" });
};

beforeEach(async () => {
  await i18n.changeLanguage("it");
  server.order = record();
  server.others = [];
  server.shown = null;
  server.gone = false;
  server.held = null;
  server.lists = [];
  server.sent = [];
  server.write = null;
  vi.mocked(fetch).mockImplementation((input) => {
    if (!(input instanceof Request)) {
      throw new TypeError("unexpected input");
    }
    return respond(input);
  });
});

afterEach(async () => {
  await act(() => i18n.changeLanguage("it"));
});

const NAME = "Azioni per l'ordine 5/2026";

const trigger = (): HTMLElement => screen.getByRole("button", { name: NAME });

const openList = async (path = "/orders"): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, path);
  await screen.findByRole("button", { name: NAME });
  return result;
};

const openMenu = async (user: UserEvent): Promise<HTMLElement> => {
  await user.click(trigger());
  const menu = await screen.findByRole("menu");
  await waitFor(() => {
    expect(
      within(menu).queryByRole("menuitem", { name: "Caricamento in corso" }),
    ).not.toBeInTheDocument();
  });
  return menu;
};

const choose = async (user: UserEvent, item: string): Promise<void> => {
  const menu = await openMenu(user);
  await user.click(within(menu).getByRole("menuitem", { name: item }));
};

describe("menu of an order", () => {
  it.each<[string, Partial<Order>, string[]]>([
    ["open without invoices", {}, ["Modifica", "Crea fattura", "Annulla ordine"]],
    ["open with a draft invoice", { actions: ["edit", "invoice"] }, ["Modifica", "Crea fattura"]],
    [
      "partly invoiced",
      { status: "partly_invoiced", actions: ["close", "edit", "invoice"] },
      ["Modifica", "Crea fattura", "Chiudi ordine"],
    ],
    ["invoiced", { status: "invoiced", actions: ["edit"] }, ["Modifica"]],
    ["closed", { status: "closed", actions: ["reopen"] }, ["Apri", "Riapri ordine"]],
    ["cancelled", { status: "cancelled", actions: [] }, ["Apri"]],
  ])("offers for an order %s what the server allows", async (_name, change, expected) => {
    const user = userEvent.setup();
    server.order = record(change);
    await openList();

    const menu = await openMenu(user);

    expect(
      within(menu)
        .getAllByRole("menuitem")
        .map((item) => item.textContent),
    ).toEqual(expected);
  });

  it("shows the items of an order changed by somebody else and reads the list again", async () => {
    const user = userEvent.setup();
    server.order = record({ status: "closed", actions: ["reopen"] });
    server.shown = "open";
    await openList();
    const reads = server.lists.length;

    const menu = await openMenu(user);

    expect(
      within(menu)
        .getAllByRole("menuitem")
        .map((item) => item.textContent),
    ).toEqual(["Apri", "Riapri ordine"]);
    expect(server.lists).toHaveLength(reads);
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(server.lists.length).toBeGreaterThan(reads);
    });
  });

  it("says that the order no longer exists and reads the list again", async () => {
    const user = userEvent.setup();
    server.gone = true;
    await openList();
    const reads = server.lists.length;

    const menu = await openMenu(user);

    expect(await within(menu).findByRole("alert")).toHaveTextContent("L'ordine non esiste più.");
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(server.lists.length).toBeGreaterThan(reads);
    });
  });

  it("shows the running action and disables the changes of the other orders", async () => {
    const user = userEvent.setup();
    let release = (): void => undefined;
    server.held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.order = record({ status: "closed", actions: ["reopen"] });
    server.others = [record({ id: 6, number: 7 })];
    await openList();

    await choose(user, "Riapri ordine");

    expect(trigger()).toHaveAttribute("aria-busy", "true");
    expect(trigger()).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "Azioni per l'ordine 7/2026" }));
    const other = await screen.findByRole("menu");
    const cancel = await within(other).findByRole("menuitem", { name: "Annulla ordine" });
    expect(cancel).toBeDisabled();
    expect(within(other).getByRole("menuitem", { name: "Modifica" })).toBeEnabled();

    release();

    await waitFor(() => {
      expect(cancel).toBeEnabled();
    });
    expect(await screen.findByText("Ordine 5/2026 riaperto.")).toBeInTheDocument();
    expect(trigger()).not.toHaveAttribute("aria-busy");
    expect(server.sent).toEqual(["orders/4/reopen"]);
  });

  it("links to the order and to its invoice", async () => {
    const user = userEvent.setup();
    await openList();

    const menu = await openMenu(user);

    expect(within(menu).getByRole("menuitem", { name: "Modifica" })).toHaveAttribute(
      "href",
      "/orders/4",
    );
    expect(within(menu).getByRole("menuitem", { name: "Crea fattura" })).toHaveAttribute(
      "href",
      "/invoices/new?order=4",
    );
  });

  it("names its button in English", async () => {
    await openList();

    await act(() => i18n.changeLanguage("en"));

    expect(screen.getByRole("button", { name: "Actions for order 5/2026" })).toBeInTheDocument();
  });

  it.each<[string, Partial<Order>, string, string, string]>([
    [
      "Chiudi ordine",
      { status: "partly_invoiced", actions: ["close"] },
      "La quantità rimanente non sarà fatturata.",
      "orders/4/close",
      "Ordine 5/2026 chiuso.",
    ],
    [
      "Annulla ordine",
      {},
      "Un ordine annullato non si può riaprire.",
      "orders/4/cancel",
      "Ordine 5/2026 annullato.",
    ],
  ])("asks before %s", async (item, change, message, path, done) => {
    const user = userEvent.setup();
    server.order = record(change);
    const { router } = await openList("/orders?search=Al");
    await choose(user, item);
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent(message);
    const reads = server.lists.length;

    await user.click(within(dialog).getByRole("button", { name: item }));

    expect(await screen.findByText(done)).toBeInTheDocument();
    expect(server.sent).toEqual([path]);
    await waitFor(() => {
      expect(server.lists.length).toBeGreaterThan(reads);
    });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(router.state.location.search).toBe("?search=Al");
    expect(trigger()).toHaveFocus();
  });

  it("reopens at once", async () => {
    const user = userEvent.setup();
    server.order = record({ status: "closed", actions: ["reopen"] });
    await openList();

    await choose(user, "Riapri ordine");

    expect(await screen.findByText("Ordine 5/2026 riaperto.")).toBeInTheDocument();
    expect(server.sent).toEqual(["orders/4/reopen"]);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    await waitFor(() => {
      expect(trigger()).toHaveFocus();
    });
  });

  it("sends nothing when the confirmation is dismissed", async () => {
    const user = userEvent.setup();
    const { router } = await openList();
    await choose(user, "Annulla ordine");

    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", { name: "Annulla" }),
    );

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(server.sent).toEqual([]);
    expect(router.state.location.pathname).toBe("/orders");
    expect(trigger()).toHaveFocus();
  });

  it.each<[string, Partial<Order>]>([
    ["Annulla ordine", {}],
    ["Riapri ordine", { status: "closed", actions: ["reopen"] }],
  ])("shows the refusal of %s and refreshes the list", async (item, change) => {
    const user = userEvent.setup();
    server.order = record(change);
    server.write = () =>
      Response.json(
        { title: "x", status: CONFLICT, code: "order_not_open", errors: null },
        { status: CONFLICT },
      );
    await openList();
    const reads = server.lists.length;
    await choose(user, item);
    if (item === "Annulla ordine") {
      await user.click(
        within(await screen.findByRole("dialog")).getByRole("button", { name: item }),
      );
    }

    const dialog = await screen.findByRole("dialog");
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      i18n.t("errors.order_not_open"),
    );
    await waitFor(() => {
      expect(server.lists.length).toBeGreaterThan(reads);
    });
    await user.click(within(dialog).getByRole("button", { name: "Annulla" }));
    expect(trigger()).toHaveFocus();
  });

  it("keeps the focus in the page when the row leaves the filtered list", async () => {
    const user = userEvent.setup();
    server.order = record({ status: "closed", actions: ["reopen"] });
    await openList("/orders?status=closed");

    await choose(user, "Riapri ordine");

    await waitFor(() => {
      expect(screen.queryByRole("button", { name: NAME })).not.toBeInTheDocument();
    });
    await waitFor(() => {
      expect(screen.getByRole("main")).toHaveFocus();
    });
  });
});
