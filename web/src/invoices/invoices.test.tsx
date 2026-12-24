import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { NEW_CUSTOMER } from "../customers/customer";
import type { Customer } from "../customers/customer";
import { NEW_ORDER } from "../orders/order";
import type { Order, OrderSummary } from "../orders/order";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { today } from "../ui/today";
import { NEW_INVOICE } from "./invoice";
import type { Invoice, InvoiceInput, InvoiceSummary } from "./invoice";

type OrderLine = components["schemas"]["OrderLine"];
type InvoiceLine = components["schemas"]["InvoiceLine"];

const CREATED = 201;
const NO_CONTENT = 204;
const CONFLICT = 409;
const UNPROCESSABLE = 422;
const FAILED = 500;
const PAUSE_MS = 50;
const CUSTOMER_TERMS = 60;

const later = (date: string, days: number): string => {
  const moved = new Date(`${date}T00:00:00Z`);
  moved.setUTCDate(moved.getUTCDate() + days);
  return moved.toISOString().slice(0, 10);
};

const RATE = {
  id: 1,
  percentage: "22",
  description: "Ordinaria",
  exemption_reason: "",
  archived: false,
  version: 1,
};

const orderLine = (id: number, change: Partial<OrderLine> = {}): OrderLine => ({
  id,
  product_id: null,
  product_code: "",
  description: `Lavoro ${String(id)}`,
  quantity: "10",
  unit: "pz",
  net_unit_price: "2.00",
  vat_rate: RATE,
  net_cents: 2000,
  invoiced_quantity: "0",
  remaining_quantity: "10",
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
  lines: [orderLine(1), orderLine(2)],
  actions: ["cancel", "edit", "invoice"],
  version: 1,
  ...change,
});

const invoiceLine = (id: number, change: Partial<InvoiceLine> = {}): InvoiceLine => ({
  id,
  order_line_id: null,
  product_id: null,
  product_code: "",
  description: `Voce ${String(id)}`,
  quantity: "4",
  unit: "pz",
  net_unit_price: "2.00",
  vat_rate: RATE,
  net_cents: 800,
  ...change,
});

const invoice = (change: Partial<Invoice> = {}): Invoice => ({
  ...NEW_INVOICE,
  id: 7,
  customer_id: 1,
  customer_name: "Alfa",
  date: "2026-03-10",
  due_date: "2026-04-09",
  lines: [invoiceLine(1)],
  version: 1,
  ...change,
});

const summary = (change: Partial<InvoiceSummary> = {}): InvoiceSummary => ({
  id: 7,
  order_id: 4,
  order_number: 12,
  order_year: 2026,
  customer_id: 1,
  customer_name: "Alfa",
  date: "2026-03-10",
  due_date: "2026-04-09",
  status: "draft",
  gross_cents: 976,
  ...change,
});

const CUSTOMER: Customer = {
  ...NEW_CUSTOMER,
  id: 1,
  name: "Alfa",
  payment_terms_days: 60,
  version: 1,
};

const server = {
  order: order(),
  orders: [] as OrderSummary[],
  invoice: invoice(),
  summaries: [] as InvoiceSummary[],
  customer: CUSTOMER,
  terms: 30,
  proposalFails: false,
  proposalHeld: false,
  available: {} as Record<number, string>,
  queries: [] as string[],
  sent: [] as { method: string; path: string; body: InvoiceInput | null }[],
  write: null as (() => Response) | null,
  saving: null as Promise<void> | null,
  invoiceableFails: false,
};

const problem = (status: number, code: string, errors: unknown = null): Response =>
  Response.json({ title: "x", status, code, errors }, { status });

const stored = (body: InvoiceInput): Invoice =>
  invoice({
    order_id: body.order_id,
    customer_id: body.customer_id,
    date: body.date,
    due_date: body.due_date ?? later(body.date, CUSTOMER_TERMS),
    notes: body.notes,
    version: body.version + 1,
    lines: body.lines.map((sent, index) =>
      invoiceLine(sent.id ?? index + 20, {
        order_line_id: sent.order_line_id,
        description: sent.description,
        quantity: sent.quantity,
      }),
    ),
  });

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  const path = url.pathname.replace("/api/v1/", "");
  if (path === "invoices" && request.method === "GET") {
    server.queries.push(url.search);
    return Response.json({ items: server.summaries, total: server.summaries.length });
  }
  if (path.startsWith("invoices")) {
    if (request.method === "GET") {
      return Response.json(server.invoice);
    }
    const body = request.method === "DELETE" ? null : ((await request.json()) as InvoiceInput);
    server.sent.push({ method: request.method, path, body });
    await server.saving;
    if (server.write !== null) {
      return server.write();
    }
    if (body === null) {
      return new Response(null, { status: NO_CONTENT });
    }
    server.invoice = stored(body);
    return Response.json(server.invoice, { status: request.method === "POST" ? CREATED : 200 });
  }
  if (path === "orders") {
    server.queries.push(`orders${url.search}`);
    return Response.json({ items: server.orders, total: server.orders.length });
  }
  if (path.endsWith("/invoiceable-lines")) {
    server.queries.push(`invoiceable${url.search}`);
    if (server.invoiceableFails) {
      return problem(FAILED, "internal_error");
    }
    return Response.json({
      items: server.order.lines.map((line) => ({
        order_line_id: line.id,
        available_quantity: server.available[line.id] ?? line.remaining_quantity,
      })),
    });
  }
  if (path.startsWith("orders/")) {
    if (request.method === "GET") {
      return Response.json(server.order);
    }
    server.sent.push({ method: request.method, path, body: null });
    if (server.write !== null) {
      return server.write();
    }
    server.order = {
      ...server.order,
      status: path.endsWith("/close") ? "closed" : "partly_invoiced",
      actions: path.endsWith("/close") ? ["reopen"] : ["close", "edit", "invoice"],
      version: server.order.version + 1,
    };
    return Response.json(server.order);
  }
  if (path === "document-totals") {
    return Response.json({
      line_net_cents: [],
      totals: { net_cents: 100, vat_cents: 22, gross_cents: 122, vat_summary: [] },
    });
  }
  if (path === "vat-rates") {
    return Response.json({ items: [RATE] });
  }
  if (path === "customers/1") {
    return Response.json(server.customer);
  }
  if (path === "customers") {
    return Response.json({ items: [server.customer], total: 1 });
  }
  if (path === "settings") {
    return Response.json({ items: [] });
  }
  if (path === "proposed-due-date") {
    server.queries.push(`proposed${url.search}`);
    if (server.proposalHeld) {
      return new Promise<Response>(() => undefined);
    }
    if (server.proposalFails) {
      return problem(FAILED, "internal_error");
    }
    const own = server.customer.payment_terms_days;
    const days = own ?? server.terms;
    return Response.json({
      due_date: later(url.searchParams.get("date") ?? "", days),
      days,
      source: own === null ? "default" : "customer",
    });
  }
  return Response.json({ version: "1.2.3" });
};

beforeEach(() => {
  server.order = order();
  server.orders = [];
  server.invoice = invoice();
  server.summaries = [summary()];
  server.customer = CUSTOMER;
  server.terms = 30;
  server.proposalFails = false;
  server.proposalHeld = false;
  server.available = {};
  server.queries = [];
  server.sent = [];
  server.write = null;
  server.saving = null;
  server.invoiceableFails = false;
  vi.mocked(fetch).mockImplementation((input) => {
    if (!(input instanceof Request)) {
      throw new TypeError("unexpected input");
    }
    return respond(input);
  });
});

const field = (name: string): HTMLElement => screen.getByRole("textbox", { name });
const date = (): HTMLElement => screen.getByLabelText(/^Data/);
const due = (): HTMLElement => screen.getByLabelText(/^Scadenza/);
const save = (): HTMLElement => screen.getByRole("button", { name: "Salva" });
const button = (name: string): HTMLElement => screen.getByRole("button", { name });
const pause = (): Promise<void> =>
  act(() => new Promise<void>((resolve) => setTimeout(resolve, PAUSE_MS)));

const retype = async (user: UserEvent, element: HTMLElement, text: string): Promise<void> => {
  await user.clear(element);
  await user.type(element, text);
};

const openForm = async (path: string): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, path);
  await screen.findByRole("form", { name: "Scheda fattura" });
  await pause();
  return result;
};

const confirm = async (user: UserEvent, name: string): Promise<void> => {
  await user.click(button(name));
  await user.click(within(screen.getByRole("dialog")).getByRole("button", { name }));
};

describe("invoice list", () => {
  it("shows customer, order, dates, draft and total, newest first", async () => {
    server.summaries = [
      summary(),
      summary({ id: 8, order_id: null, order_number: null, order_year: null }),
    ];

    testRoutes(routes, "/invoices");

    const table = await screen.findByRole("table");
    await within(table).findAllByText("Alfa");
    const [, first, second] = within(table).getAllByRole("row");
    expect(first).toHaveTextContent("10/03/2026");
    expect(first).toHaveTextContent("09/04/2026");
    expect(first).toHaveTextContent("Bozza");
    expect(first).toHaveTextContent("9,76");
    expect(second).not.toHaveTextContent("12/2026");
    expect(within(table).getByText("Ordine 12/2026").closest("a")).toHaveAttribute(
      "href",
      "/orders/4",
    );
    expect(server.queries[0]).toBe("?sort=date&direction=desc&page=1&page_size=20");
    expect(screen.queryByRole("combobox", { name: "Stato" })).not.toBeInTheDocument();
  });

  it("reads the filters and the due date order from the address", async () => {
    testRoutes(
      routes,
      "/invoices?search=ab&customer_id=1&from=2026-01-01&to=2026-02-28&sort=due_date&direction=asc",
    );
    await screen.findByRole("table");

    expect(server.queries[0]).toBe(
      "?search=ab&customer_id=1&from=2026-01-01&to=2026-02-28&sort=due_date&direction=asc&page=1&page_size=20",
    );
  });
});

describe("due date", () => {
  it("follows the customer terms and the date until changed by hand", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/new?customer=1");

    expect(due()).toHaveValue(later(today(), 60));
    expect(due()).toHaveAccessibleDescription("60 giorni, dal cliente");

    await retype(user, date(), "2026-01-31");
    expect(due()).toHaveValue("2026-04-01");

    await retype(user, due(), "2026-05-05");
    await retype(user, date(), "2026-02-01");

    expect(due()).toHaveValue("2026-05-05");
    expect(due()).not.toHaveAccessibleDescription();
  });

  it.each([
    [30, "2026-03-02", "30 giorni, predefinito"],
    [0, "2026-01-31", "0 giorni, predefinito"],
  ])("takes the default of %i days", async (terms, expected, hint) => {
    const user = userEvent.setup();
    server.customer = { ...CUSTOMER, payment_terms_days: null };
    server.terms = terms;
    await openForm("/invoices/new?customer=1");

    await retype(user, date(), "2026-01-31");

    expect(due()).toHaveValue(expected);
    expect(due()).toHaveAccessibleDescription(hint);
  });

  it.each([
    ["is loading", { proposalHeld: true, proposalFails: false }],
    ["has failed", { proposalHeld: false, proposalFails: true }],
  ])("saves when the proposal %s, then shows the stored date", async (_name, proposal) => {
    const user = userEvent.setup();
    Object.assign(server, proposal);
    await openForm("/invoices/new?customer=1");

    expect(due()).toHaveValue("");
    expect(due()).toHaveAccessibleDescription("Sarà compilata al salvataggio.");

    await user.type(field("Descrizione, riga 1"), "Posa");
    await user.type(field("Prezzo netto, riga 1"), "1");
    await user.click(save());

    await screen.findByRole("heading", { level: 2, name: "Bozza fattura" });
    expect(server.sent[0]?.body?.due_date).toBeNull();
    await waitFor(() => {
      expect(due()).toHaveValue(later(today(), CUSTOMER_TERMS));
    });
    expect(due()).not.toHaveAccessibleDescription();
  });

  it("cannot be before the date", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");

    await retype(user, due(), "2026-03-01");
    await user.click(save());

    expect(due()).toHaveAccessibleDescription("La scadenza non può precedere la data.");
    expect(server.sent).toEqual([]);
  });

  it("keeps the stored date of a saved draft", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");

    await retype(user, date(), "2026-03-11");

    expect(due()).toHaveValue("2026-04-09");
  });
});

describe("draft without an order", () => {
  it("saves and opens the new draft with the proposed due date", async () => {
    const user = userEvent.setup();
    const { router } = await openForm("/invoices/new?customer=1");

    await user.type(field("Descrizione, riga 1"), "Posa");
    await user.type(field("Prezzo netto, riga 1"), "7,5");
    await user.click(save());

    await screen.findByRole("heading", { level: 2, name: "Bozza fattura" });
    expect(router.state.location.pathname).toBe("/invoices/7");
    expect(server.sent[0]?.body).toEqual({
      order_id: null,
      customer_id: 1,
      date: today(),
      due_date: null,
      notes: "",
      version: 0,
      lines: [
        {
          id: null,
          order_line_id: null,
          product_id: null,
          description: "Posa",
          quantity: "1",
          unit: "",
          net_unit_price: "7.5",
          vat_rate_id: 1,
        },
      ],
    });
    expect(due()).toHaveValue(later(today(), 60));
  });
});

describe("draft from an order", () => {
  const sentLines = (): [number | null, string][] =>
    (server.sent[0]?.body?.lines ?? []).map((line) => [line.order_line_id, line.quantity]);

  it("proposes what is left, with the customer and product fixed", async () => {
    const user = userEvent.setup();
    server.order = order({
      status: "partly_invoiced",
      lines: [
        orderLine(1, { invoiced_quantity: "4", remaining_quantity: "6" }),
        orderLine(2, { invoiced_quantity: "10", remaining_quantity: "0" }),
        orderLine(3, { product_id: 5, product_code: "V-001" }),
      ],
    });
    await openForm("/invoices/new?order=4");

    expect(screen.queryByRole("combobox", { name: "Cliente" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Ordine 12/2026" })).toHaveAttribute(
      "href",
      "/orders/4",
    );
    expect(field("Quantità, riga 1")).toHaveValue("6");
    expect(screen.getByText("Ordinato 10 pz, da fatturare 6 pz")).toBeInTheDocument();
    expect(field("Prodotto, riga 2")).toHaveValue("V-001");
    expect(field("Prodotto, riga 2")).toHaveAttribute("readonly");

    await user.click(save());

    await screen.findByRole("heading", { level: 2, name: "Bozza fattura" });
    expect(server.sent[0]?.body?.order_id).toBe(4);
    expect(sentLines()).toEqual([
      [1, "6"],
      [3, "10"],
    ]);
  });

  it("keeps what is typed while the first save runs, and says that it was saved", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/new?order=4");
    const answers: (() => void)[] = [];
    server.saving = new Promise<void>((resolve) => {
      answers.push(resolve);
    });

    await user.click(save());
    await waitFor(() => {
      expect(server.sent).toHaveLength(1);
    });
    await user.type(field("Note"), "urgente");
    answers.forEach((answer) => {
      answer();
    });

    await screen.findByRole("heading", { level: 2, name: "Bozza fattura" });
    await waitFor(() => {
      expect(server.queries).toContain("invoiceable?invoice_id=7");
    });
    await pause();
    expect(field("Note")).toHaveValue("urgente");
  });

  it("stays usable when what is left cannot be read after the first save", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/new?order=4");
    server.invoiceableFails = true;

    await user.click(save());

    await screen.findByRole("heading", { level: 2, name: "Bozza fattura" });
    await screen.findByText("Dati non aggiornati");
    expect(field("Quantità, riga 1")).toBeInTheDocument();
    expect(screen.getByText("Salvato")).toBeInTheDocument();
  });

  it("leaves a draft created in a new tab when it is deleted", async () => {
    const user = userEvent.setup();
    const { router } = await openForm("/invoices/new?order=4");
    await user.click(save());
    await screen.findByRole("heading", { level: 2, name: "Bozza fattura" });
    await waitFor(() => {
      expect(server.queries).toContain("invoiceable?invoice_id=7");
    });
    await pause();

    await confirm(user, "Elimina bozza");

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/orders/4");
    });
  });

  it("invoices a part, leaving out a line and putting it back", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/new?order=4");

    await user.click(button("Rimuovi riga 2"));
    expect(screen.getByRole("region", { name: "Righe dell'ordine non incluse" })).toHaveTextContent(
      "Lavoro 2 (10 pz)",
    );
    await user.click(button("Aggiungi: Lavoro 2"));

    expect(field("Quantità, riga 2")).toHaveFocus();
    expect(
      screen.queryByRole("region", { name: "Righe dell'ordine non incluse" }),
    ).not.toBeInTheDocument();

    await retype(user, field("Quantità, riga 1"), "4");
    await user.click(button("Rimuovi riga 2"));
    await user.click(button("Aggiungi riga"));
    await user.type(field("Descrizione, riga 2"), "Trasporto");
    await user.type(field("Prezzo netto, riga 2"), "5");
    await user.click(save());

    await screen.findByRole("heading", { level: 2, name: "Bozza fattura" });
    expect(sentLines()).toEqual([
      [1, "4"],
      [null, "1"],
    ]);
  });

  it("refuses more than is left, before and after sending", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/new?order=4");

    await retype(user, field("Quantità, riga 1"), "10,001");
    await user.click(save());

    expect(field("Quantità, riga 1")).toHaveAccessibleDescription(
      "Più di quanto resta da fatturare.",
    );
    expect(server.sent).toEqual([]);

    server.write = () =>
      problem(UNPROCESSABLE, "validation_failed", [
        { location: "body.lines[1].quantity", code: "more_than_remaining" },
      ]);
    await retype(user, field("Quantità, riga 1"), "1");
    await user.click(save());

    await waitFor(() => {
      expect(field("Quantità, riga 2")).toHaveFocus();
    });
    expect(field("Quantità, riga 2")).toHaveAccessibleDescription(
      "Più di quanto resta da fatturare.",
    );
  });

  it("counts what a saved draft holds as still available to it", async () => {
    const user = userEvent.setup();
    server.order = order({
      status: "partly_invoiced",
      lines: [orderLine(1, { invoiced_quantity: "4.5", remaining_quantity: "5.5" })],
    });
    server.invoice = invoice({
      order_id: 4,
      lines: [invoiceLine(1, { order_line_id: 1, quantity: "4.5" })],
    });
    server.available = { 1: "10" };
    await openForm("/invoices/7");

    expect(screen.getByText("Ordinato 10 pz, da fatturare 10 pz")).toBeInTheDocument();
    await retype(user, field("Quantità, riga 1"), "10");
    await user.click(save());

    await screen.findByText("Salvato");
    expect(server.sent[0]?.method).toBe("PUT");
    expect(sentLines()).toEqual([[1, "10"]]);
    expect(server.queries).toContain("invoiceable?invoice_id=7");
  });

  it("limits a draft of a closed order to what it holds", async () => {
    const user = userEvent.setup();
    server.order = order({ status: "closed", actions: ["reopen"] });
    server.invoice = invoice({
      order_id: 4,
      lines: [invoiceLine(1, { order_line_id: 1, quantity: "4" })],
    });
    server.available = { 1: "4", 2: "0" };
    await openForm("/invoices/7");

    expect(screen.getByText("Ordinato 10 pz, da fatturare 4 pz")).toBeInTheDocument();
    expect(
      screen.queryByRole("region", { name: "Righe dell'ordine non incluse" }),
    ).not.toBeInTheDocument();
    await retype(user, field("Quantità, riga 1"), "5");
    await user.click(save());

    expect(field("Quantità, riga 1")).toHaveAccessibleDescription(
      "Più di quanto resta da fatturare.",
    );
    expect(server.sent).toEqual([]);
  });

  it.each([
    [
      "nothing is left",
      order({
        status: "invoiced",
        actions: ["edit"],
        lines: [orderLine(1, { remaining_quantity: "0" })],
      }),
      "Sull'ordine non resta nulla da fatturare.",
    ],
    [
      "the order is closed",
      order({ status: "closed", actions: ["reopen"] }),
      "L'ordine non è aperto",
    ],
  ])("says so when %s", async (_name, loaded, text) => {
    server.order = loaded;

    testRoutes(routes, "/invoices/new?order=4");

    expect(await screen.findByText(text, { exact: false })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Ordine 12/2026" })).toBeInTheDocument();
    expect(screen.queryByRole("form")).not.toBeInTheDocument();
  });

  it("links to the order when it was closed meanwhile", async () => {
    const user = userEvent.setup();
    server.write = () => problem(CONFLICT, "order_not_open");
    await openForm("/invoices/new?order=4");

    await user.click(save());

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("L'ordine non è più aperto");
    expect(within(alert).getByRole("link", { name: "Ordine 12/2026" })).toHaveAttribute(
      "href",
      "/orders/4",
    );
    expect(screen.queryByRole("button", { name: "Ricarica" })).not.toBeInTheDocument();
  });
});

describe("deleting a draft", () => {
  it("confirms, goes back where it came from and announces it", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes, "/invoices");
    await screen.findByRole("table");
    await act(async () => {
      await router.navigate("/invoices/7");
    });
    await screen.findByRole("form", { name: "Scheda fattura" });
    const listed = server.queries.length;

    await confirm(user, "Elimina bozza");

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/invoices");
    });
    expect(server.sent).toEqual([{ method: "DELETE", path: "invoices/7", body: null }]);
    expect(screen.getByText("Bozza eliminata.")).toBeInTheDocument();
    await waitFor(() => {
      expect(server.queries.length).toBeGreaterThan(listed);
    });
  });

  it("opens the order when the draft was opened directly", async () => {
    const user = userEvent.setup();
    server.invoice = invoice({ order_id: 4 });
    const { router } = await openForm("/invoices/7");

    await confirm(user, "Elimina bozza");

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/orders/4");
    });
  });

  it("leaves the page also after a jump within it", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes, "/invoices");
    await screen.findByRole("table");
    await act(async () => {
      await router.navigate("/invoices/7");
      await router.navigate("/invoices/7#main-content");
    });
    await screen.findByRole("form", { name: "Scheda fattura" });
    await user.click(button("Elimina bozza"));
    expect(screen.getByRole("dialog")).toHaveTextContent("La bozza non si può recuperare.");
    expect(screen.getByRole("dialog")).not.toHaveTextContent("ordine");
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Elimina bozza" }),
    );

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/invoices");
    });
  });

  it("is not offered with unsaved changes", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");

    await user.type(field("Note"), "x");

    expect(button("Elimina bozza")).toBeDisabled();
  });
});

describe("order with invoices", () => {
  const openOrder = async (): Promise<void> => {
    testRoutes(routes, "/orders/4");
    await screen.findByText("Fatture", { selector: "h3" });
    await pause();
  };

  const partly = (change: Partial<Order> = {}): Order =>
    order({
      status: "partly_invoiced",
      actions: ["close", "edit", "invoice"],
      lines: [orderLine(1, { invoiced_quantity: "4", remaining_quantity: "6" })],
      ...change,
    });

  it("shows the progress of each line, its invoices and the way to create one", async () => {
    server.order = partly();
    await openOrder();

    expect(
      screen.getByText("Ordinato 10 pz, fatturato 4 pz, da fatturare 6 pz"),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Bozza" })).toHaveAttribute("href", "/invoices/7");
    expect(screen.getByRole("link", { name: "Crea fattura" })).toHaveAttribute(
      "href",
      "/invoices/new?order=4",
    );
    expect(server.queries).toContain("?order_id=4&sort=date&direction=desc&page_size=100");
    expect(screen.queryByRole("button", { name: "Annulla ordine" })).not.toBeInTheDocument();
  });

  it("cannot create an invoice with unsaved changes", async () => {
    const user = userEvent.setup();
    server.order = partly();
    await openOrder();

    await user.type(field("Note"), "x");

    expect(button("Crea fattura")).toBeDisabled();
    expect(screen.queryByRole("link", { name: "Crea fattura" })).not.toBeInTheDocument();
  });

  it("closes and reopens the order", async () => {
    const user = userEvent.setup();
    server.order = partly();
    await openOrder();

    await confirm(user, "Chiudi ordine");

    expect(await screen.findByText("Chiuso")).toBeInTheDocument();
    expect(screen.getByText("Ordine chiuso: riaprilo per modificarlo.")).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Crea fattura" })).not.toBeInTheDocument();

    await user.click(button("Riapri ordine"));

    expect(await screen.findByRole("form", { name: "Scheda ordine" })).toBeInTheDocument();
    expect(server.sent.map((item) => item.path)).toEqual(["orders/4/close", "orders/4/reopen"]);
  });

  it("offers to close an order invoiced only with a free line", async () => {
    server.order = order({ actions: ["close", "edit", "invoice"] });
    await openOrder();

    expect(button("Chiudi ordine")).toBeEnabled();
    expect(screen.queryByRole("button", { name: "Annulla ordine" })).not.toBeInTheDocument();
  });

  it("says why an invoiced order cannot be cancelled", async () => {
    const user = userEvent.setup();
    server.write = () => problem(CONFLICT, "order_invoiced");
    await openOrder();

    await confirm(user, "Annulla ordine");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "L'ordine ha delle fatture: non si può annullare.",
    );
  });

  it.each([
    ["open", "Aperto"],
    ["partly_invoiced", "Fatturato in parte"],
    ["invoiced", "Fatturato"],
    ["closed", "Chiuso"],
    ["cancelled", "Annullato"],
  ] as const)("names the status %s", async (status, label) => {
    server.order = order({ status, actions: [] });

    testRoutes(routes, "/orders/4");

    expect(await screen.findByText(label)).toBeInTheDocument();
  });

  it("shows below_invoiced at the quantity and at the lines", async () => {
    const user = userEvent.setup();
    server.order = partly();
    server.write = () =>
      problem(UNPROCESSABLE, "validation_failed", [
        { location: "body.lines[0].quantity", code: "below_invoiced" },
        { location: "body.lines", code: "in_use" },
      ]);
    await openOrder();

    await retype(user, field("Quantità, riga 1"), "3");
    await user.click(save());

    await waitFor(() => {
      expect(field("Quantità, riga 1")).toHaveAccessibleDescription(
        "Meno della quantità già fatturata.",
      );
    });
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Una riga già fatturata non si può togliere.",
    );
  });
});

describe("customer invoices", () => {
  it("lists the newest ones with links to all and to a new one", async () => {
    testRoutes(routes, "/customers/1");
    const card = await screen.findByRole("region", { name: "Fatture" });
    await within(card).findByRole("link", { name: "Bozza" });

    expect(server.queries).toContain("?customer_id=1&sort=date&direction=desc&page_size=5");
    expect(card).toHaveTextContent("10/03/2026");
    expect(within(card).getByRole("link", { name: "Vedi tutte le fatture (1)" })).toHaveAttribute(
      "href",
      "/invoices?customer_id=1",
    );
    expect(within(card).getByRole("link", { name: "Nuova fattura" })).toHaveAttribute(
      "href",
      "/invoices/new?customer=1",
    );
  });
});
