import { focusManager } from "@tanstack/react-query";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import type { JSX } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import { UNAUTHORIZED } from "../api/session";
import type { components } from "../api/schema";
import type * as ProductPickerModule from "../documents/ProductPicker";
import { NEW_CUSTOMER } from "../customers/customer";
import { NEW_PRODUCT } from "../products/product";
import type { Product } from "../products/product";
import type { Customer } from "../customers/customer";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { today } from "../ui/today";
import { NEW_ORDER } from "./order";
import type { Order, OrderInput, OrderSummary } from "./order";

type Line = components["schemas"]["OrderLine"];

const renders = vi.hoisted(() => new Map<string, number>());

vi.mock("../documents/ProductPicker", async (importOriginal) => {
  const actual = await importOriginal<typeof ProductPickerModule>();
  return {
    ProductPicker: (props: Parameters<typeof actual.ProductPicker>[0]): JSX.Element => {
      const name = props["aria-label"] ?? "";
      renders.set(name, (renders.get(name) ?? 0) + 1);
      return <actual.ProductPicker {...props} />;
    },
  };
});

const CREATED = 201;
const CONFLICT = 409;
const UNPROCESSABLE = 422;
const PAUSE_MS = 50;

const RATE = {
  id: 1,
  percentage: "22",
  description: "Ordinaria",
  exemption_reason: "",
  archived: false,
  version: 1,
  default: true,
};

const line = (id: number, change: Partial<Line> = {}): Line => ({
  id,
  product_id: null,
  product_code: "",
  description: `Lavoro ${String(id)}`,
  quantity: "2",
  unit: "h",
  invoiced_quantity: "0",
  remaining_quantity: "2",
  net_unit_price: "10.00",
  vat_rate: RATE,
  net_cents: 2000,
  ...change,
});

const order = (change: Partial<Order> = {}): Order => ({
  ...NEW_ORDER,
  id: 4,
  number: 12,
  year: 2026,
  customer_id: 1,
  customer_name: "Alfa",
  date: "2026-03-05",
  lines: [line(1), line(2)],
  actions: ["cancel", "edit", "invoice"],
  totals: { net_cents: 4000, vat_cents: 880, gross_cents: 4880, vat_summary: [] },
  version: 1,
  ...change,
});

const summary = (change: Partial<OrderSummary> = {}): OrderSummary => ({
  id: 4,
  number: 12,
  year: 2026,
  customer_id: 1,
  customer_name: "Alfa",
  date: "2026-03-05",
  expected_delivery_date: null,
  status: "open",
  gross_cents: 4880,
  ...change,
});

const CUSTOMER: Customer = { ...NEW_CUSTOMER, id: 1, name: "Alfa", version: 1 };

const PRODUCT: Product = {
  ...NEW_PRODUCT,
  id: 7,
  code: "V1",
  name: "Vite",
  vat_rate: RATE,
  version: 1,
};

const server = {
  rateReads: 0,
  order: order(),
  customer: CUSTOMER,
  summaries: [] as OrderSummary[],
  queries: [] as string[],
  sent: [] as { method: string; path: string; body: OrderInput | null }[],
  write: null as (() => Promise<Response>) | null,
};

const problem = (status: number, code: string, errors: unknown = null): Response =>
  Response.json({ title: "x", status, code, errors }, { status });

const stored = (body: OrderInput): Order =>
  order({
    notes: body.notes,
    date: body.date,
    customer_id: body.customer_id,
    expected_delivery_date: body.expected_delivery_date,
    version: body.version + 1,
    lines: body.lines.map((sent, index) =>
      line(sent.id ?? index + 10, {
        description: sent.description,
        quantity: sent.quantity,
        net_unit_price: sent.net_unit_price,
      }),
    ),
  });

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  const path = url.pathname.replace("/api/v1/", "");
  if (path === "orders" && request.method === "GET") {
    server.queries.push(url.search);
    return Response.json({ items: server.summaries, total: server.summaries.length });
  }
  if (path === "invoices") {
    return Response.json({ items: [], total: 0 });
  }
  if (path.startsWith("orders")) {
    if (request.method === "GET") {
      return Response.json(server.order);
    }
    const body = path.endsWith("/cancel") ? null : ((await request.json()) as OrderInput);
    server.sent.push({ method: request.method, path, body });
    if (server.write !== null) {
      return server.write();
    }
    server.order =
      body === null
        ? { ...server.order, status: "cancelled", actions: [], version: server.order.version + 1 }
        : stored(body);
    return Response.json(server.order, { status: request.method === "POST" ? CREATED : 200 });
  }
  if (path === "document-totals") {
    return Response.json({
      line_net_cents: [],
      totals: { net_cents: 100, vat_cents: 22, gross_cents: 122, vat_summary: [] },
    });
  }
  if (path === "vat-rates") {
    server.rateReads += 1;
    return Response.json({ items: [RATE] });
  }
  if (path === "products") {
    return Response.json({ items: [PRODUCT], total: 1 });
  }
  if (path === "customers/1") {
    return Response.json(server.customer);
  }
  if (path === "customers") {
    return Response.json({ items: [server.customer], total: 1 });
  }
  if (path === "payment-terms") {
    return Response.json({ items: [] });
  }
  return Response.json({ version: "1.2.3" });
};

beforeEach(() => {
  server.order = order();
  server.customer = CUSTOMER;
  server.summaries = [summary()];
  server.rateReads = 0;
  server.queries = [];
  server.sent = [];
  server.write = null;
  vi.mocked(fetch).mockImplementation((input) => {
    if (!(input instanceof Request)) {
      throw new TypeError("unexpected input");
    }
    return respond(input);
  });
});

afterEach(() => {
  focusManager.setFocused(undefined);
});

const field = (name: string): HTMLElement => screen.getByRole("textbox", { name });
const date = (): HTMLElement => screen.getByLabelText(/^Data/);
const save = (): HTMLElement => screen.getByRole("button", { name: "Salva" });
const cancelButton = (): HTMLElement => screen.getByRole("button", { name: "Annulla ordine" });
const rows = (): HTMLElement[] => within(screen.getByRole("table")).getAllByRole("row").slice(1);
const pause = (): Promise<void> =>
  act(() => new Promise<void>((resolve) => setTimeout(resolve, PAUSE_MS)));

const refocus = async (): Promise<void> => {
  act(() => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });
  await pause();
};

const filtersButton = (name: string): HTMLElement => {
  const button = screen.getByText(name).closest("button");
  if (button === null) {
    throw new Error("no filter button");
  }
  return button;
};

const openList = async (path = "/orders"): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, path);
  await screen.findByRole("searchbox");
  await waitFor(() => {
    expect(server.queries.length).toBeGreaterThan(0);
  });
  await pause();
  return result;
};

const openOrder = async (path = "/orders/4"): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, path);
  await screen.findByRole("form", { name: "Scheda ordine" });
  await pause();
  return result;
};

const confirmCancel = async (user: UserEvent): Promise<void> => {
  await user.click(cancelButton());
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", { name: "Annulla ordine" }),
  );
};

describe("order list", () => {
  it("shows number, date, customer, status and total", async () => {
    server.summaries = [summary(), summary({ id: 5, number: 13, status: "cancelled" })];

    await openList();

    expect(document.title).toBe("Ordini · NoFreeLunch");
    const [first, second] = rows();
    expect(first).toHaveTextContent("12/2026");
    expect(first).toHaveTextContent("05/03/2026");
    expect(first).toHaveTextContent("Aperto");
    expect(first).toHaveTextContent("48,80");
    expect(second).toHaveTextContent("Annullato");
    expect(server.queries[0]).toBe("?status=all&sort=date&direction=desc&page=1&page_size=20");
  });

  it("reads every filter from the address and clears them", async () => {
    const user = userEvent.setup();
    server.summaries = [];
    const { router } = await openList(
      "/orders?search=ab&status=cancelled&customer_id=1&from=2026-01-01&to=2026-02-28",
    );

    expect(server.queries.at(-1)).toBe(
      "?search=ab&status=cancelled&customer_id=1&from=2026-01-01&to=2026-02-28&sort=date&direction=desc&page=1&page_size=20",
    );
    expect(screen.getByRole("combobox", { name: "Stato" })).toHaveValue("cancelled");
    expect(screen.getByLabelText("Dal")).toHaveValue("2026-01-01");
    await waitFor(() => {
      expect(screen.getByRole("combobox", { name: "Cliente" })).toHaveValue("Alfa");
    });
    expect(filtersButton("Filtri (4)")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Azzera ricerca e filtro" }));

    expect(router.state.location.search).toBe("");
  });

  it("ignores invalid values and writes the chosen ones to the address", async () => {
    const user = userEvent.setup();
    const { router } = await openList("/orders?status=x&customer_id=no&from=2026-02-30");
    expect(server.queries[0]).toBe("?status=all&sort=date&direction=desc&page=1&page_size=20");

    await user.click(filtersButton("Filtri"));
    expect(filtersButton("Filtri")).toHaveAttribute("aria-expanded", "true");
    await user.selectOptions(screen.getByRole("combobox", { name: "Stato" }), "Aperti");
    await user.click(screen.getByRole("combobox", { name: "Cliente" }));
    await user.click(await screen.findByRole("option", { name: "Alfa" }));
    await user.type(screen.getByLabelText("Al"), "2026-04-30");

    expect(router.state.location.search).toBe("?status=open&customer_id=1&to=2026-04-30");
  });
});

describe("new order", () => {
  it("preselects the customer, starts with one line and opens the saved order", async () => {
    const user = userEvent.setup();
    const { router } = await openOrder("/orders/new?customer=1");

    expect(screen.getByRole("heading", { level: 2, name: "Nuovo ordine" })).toBeInTheDocument();
    expect(screen.getByText("Il numero viene assegnato al salvataggio.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Annulla ordine" })).not.toBeInTheDocument();
    expect(date()).toHaveValue(today());
    await waitFor(() => {
      expect(screen.getByRole("combobox", { name: "Cliente" })).toHaveValue("Alfa");
    });

    await user.type(field("Descrizione, riga 1"), "Posa");
    await user.type(field("Prezzo netto, riga 1"), "7,5");
    await user.click(save());

    await screen.findByRole("heading", { level: 2, name: "Ordine 12/2026" });
    expect(router.state.location.pathname).toBe("/orders/4");
    expect(server.sent[0]?.body).toEqual({
      customer_id: 1,
      date: today(),
      expected_delivery_date: null,
      notes: "",
      version: 0,
      lines: [
        {
          id: null,
          product_id: null,
          description: "Posa",
          quantity: "1",
          unit: "",
          net_unit_price: "7.5",
          vat_rate_id: 1,
        },
      ],
    });
  });

  it("asks for a customer and at least one line", async () => {
    const user = userEvent.setup();
    await openOrder("/orders/new");

    await user.click(screen.getByRole("button", { name: "Rimuovi riga 1" }));
    await user.click(save());

    expect(screen.getByRole("combobox", { name: "Cliente" })).toBeInvalid();
    expect(screen.getByRole("combobox", { name: "Cliente" })).toHaveFocus();
    expect(screen.getByRole("alert")).toHaveTextContent("Aggiungi almeno una riga.");
    expect(server.sent).toEqual([]);
  });
});

describe("saved order", () => {
  it("does not render a line when another field changes", async () => {
    const user = userEvent.setup();
    await openOrder();
    const before = renders.get("Prodotto, riga 2");

    await user.type(field("Descrizione, riga 1"), "abc");
    await user.type(field("Note"), "abc");
    await pause();

    expect(renders.get("Prodotto, riga 2")).toBe(before);
  });

  it("saves the changes, keeping the line ids", async () => {
    const user = userEvent.setup();
    await openOrder();
    const description = field("Descrizione, riga 2");

    await user.type(description, " bis");
    await user.click(screen.getByRole("button", { name: "Aggiungi riga" }));
    await user.type(field("Descrizione, riga 3"), "Nuova");
    await user.type(field("Prezzo netto, riga 3"), "1");
    const added = field("Descrizione, riga 3");
    await user.click(save());

    await screen.findByText("Salvato");
    expect(server.sent[0]?.body?.lines.map((item) => item.id)).toEqual([1, 2, null]);
    expect(field("Descrizione, riga 2")).toBe(description);
    expect(field("Descrizione, riga 3")).toBe(added);

    await user.type(added, "!");
    await user.click(save());

    await waitFor(() => {
      expect(server.sent).toHaveLength(2);
    });
    expect(server.sent[1]?.body?.lines.map((item) => item.id)).toEqual([1, 2, 12]);
  });

  it("shows field errors at their line and focuses the first", async () => {
    const user = userEvent.setup();
    server.write = () =>
      Promise.resolve(
        problem(UNPROCESSABLE, "validation_failed", [
          { location: "body.lines[1].quantity", code: "out_of_range" },
          { location: "body.lines", code: "invalid" },
        ]),
      );
    await openOrder();

    await user.type(field("Descrizione, riga 1"), "x");
    await user.click(save());

    await waitFor(() => {
      expect(field("Quantità, riga 2")).toHaveFocus();
    });
    expect(field("Quantità, riga 2")).toBeInvalid();
    expect(screen.getByRole("alert")).toHaveTextContent("Valore non valido.");
  });

  it("explains that the year cannot change", async () => {
    const user = userEvent.setup();
    server.write = () =>
      Promise.resolve(
        problem(UNPROCESSABLE, "validation_failed", [
          { location: "body.date", code: "other_year" },
        ]),
      );
    await openOrder();

    await user.clear(date());
    await user.type(date(), "2025-03-05");
    await user.click(save());

    await waitFor(() => {
      expect(date()).toHaveAccessibleDescription(
        "L'anno non può cambiare: il numero appartiene a quell'anno.",
      );
    });
  });

  it("keeps the lines being edited when the order is loaded again", async () => {
    const user = userEvent.setup();
    await openOrder();
    const description = field("Descrizione, riga 1");

    await refocus();
    expect(field("Descrizione, riga 1")).toBe(description);
    await user.type(description, " mio");
    server.order = order({ lines: [line(1, { description: "Altrui" })], notes: "n", version: 2 });
    await refocus();

    await waitFor(() => {
      expect(field("Note")).toHaveValue("n");
    });
    expect(field("Descrizione, riga 1")).toHaveValue("Lavoro 1 mio");
    expect(field("Descrizione, riga 1")).toBe(description);
    expect(field("Descrizione, riga 2")).toHaveValue("Lavoro 2");
  });

  it("offers a reload when the order was cancelled elsewhere", async () => {
    const user = userEvent.setup();
    server.write = () => Promise.resolve(problem(CONFLICT, "order_not_open"));
    await openOrder();
    await user.type(field("Descrizione, riga 1"), "x");
    await user.click(save());

    expect(await screen.findByRole("alert")).toHaveTextContent("L'ordine non è più aperto");
    server.order = order({ status: "cancelled", actions: [], version: 2 });
    await user.click(screen.getByRole("button", { name: "Ricarica" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Ricarica" }));

    await screen.findByRole("table", { name: "Righe" });
    expect(screen.queryByRole("form", { name: "Scheda ordine" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Salva" })).not.toBeInTheDocument();
  });
});

const combobox = (name: string): HTMLElement => screen.getByRole("combobox", { name });

describe.each([
  ["Cliente", "Alfa"],
  ["Prodotto, riga 1", ""],
])("typed text in %s that is not a choice", (name, label) => {
  describe.each([
    ["new", "/orders/new?customer=1"],
    ["saved", "/orders/4"],
  ])("on a %s order", (_kind, path) => {
    const fill = async (user: UserEvent): Promise<HTMLElement> => {
      await openOrder(path);
      await waitFor(() => {
        expect(combobox("Cliente")).toHaveValue("Alfa");
      });
      await user.clear(field("Descrizione, riga 1"));
      await user.type(field("Descrizione, riga 1"), "Posa");
      await user.clear(field("Prezzo netto, riga 1"));
      await user.type(field("Prezzo netto, riga 1"), "3");
      await user.click(combobox(name));
      await user.keyboard("{Control>}a{/Control}zz");
      return combobox(name);
    };

    it("does not send the form on Enter, with the list open or closed", async () => {
      const user = userEvent.setup();
      const picker = await fill(user);

      await user.keyboard("{Enter}");
      await user.keyboard("{Escape}{Enter}");
      await pause();

      expect(server.sent).toEqual([]);
      expect(picker).toHaveValue("zz");
    });

    it.each(["mouse", "keyboard"])("is gone before a save by %s", async (way) => {
      const user = userEvent.setup();
      const picker = await fill(user);

      if (way === "mouse") {
        await user.click(save());
      } else {
        act(() => {
          save().focus();
        });
        await user.keyboard("{Enter}");
      }

      await waitFor(() => {
        expect(server.sent).toHaveLength(1);
      });
      expect(picker.getAttribute("value") ?? "").not.toBe("zz");
      if (server.sent[0]?.path === "orders") {
        expect(server.sent[0].body?.customer_id).toBe(1);
      }
      expect(label === "" || server.sent[0]?.body?.customer_id === 1).toBe(true);
    });
  });
});

describe("lines of an order", () => {
  it("leaves no general alert when the refused line is removed", async () => {
    const user = userEvent.setup();
    server.write = () =>
      Promise.resolve(
        problem(UNPROCESSABLE, "validation_failed", [
          { location: "body.lines[1].quantity", code: "out_of_range" },
        ]),
      );
    await openOrder();
    await user.type(field("Descrizione, riga 1"), "x");
    await user.click(save());
    await waitFor(() => {
      expect(field("Quantità, riga 2")).toBeInvalid();
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Rimuovi riga 2" }));

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("gives the stored ids to lines edited while the save runs", async () => {
    const user = userEvent.setup();
    let release = (): void => undefined;
    server.write = () =>
      new Promise<Response>((resolve) => {
        release = () => {
          const body = server.sent.at(-1)?.body;
          if (body) {
            server.order = stored(body);
          }
          resolve(Response.json(server.order));
        };
      });
    await openOrder();
    await user.click(screen.getByRole("button", { name: "Aggiungi riga" }));
    await user.type(field("Descrizione, riga 3"), "Nuova");
    await user.type(field("Prezzo netto, riga 3"), "1");
    await user.click(save());
    await waitFor(() => {
      expect(server.sent).toHaveLength(1);
    });
    await user.type(field("Descrizione, riga 3"), "!");
    act(() => {
      release();
    });
    await waitFor(() => {
      expect(save()).toHaveAttribute("aria-disabled", "false");
    });
    server.write = null;

    await user.click(save());

    await waitFor(() => {
      expect(server.sent).toHaveLength(2);
    });
    expect(server.sent[1]?.body?.lines.map((item) => item.id)).toEqual([1, 2, 12]);
    expect(server.sent[1]?.body?.lines[2]?.description).toBe("Nuova!");
  });

  it("reads the rates again when a line has one that is not listed", async () => {
    server.order = order({ lines: [line(1, { vat_rate: { ...RATE, id: 9, percentage: "5" } })] });
    await openOrder();

    expect(screen.getByRole("combobox", { name: "IVA, riga 1" })).toHaveDisplayValue("5%");
    await waitFor(() => {
      expect(server.rateReads).toBeGreaterThan(1);
    });
  });
});

describe("cancelling", () => {
  it("is not offered with unsaved changes", async () => {
    const user = userEvent.setup();
    await openOrder();

    await user.type(field("Note"), "x");

    expect(cancelButton()).toBeDisabled();
  });

  it("confirms, then shows the order read only with the focus kept", async () => {
    const user = userEvent.setup();
    await openOrder();

    await confirmCancel(user);

    await screen.findByRole("table", { name: "Righe" });
    expect(server.sent).toEqual([{ method: "POST", path: "orders/4/cancel", body: null }]);
    expect(screen.queryByRole("button", { name: "Annulla ordine" })).not.toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.getByText("Annullato")).toBeInTheDocument();
    expect(screen.getByText("Ordine annullato: non si può più modificare.")).toBeInTheDocument();
    expect(document.activeElement).toContainElement(screen.getByText("Annullato"));
  });

  it("shows why it was refused", async () => {
    const user = userEvent.setup();
    server.write = () => Promise.resolve(problem(CONFLICT, "conflict"));
    await openOrder();

    await confirmCancel(user);

    expect(await screen.findByRole("alert")).toHaveTextContent("conflitto");
    expect(screen.getByRole("form", { name: "Scheda ordine" })).toBeInTheDocument();
  });

  it("shows a cancelled order as text", async () => {
    server.order = order({ status: "cancelled", actions: [], notes: "Consegnare al piano" });
    testRoutes(routes, "/orders/4");

    const table = await screen.findByRole("table", { name: "Righe" });

    expect(table).toHaveTextContent("Lavoro 1");
    expect(table).toHaveTextContent("2 h");
    expect(screen.getByText("Consegnare al piano")).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Totali" })).toHaveTextContent("48,80");
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });
});

describe("customer page", () => {
  const card = (): HTMLElement => screen.getByRole("region", { name: "Ordini" });

  it("lists the newest orders with links to all and to a new one", async () => {
    testRoutes(routes, "/customers/1");
    await screen.findByRole("link", { name: "Ordine 12/2026" });

    expect(server.queries).toContain("?customer_id=1&sort=date&direction=desc&page_size=5");
    expect(card()).toHaveTextContent("05/03/2026");
    expect(card()).toHaveTextContent("Aperto");
    expect(card()).toHaveTextContent("48,80");
    expect(within(card()).getByRole("link", { name: "Vedi tutti gli ordini (1)" })).toHaveAttribute(
      "href",
      "/orders?customer_id=1",
    );
    expect(within(card()).getByRole("link", { name: "Nuovo ordine" })).toHaveAttribute(
      "href",
      "/orders/new?customer=1",
    );
  });

  it("offers no new order for an archived customer", async () => {
    server.customer = { ...CUSTOMER, archived: true };
    server.summaries = [];
    testRoutes(routes, "/customers/1");

    await screen.findByText("Nessun ordine per questo cliente.");

    expect(within(card()).queryByRole("link", { name: "Nuovo ordine" })).not.toBeInTheDocument();
  });
});

describe("order draft across a session end", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    window.sessionStorage.clear();
  });

  it("brings back the header and the lines of an edited order", async () => {
    const user = userEvent.setup();
    const reload = vi.fn<() => void>();
    const first = await openOrder();
    await user.type(field("Descrizione, riga 1"), " extra");
    await user.click(screen.getByRole("button", { name: "Aggiungi riga" }));
    await user.type(field("Descrizione, riga 3"), "Posa");
    vi.stubGlobal("location", {
      origin: window.location.origin,
      pathname: "/",
      search: "",
      reload,
    });
    vi.mocked(fetch).mockImplementation(() =>
      Promise.resolve(new Response(null, { status: UNAUTHORIZED })),
    );
    void api.GET("/api/v1/version");
    await waitFor(() => {
      expect(reload).toHaveBeenCalledTimes(1);
    });
    first.unmount();
    vi.unstubAllGlobals();
    vi.mocked(fetch).mockImplementation((input) => respond(input as Request));

    await openOrder();

    expect(field("Descrizione, riga 1")).toHaveValue("Lavoro 1 extra");
    expect(field("Descrizione, riga 3")).toHaveValue("Posa");
    expect(save()).toBeEnabled();
    expect(server.sent).toEqual([]);
  });
});
