import { focusManager } from "@tanstack/react-query";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import { UNAUTHORIZED } from "../api/session";
import type { components } from "../api/schema";
import { NEW_CUSTOMER } from "../customers/customer";
import type { Customer } from "../customers/customer";
import { NEW_ORDER } from "../orders/order";
import type { Order, OrderSummary } from "../orders/order";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { today } from "../ui/today";
import { NEW_INVOICE } from "./invoice";
import type { Invoice, InvoiceInput, InvoiceSummary } from "./invoice";

type OrderLine = components["schemas"]["OrderLine"];
type InvoiceLine = components["schemas"]["InvoiceLine"];
type StockShortage = components["schemas"]["StockShortage"];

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
  default: true,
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
  credited_line_id: null,
  returned: false,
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
  actions: ["delete", "edit", "issue"],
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
  number: null,
  number_mark: "",
  imported: false,
  year: null,
  owed_cents: 0,
  payment_status: null,
  kind: "invoice",
  ...change,
});

const CUSTOMER: Customer = {
  ...NEW_CUSTOMER,
  id: 1,
  name: "Alfa",
  payment_term_id: 1,
  version: 1,
};

const issued = (change: Partial<Invoice> = {}): Invoice =>
  invoice({
    status: "issued",
    number: 12,
    year: 2026,
    issued_at: "2026-03-10T10:00:00Z",
    customer_name: "Alfa di allora",
    customer: {
      kind: "business",
      name: "Alfa di allora",
      vat_number: "IT00000000000",
      tax_code: "",
      address: {
        street: "Via Vecchia 1",
        postal_code: "00100",
        city: "Roma",
        province: "RM",
        country: "IT",
      },
      email: "",
      phone: "",
    },
    company: {
      name: "Emittente Uno",
      vat_number: "IT11111111111",
      tax_code: "",
      address: {
        street: "Via Ditta 2",
        postal_code: "20100",
        city: "Milano",
        province: "MI",
        country: "IT",
      },
      email: "",
      certified_email: "",
      phone: "",
      website: "",
      bank_name: "",
      iban: "IT60X0542811101000000123456",
      logo_version: "",
    },
    totals: { net_cents: 800, vat_cents: 176, gross_cents: 976, vat_summary: [] },
    gross_cents: 976,
    version: 2,
    actions: ["cancel", "create_credit_note"],
    ...change,
  });

const server = {
  order: order(),
  sums: { gross_cents: 0, owed_cents: 0 },
  orders: [] as OrderSummary[],
  invoice: invoice(),
  summaries: [] as InvoiceSummary[],
  customer: CUSTOMER,
  terms: 30,
  endOfMonth: false,
  proposalFails: false,
  proposalHeld: false,
  available: {} as Record<number, string>,
  queries: [] as string[],
  sent: [] as { method: string; path: string; body: InvoiceInput | null }[],
  write: null as (() => Response | Promise<Response>) | null,
  saving: null as Promise<void> | null,
  invoiceableFails: false,
  next: 12 as number | null,
  nextE: 4,
  gone: [] as number[],
  defaultNumbering: 1,
  numberingsHeld: null as Promise<void> | null,
  issued: [] as { path: string; body: unknown }[],
  reads: [] as string[],
  shortages: [] as StockShortage[] | null,
};

const numbering = (id: number, mark: string, description: string, next: number) => ({
  id,
  mark,
  description,
  default: id === server.defaultNumbering,
  archived: false,
  used: true,
  next_number: next,
  version: 1,
});

const numberings = (): components["schemas"]["Numbering"][] => [
  numbering(1, "", "", server.next ?? 1),
  numbering(2, "E", "Elettronica", server.nextE),
  numbering(3, "bis", "", 1),
];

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
  if (request.method === "GET") {
    server.reads.push(`${path}${url.search}`);
  }
  if (path.endsWith("/stock-shortages")) {
    return server.shortages === null
      ? problem(FAILED, "internal_error")
      : Response.json({ items: server.shortages });
  }
  if (path === "numberings") {
    await server.numberingsHeld;
    return server.next === null
      ? problem(FAILED, "internal_error")
      : Response.json({
          year: Number(url.searchParams.get("year")),
          items: numberings().filter((item) => !server.gone.includes(item.id)),
        });
  }
  if (/^invoices\/\d+\/(issue|cancel)$/.test(path)) {
    const body = (await request.json()) as {
      number?: number;
      numbering_id?: number;
      reason?: string;
    };
    server.issued.push({ path, body });
    if (server.write !== null) {
      return server.write();
    }
    server.invoice =
      body.number === undefined
        ? {
            ...server.invoice,
            status: "cancelled",
            cancelled_at: "2026-03-12T23:30:00Z",
            cancel_reason: body.reason ?? "",
            actions: [],
            version: server.invoice.version + 1,
          }
        : issued({
            number: body.number,
            number_mark: numberings().find((item) => item.id === body.numbering_id)?.mark,
            version: server.invoice.version + 1,
          });
    return Response.json(server.invoice);
  }
  if (path === "invoices" && request.method === "GET") {
    server.queries.push(url.search);
    return Response.json({
      items: server.summaries,
      total: server.summaries.length,
      ...server.sums,
    });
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
  if (path === "payment-terms") {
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
    const own = server.customer.payment_term_id === null ? null : CUSTOMER_TERMS;
    const days = own ?? server.terms;
    return Response.json({
      due_date: later(url.searchParams.get("date") ?? "", days),
      days,
      end_of_month: server.endOfMonth,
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
  server.sums = { gross_cents: 0, owed_cents: 0 };
  server.customer = CUSTOMER;
  server.terms = 30;
  server.endOfMonth = false;
  server.proposalFails = false;
  server.proposalHeld = false;
  server.available = {};
  server.queries = [];
  server.sent = [];
  server.write = null;
  server.saving = null;
  server.invoiceableFails = false;
  server.next = 12;
  server.nextE = 4;
  server.gone = [];
  server.defaultNumbering = 1;
  server.numberingsHeld = null;
  server.issued = [];
  server.reads = [];
  server.shortages = [];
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
    expect(screen.getByRole("combobox", { name: "Stato" })).toHaveValue("all");
  });

  it("sums what the filters find above the table", async () => {
    server.sums = { gross_cents: 123456, owed_cents: 2300 };
    testRoutes(routes, "/invoices");

    expect(await screen.findByText("Totale emesso: 1.234,56 €")).toBeInTheDocument();
    expect(screen.getByText("Da incassare: 23,00 €")).toBeInTheDocument();
  });

  it("leaves out what is to collect when nothing is owed", async () => {
    server.sums = { gross_cents: 976, owed_cents: 0 };
    testRoutes(routes, "/invoices");

    expect(await screen.findByText("Totale emesso: 9,76 €")).toBeInTheDocument();
    expect(screen.queryByText(/Da incassare:/)).not.toBeInTheDocument();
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
    server.customer = { ...CUSTOMER, payment_term_id: null };
    server.terms = terms;
    await openForm("/invoices/new?customer=1");

    await retype(user, date(), "2026-01-31");

    expect(due()).toHaveValue(expected);
    expect(due()).toHaveAccessibleDescription(hint);
  });

  it("says that the customer terms run to the end of the month", async () => {
    server.endOfMonth = true;

    await openForm("/invoices/new?customer=1");

    expect(due()).toHaveAccessibleDescription("60 giorni fine mese, dal cliente");
  });

  it("says that the default runs to the end of the month", async () => {
    server.customer = { ...CUSTOMER, payment_term_id: null };
    server.terms = 0;
    server.endOfMonth = true;

    await openForm("/invoices/new?customer=1");

    expect(due()).toHaveAccessibleDescription("fine mese, predefinito");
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
      kind: "invoice",
      credited_invoice_id: null,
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
          credited_line_id: null,
          returned: false,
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

const holdWrite = (): {
  dropFocus: (submit: HTMLElement) => Promise<void>;
  answer: (response: Response) => void;
} => {
  let release: (response: Response) => void = () => undefined;
  server.write = () =>
    new Promise<Response>((resolve) => {
      release = resolve;
    });
  return {
    dropFocus: async (submit) => {
      await waitFor(() => {
        expect(submit).toBeDisabled();
      });
      act(() => {
        submit.removeAttribute("disabled");
        submit.blur();
        submit.setAttribute("disabled", "");
      });
      expect(document.body).toHaveFocus();
    },
    answer: (response) => {
      release(response);
    },
  };
};

const openIssue = async (user: UserEvent): Promise<HTMLElement> => {
  await user.click(button("Emetti fattura"));
  const dialog = screen.getByRole("dialog", { name: "Emettere la fattura?" });
  await waitFor(() => {
    expect(within(dialog).getByRole("button", { name: "Emetti fattura" })).toBeEnabled();
  });
  return dialog;
};

const numberField = (): HTMLElement => screen.getByRole("textbox", { name: "Numero" });

const issueIn = (dialog: HTMLElement): HTMLElement =>
  within(dialog).getByRole("button", { name: "Emetti fattura" });

const refuse = (errors: { location: string; code: string }[]): void => {
  server.write = () => problem(UNPROCESSABLE, "validation_failed", errors);
};

describe("issuing", () => {
  it("proposes the number of the year, sends the chosen one and shows the issued invoice", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    const dialog = await openIssue(user);

    await waitFor(() => {
      expect(numberField()).toHaveValue("12");
    });
    expect(server.reads).toContain("numberings?status=active&year=2026");
    expect(dialog).toHaveTextContent("/ 2026");
    expect(dialog).toHaveTextContent("fatturazione elettronica");
    expect(dialog).toHaveTextContent("10/03/2026");
    expect(dialog).toHaveTextContent("Alfa");

    await retype(user, numberField(), "15");
    server.reads = [];
    await user.dblClick(issueIn(dialog));

    const title = await screen.findByRole("heading", { name: "Fattura 15/2026" });
    expect(title).toBeInTheDocument();
    expect(server.issued).toEqual([
      { path: "invoices/7/issue", body: { number: 15, numbering_id: 1, version: 1 } },
    ]);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Salva" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Elimina bozza" })).not.toBeInTheDocument();
    expect(screen.getByText("Fattura 15/2026 emessa.")).toBeInTheDocument();
    await waitFor(() => {
      expect(button("Annulla fattura")).toHaveFocus();
    });
  });

  it("lets the number be typed when there is no proposal, and issues once one arrives", async () => {
    const user = userEvent.setup();
    server.next = null;
    await openForm("/invoices/7");
    const dialog = await openIssue(user);
    expect(numberingField()).toHaveAccessibleDescription("Errore interno del server.");

    await user.click(issueIn(dialog));
    expect(numberField()).toHaveAccessibleDescription("Campo obbligatorio.");
    await user.type(numberField(), "3");
    await user.click(issueIn(dialog));
    await act(pause);
    expect(server.issued).toEqual([]);

    server.next = 12;
    await user.click(issueIn(dialog));
    await waitFor(() => {
      expect(numberingField()).toHaveValue("1");
    });
    expect(numberField()).toHaveValue("3");
    await user.click(issueIn(dialog));

    await screen.findByRole("heading", { name: "Fattura 3/2026" });
  });

  it("keeps the dialog and the number when the number is taken", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    const dialog = await openIssue(user);
    await waitFor(() => {
      expect(numberField()).toHaveValue("12");
    });
    refuse([{ location: "body.number", code: "already_used" }]);
    server.next = 13;

    await user.click(issueIn(dialog));

    await waitFor(() => {
      expect(numberField()).toHaveAccessibleDescription("Valore già usato.");
    });
    expect(numberField()).toHaveValue("12");
    expect(within(dialog).queryByRole("alert")).not.toBeInTheDocument();
  });

  it("warns about a number above the proposed one and still issues it", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    const dialog = await openIssue(user);
    await waitFor(() => {
      expect(numberField()).toHaveValue("12");
    });
    const warning = /Numero più alto di quello proposto/;
    expect(within(dialog).queryByText(warning)).not.toBeInTheDocument();

    await retype(user, numberField(), "11");
    expect(within(dialog).queryByText(warning)).not.toBeInTheDocument();
    await retype(user, numberField(), "12");
    expect(within(dialog).queryByText(warning)).not.toBeInTheDocument();
    await retype(user, numberField(), "13");
    expect(within(dialog).getByText(warning)).toBeInTheDocument();
    await user.click(issueIn(dialog));

    await screen.findByRole("heading", { name: "Fattura 13/2026" });
  });

  it.each([
    ["a refused number", "body.number", "already_used", numberField],
    [
      "missing data",
      "customer.address.city",
      "required",
      (): HTMLElement => issueIn(screen.getByRole("dialog")),
    ],
  ])("gives the focus back after %s", async (_, location, code, target) => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    const dialog = await openIssue(user);
    await waitFor(() => {
      expect(numberField()).toHaveValue("12");
    });
    const held = holdWrite();

    await user.click(issueIn(dialog));
    await held.dropFocus(issueIn(dialog));
    held.answer(problem(UNPROCESSABLE, "validation_failed", [{ location, code }]));

    await waitFor(() => {
      expect(target()).toHaveFocus();
    });
  });

  it("leaves a focus that stayed in the dialog alone", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    const dialog = await openIssue(user);
    await waitFor(() => {
      expect(numberField()).toHaveValue("12");
    });
    const held = holdWrite();

    await user.click(issueIn(dialog));
    await waitFor(() => {
      expect(server.issued).toHaveLength(1);
    });
    await act(pause);
    const close = within(dialog).getByRole("button", { name: "Chiudi" });
    act(() => {
      close.focus();
    });
    held.answer(problem(FAILED, "internal_error"));

    await within(dialog).findByRole("alert");
    expect(close).toHaveFocus();
  });

  it("suggests the next free number and uses it only on request", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    const dialog = await openIssue(user);
    await waitFor(() => {
      expect(numberField()).toHaveValue("12");
    });
    refuse([{ location: "body.number", code: "already_used" }]);
    server.next = 13;

    await user.click(issueIn(dialog));
    const suggestion = await within(dialog).findByRole("button", {
      name: "Prossimo numero libero: 13",
    });
    expect(numberField()).toHaveValue("12");
    await user.click(suggestion);

    expect(numberField()).toHaveValue("13");
    expect(numberField()).toHaveFocus();
    expect(numberField()).not.toHaveAccessibleDescription("Valore già usato.");
    expect(suggestion).not.toBeInTheDocument();
    server.write = null;
    await user.click(issueIn(dialog));
    await screen.findByRole("heading", { name: "Fattura 13/2026" });
  });

  it("suggests nothing when the next number cannot be read again", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    const dialog = await openIssue(user);
    await waitFor(() => {
      expect(numberField()).toHaveValue("12");
    });
    refuse([{ location: "body.number", code: "already_used" }]);
    server.next = null;
    server.reads = [];

    await user.click(issueIn(dialog));
    await waitFor(() => {
      expect(server.reads).toContain("numberings?status=active&year=2026");
    });
    await act(pause);

    expect(numberField()).toHaveValue("12");
    expect(within(dialog).queryByRole("button", { name: /^Prossimo/ })).not.toBeInTheDocument();
  });

  it.each([
    ["company.name", "required", "Manca il nome o la ragione sociale", "/settings/company"],
    ["company.vat_number", "required", "Manca la partita IVA", "/settings/company"],
    ["company.address.street", "required", "Manca la via", "/settings/company"],
    ["company.address.postal_code", "required", "Manca il CAP", "/settings/company"],
    ["company.address.city", "required", "Manca la città", "/settings/company"],
    ["company.address.country", "required", "Manca il paese", "/settings/company"],
    ["customer.address.street", "required", "Manca la via", "/customers/1"],
    ["customer.address.city", "required", "Manca la città", "/customers/1"],
    ["customer.address.country", "required", "Manca il paese", "/customers/1"],
    [
      "customer.vat_number",
      "required",
      "Manca la partita IVA o il codice fiscale: ne basta uno",
      "/customers/1",
    ],
    [
      "customer.tax_code",
      "required",
      "Manca il codice fiscale o la partita IVA: ne basta uno",
      "/customers/1",
    ],
    ["customer.address.postal_code", "required", "Manca il CAP", "/customers/1"],
  ])("says that %s is missing, with its link", async (location, code, text, href) => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    const dialog = await openIssue(user);
    await waitFor(() => {
      expect(numberField()).toHaveValue("12");
    });
    refuse([{ location, code }]);

    await user.click(issueIn(dialog));

    const list = await within(dialog).findByRole("alert");
    expect(within(list).getByText(text)).toBeInTheDocument();
    expect(within(list).getByRole("link")).toHaveAttribute("href", href);
  });

  it("points at the line short of stock, the late date and what it does not know", async () => {
    const user = userEvent.setup();
    server.invoice = invoice({ lines: [invoiceLine(1, { product_id: 3 })] });
    await openForm("/invoices/7");
    const dialog = await openIssue(user);
    await waitFor(() => {
      expect(numberField()).toHaveValue("12");
    });
    refuse([
      { location: "lines[0].quantity", code: "stock_too_low" },
      { location: "invoice.date", code: "out_of_range" },
      { location: "somewhere.else", code: "invalid" },
    ]);

    await user.click(issueIn(dialog));

    const list = await within(dialog).findByRole("alert");
    expect(within(list).getByRole("link", { name: "Riga 1: Voce 1" })).toHaveAttribute(
      "href",
      "/products/3",
    );
    expect(list).toHaveTextContent("Giacenza insufficiente");
    expect(list).toHaveTextContent("La data della fattura è nel futuro");
    expect(list).toHaveTextContent("Un altro dato impedisce l'emissione.");
  });

  it.each(["outdated", "invoice_not_draft"])(
    "offers to load the current state on %s",
    async (code) => {
      const user = userEvent.setup();
      await openForm("/invoices/7");
      const dialog = await openIssue(user);
      await waitFor(() => {
        expect(numberField()).toHaveValue("12");
      });
      server.write = () => problem(CONFLICT, code);
      await user.click(issueIn(dialog));
      await within(dialog).findByRole("alert");

      server.invoice = issued({ number: 9 });
      await user.click(within(dialog).getByRole("button", { name: "Ricarica" }));

      await screen.findByRole("heading", { name: "Fattura 9/2026" });
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    },
  );

  it("is not offered with unsaved changes", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");

    await user.type(field("Note"), "x");

    expect(button("Emetti fattura")).toBeDisabled();
  });

  it("gives the focus back to its button when closed", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    await openIssue(user);
    await waitFor(() => {
      expect(numberField()).toHaveValue("12");
    });

    await user.keyboard("{Escape}");

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(button("Emetti fattura")).toHaveFocus();
  });
});

describe("issued invoice", () => {
  it("shows the frozen data, not the current customer", async () => {
    server.invoice = issued({ order_id: 4, order_number: 12, order_year: 2026, notes: "Grazie" });

    testRoutes(routes, "/invoices/7");

    await screen.findByRole("heading", { name: "Fattura 12/2026" });
    const page = screen.getByRole("main");
    expect(page).toHaveTextContent("Alfa di allora");
    expect(page).toHaveTextContent("Via Vecchia 1");
    expect(page).toHaveTextContent("IT00000000000");
    expect(page).toHaveTextContent("Emittente Uno");
    expect(page).toHaveTextContent("IT60X0542811101000000123456");
    expect(page).toHaveTextContent("Grazie");
    expect(screen.getByRole("link", { name: "12/2026" })).toHaveAttribute("href", "/orders/4");
    expect(screen.queryByRole("form")).not.toBeInTheDocument();
    expect(server.reads.some((path) => path.startsWith("customers/"))).toBe(false);
    expect(server.reads.some((path) => path.startsWith("company"))).toBe(false);
  });

  it("is cancelled with a reason only and keeps showing it", async () => {
    const user = userEvent.setup();
    server.invoice = issued();
    testRoutes(routes, "/invoices/7");
    await user.click(await screen.findByRole("button", { name: "Annulla fattura" }));
    const dialog = screen.getByRole("dialog", { name: "Annullare la fattura?" });
    const submit = within(dialog).getByRole("button", { name: "Annulla fattura" });

    await user.click(submit);
    const reason = within(dialog).getByRole("textbox", { name: "Motivo" });
    expect(reason).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(server.issued).toEqual([]);

    await user.type(reason, "Errore di prezzo");
    await user.dblClick(submit);

    expect(await screen.findByText("Fattura annullata il 13/03/2026")).toBeInTheDocument();
    expect(screen.getByText("Motivo: Errore di prezzo")).toBeInTheDocument();
    expect(screen.getByText("Fattura 12/2026 annullata.")).toBeInTheDocument();
    expect(server.issued).toEqual([
      { path: "invoices/7/cancel", body: { reason: "Errore di prezzo", version: 2 } },
    ]);
    expect(screen.queryByRole("button", { name: "Annulla fattura" })).not.toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Fattura 12/2026" })).toBeInTheDocument();
  });

  it("gives the focus back to the dialog after a failed cancellation", async () => {
    const user = userEvent.setup();
    server.invoice = issued();
    testRoutes(routes, "/invoices/7");
    await user.click(await screen.findByRole("button", { name: "Annulla fattura" }));
    const dialog = screen.getByRole("dialog");
    await user.type(within(dialog).getByRole("textbox", { name: "Motivo" }), "errata");
    const submit = within(dialog).getByRole("button", { name: "Annulla fattura" });
    const held = holdWrite();

    await user.click(submit);
    await held.dropFocus(submit);
    held.answer(problem(FAILED, "internal_error"));

    await within(dialog).findByRole("alert");
    await waitFor(() => {
      expect(submit).toHaveFocus();
    });
  });

  it("gives the focus back to the cancel button when closed", async () => {
    const user = userEvent.setup();
    server.invoice = issued();
    testRoutes(routes, "/invoices/7");
    await user.click(await screen.findByRole("button", { name: "Annulla fattura" }));

    await user.click(screen.getByRole("button", { name: "Non annullare" }));

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(button("Annulla fattura")).toHaveFocus();
  });

  it("says why it cannot be cancelled and loads the current state", async () => {
    const user = userEvent.setup();
    server.invoice = issued();
    testRoutes(routes, "/invoices/7");
    await user.click(await screen.findByRole("button", { name: "Annulla fattura" }));
    const dialog = screen.getByRole("dialog");
    await user.type(within(dialog).getByRole("textbox", { name: "Motivo" }), "No");
    server.write = () => problem(CONFLICT, "invoice_not_issued");
    await user.click(within(dialog).getByRole("button", { name: "Annulla fattura" }));

    expect(await within(dialog).findByRole("alert")).toHaveTextContent("non è emessa");
    server.invoice = issued({
      status: "cancelled",
      cancelled_at: "2026-03-11T08:00:00Z",
      cancel_reason: "Altro",
      actions: [],
    });
    await user.click(within(dialog).getByRole("button", { name: "Ricarica" }));

    expect(await screen.findByText("Motivo: Altro")).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});

describe("invoice numbers and statuses", () => {
  const three = [
    summary(),
    summary({ id: 8, status: "issued", number: 2, year: 2026 }),
    summary({ id: 9, status: "cancelled", number: 1, year: 2026 }),
  ];

  it("shows them in the list, filtered and sorted by the server", async () => {
    const user = userEvent.setup();
    server.summaries = three;
    testRoutes(routes, "/invoices?sort=number&direction=asc");
    const table = await screen.findByRole("table");
    await within(table).findAllByText("Alfa");

    const [, draft, sent, cancelled] = within(table).getAllByRole("row");
    expect(draft).toHaveTextContent("Bozza");
    expect(sent).toHaveTextContent("2/2026");
    expect(sent).toHaveTextContent("Emessa");
    expect(cancelled).toHaveTextContent("1/2026");
    expect(cancelled).toHaveTextContent("Annullata");
    expect(server.queries[0]).toBe("?sort=number&direction=asc&page=1&page_size=20");

    await user.selectOptions(screen.getByRole("combobox", { name: "Stato" }), "cancelled");

    await waitFor(() => {
      expect(server.queries.at(-1)).toContain("status=cancelled");
    });
  });

  it("names the invoices of an order and of a customer", async () => {
    server.summaries = three;

    testRoutes(routes, "/orders/4");

    expect(await screen.findByRole("link", { name: "2/2026" })).toHaveAttribute(
      "href",
      "/invoices/8",
    );
    expect(screen.getByRole("link", { name: "1/2026" })).toHaveAttribute("href", "/invoices/9");
  });
});

const shortage = (id: number, change: Partial<StockShortage> = {}): StockShortage => ({
  product_id: id,
  code: `P${String(id)}`,
  name: `Prodotto ${String(id)}`,
  unit: "pz",
  needed: "10",
  on_hand: "6",
  ...change,
});

describe("stock check before issuing", () => {
  it("warns about every product short and still lets the invoice be issued", async () => {
    const user = userEvent.setup();
    server.shortages = [shortage(3), shortage(5, { needed: "2.5", on_hand: "-1", unit: "kg" })];
    await openForm("/invoices/7");
    const dialog = await openIssue(user);

    expect(dialog).toHaveTextContent("Giacenza insufficiente");
    expect(dialog).toHaveTextContent("servono 10 pz, in magazzino 6 pz");
    expect(dialog).toHaveTextContent("servono 2,5 kg, in magazzino -1 kg");
    expect(within(dialog).getByRole("link", { name: "P3 Prodotto 3" })).toHaveAttribute(
      "href",
      "/products/3",
    );
    expect(within(dialog).getByRole("link", { name: "P5 Prodotto 5" })).toHaveAttribute(
      "href",
      "/products/5",
    );
    expect(within(dialog).queryByRole("alert")).not.toBeInTheDocument();

    await user.click(issueIn(dialog));

    await screen.findByRole("heading", { name: "Fattura 12/2026" });
  });

  it("says when there is enough", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    const dialog = await openIssue(user);

    expect(dialog).toHaveTextContent("Giacenza sufficiente.");
    expect(dialog).not.toHaveTextContent("Giacenza insufficiente");
  });

  it("does not block issuing when it fails, and asks again when reopened", async () => {
    const user = userEvent.setup();
    server.shortages = null;
    await openForm("/invoices/7");
    const first = await openIssue(user);

    expect(first).toHaveTextContent("Non è stato possibile controllare la giacenza.");

    await user.keyboard("{Escape}");
    server.shortages = [shortage(3)];
    const dialog = await openIssue(user);

    expect(dialog).toHaveTextContent("servono 10 pz");
    await user.click(issueIn(dialog));
    await screen.findByRole("heading", { name: "Fattura 12/2026" });
  });

  it("is replaced by the refusal of the server", async () => {
    const user = userEvent.setup();
    server.invoice = invoice({ lines: [invoiceLine(1, { product_id: 3 })] });
    server.shortages = [shortage(3)];
    await openForm("/invoices/7");
    const dialog = await openIssue(user);
    refuse([{ location: "lines[0].quantity", code: "stock_too_low" }]);

    await user.click(issueIn(dialog));

    await within(dialog).findByRole("alert");
    expect(dialog).not.toHaveTextContent("servono 10 pz");
    expect(within(dialog).getAllByRole("link")).toHaveLength(1);
  });
});

describe("draft issued elsewhere", () => {
  const refetch = async (): Promise<void> => {
    server.invoice = issued({ version: 2 });
    await act(async () => {
      focusManager.setFocused(false);
      focusManager.setFocused(true);
      await new Promise<void>((resolve) => setTimeout(resolve, PAUSE_MS));
    });
    focusManager.setFocused(undefined);
  };

  it("shows the issued invoice when nothing was changed", async () => {
    await openForm("/invoices/7");

    await refetch();

    expect(await screen.findByRole("heading", { name: "Fattura 12/2026" })).toBeInTheDocument();
    expect(screen.queryByRole("form")).not.toBeInTheDocument();
  });

  it("keeps the changed form until the current state is loaded", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    await user.type(field("Note"), "Mie note");

    await refetch();

    expect(field("Note")).toHaveValue("Mie note");
    expect(screen.getByRole("alert")).toHaveTextContent("non è più una bozza");

    await confirm(user, "Ricarica");

    expect(await screen.findByRole("heading", { name: "Fattura 12/2026" })).toBeInTheDocument();
    expect(screen.queryByRole("form")).not.toBeInTheDocument();
  });

  it("switches when the changes are discarded", async () => {
    const user = userEvent.setup();
    await openForm("/invoices/7");
    await user.type(field("Note"), "Mie note");
    await refetch();

    await user.click(button("Annulla modifiche"));

    expect(await screen.findByRole("heading", { name: "Fattura 12/2026" })).toBeInTheDocument();
  });
});

const imported = (change: Partial<Invoice> = {}): Invoice =>
  issued({
    imported: true,
    due_date: null,
    lines: [],
    company: null,
    customer: {
      kind: "business",
      name: "Alfa di allora",
      vat_number: "",
      tax_code: "",
      address: { street: "", postal_code: "", city: "", province: "", country: "" },
      email: "",
      phone: "",
    },
    totals: null,
    gross_cents: 976,
    owed_cents: 976,
    payment_status: "unpaid",
    actions: ["cancel", "record_payment"],
    ...change,
  });

describe("imported invoice", () => {
  it("shows one total with the VAT included in place of lines, totals and issuer", async () => {
    server.invoice = imported();

    testRoutes(routes, "/invoices/7");

    await screen.findByRole("heading", { name: "Fattura 12/2026" });
    expect(screen.getByText("Importata dal foglio Excel")).toBeInTheDocument();
    const total = screen.getByRole("region", { name: "Totale" });
    expect(total).toHaveTextContent("9,76");
    expect(total).toHaveTextContent("IVA inclusa, aliquota non specificata");
    expect(screen.queryByRole("region", { name: "Righe" })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Totali" })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Emittente" })).not.toBeInTheDocument();
    expect(screen.queryByText("Imponibile")).not.toBeInTheDocument();
  });

  it("says the same in English", async () => {
    await i18n.changeLanguage("en");
    server.invoice = imported();

    testRoutes(routes, "/invoices/7");

    await screen.findByRole("heading", { name: "Invoice 12/2026" });
    expect(screen.getByText("Imported from the spreadsheet")).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Total" })).toHaveTextContent(
      "VAT included, rate not specified",
    );
    await act(() => i18n.changeLanguage("it"));
  });

  it("leaves out the buyer details and the due date it does not have", async () => {
    server.invoice = imported();

    testRoutes(routes, "/invoices/7");

    const details = await screen.findByRole("region", { name: "Dati" });
    expect(details).toHaveTextContent("Alfa di allora");
    expect(within(details).queryByText("Scadenza")).not.toBeInTheDocument();
    expect(within(details).queryByText("Partita IVA")).not.toBeInTheDocument();
    expect(within(details).queryByText("Codice fiscale")).not.toBeInTheDocument();
    expect(within(details).queryByText("Indirizzo")).not.toBeInTheDocument();
  });

  it("keeps a due date that the file has", async () => {
    server.invoice = imported({ due_date: "2026-04-09" });

    testRoutes(routes, "/invoices/7");

    const details = await screen.findByRole("region", { name: "Dati" });
    expect(details).toHaveTextContent("09/04/2026");
  });

  it("takes payments and cancelling but offers no credit note", async () => {
    server.invoice = imported();

    testRoutes(routes, "/invoices/7");

    expect(await screen.findByRole("button", { name: "Registra pagamento" })).toBeInTheDocument();
    expect(button("Annulla fattura")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Crea nota di credito" })).not.toBeInTheDocument();
  });

  it("shows the mark in its number", async () => {
    server.invoice = imported({ number_mark: "bis" });

    testRoutes(routes, "/invoices/7");

    expect(await screen.findByRole("heading", { name: "Fattura 12/bis/2026" })).toBeInTheDocument();
  });

  it("is listed with its mark and an empty due date", async () => {
    server.summaries = [
      summary({
        status: "issued",
        number: 5,
        number_mark: "E",
        imported: true,
        year: 2026,
        due_date: null,
        order_id: null,
        order_number: null,
        order_year: null,
      }),
    ];

    testRoutes(routes, "/invoices");

    const table = await screen.findByRole("table");
    await within(table).findAllByText("Alfa");
    const [, row] = within(table).getAllByRole("row");
    expect(row).toHaveTextContent("5/E/2026");
    expect(row).not.toHaveTextContent("Scadenza");
    expect(within(table).queryByText(/Invalid/)).not.toBeInTheDocument();
    expect([...table.querySelectorAll("time")].map((time) => time.dateTime)).toEqual([
      "2026-03-10",
    ]);
  });
});

const numberingField = (): HTMLElement => screen.getByRole("combobox", { name: "Numerazione" });

const openProposed = async (user: UserEvent): Promise<HTMLElement> => {
  await openForm("/invoices/7");
  const dialog = await openIssue(user);
  await waitFor(() => {
    expect(numberField()).toHaveValue("12");
  });
  return dialog;
};

const listReads = (): string[] => server.reads.filter((read) => read.startsWith("numberings"));

describe("numberings", () => {
  it("preselects the default and shows the proposal of another at once", async () => {
    const user = userEvent.setup();
    const dialog = await openProposed(user);
    expect(numberingField()).toHaveValue("1");
    expect(
      within(numberingField())
        .getAllByRole("option")
        .map((option) => option.textContent),
    ).toEqual(["Normale", "E · Elettronica", "bis"]);

    await user.selectOptions(numberingField(), "2");

    expect(numberField()).toHaveValue("4");
    expect(dialog).toHaveTextContent("/ E / 2026");
    expect(listReads()).toEqual(["numberings?status=active&year=2026"]);
    await user.click(issueIn(dialog));

    await screen.findByRole("heading", { name: "Fattura 4/E/2026" });
    expect(server.issued).toEqual([
      { path: "invoices/7/issue", body: { number: 4, numbering_id: 2, version: 1 } },
    ]);
  });

  it("preselects a default that is not the normal one", async () => {
    const user = userEvent.setup();
    server.defaultNumbering = 2;
    await openForm("/invoices/7");
    const dialog = await openIssue(user);

    await waitFor(() => {
      expect(numberingField()).toHaveValue("2");
    });
    expect(numberField()).toHaveValue("4");
    expect(dialog).toHaveTextContent("/ E / 2026");
    await user.click(issueIn(dialog));

    await screen.findByRole("heading", { name: "Fattura 4/E/2026" });
    expect(server.issued).toEqual([
      { path: "invoices/7/issue", body: { number: 4, numbering_id: 2, version: 1 } },
    ]);
  });

  it("clears the typed number and the refusal when the numbering changes", async () => {
    const user = userEvent.setup();
    const dialog = await openProposed(user);
    refuse([{ location: "body.number", code: "already_used" }]);
    server.next = 13;
    await user.click(issueIn(dialog));
    await within(dialog).findByRole("button", { name: "Prossimo numero libero: 13" });

    await user.selectOptions(numberingField(), "2");

    expect(numberField()).toHaveValue("4");
    expect(numberField()).not.toHaveAccessibleDescription();
    expect(within(dialog).queryByRole("button", { name: /^Prossimo/ })).not.toBeInTheDocument();
    await user.selectOptions(numberingField(), "1");
    expect(numberField()).toHaveValue("13");
  });

  it("offers the new proposal of the chosen numbering after a used number", async () => {
    const user = userEvent.setup();
    const dialog = await openProposed(user);
    await user.selectOptions(numberingField(), "2");
    refuse([{ location: "body.number", code: "already_used" }]);
    server.nextE = 5;

    await user.click(issueIn(dialog));
    await user.click(
      await within(dialog).findByRole("button", { name: "Prossimo numero libero: 5" }),
    );

    expect(numberField()).toHaveValue("5");
    expect(numberingField()).toHaveValue("2");
    expect(dialog).toHaveTextContent("/ E / 2026");
  });

  it("asks to choose again when the numbering is gone", async () => {
    const user = userEvent.setup();
    const dialog = await openProposed(user);
    await user.selectOptions(numberingField(), "2");
    refuse([{ location: "body.numbering_id", code: "invalid" }]);
    server.gone = [2];

    await user.click(issueIn(dialog));

    await waitFor(() => {
      expect(listReads()).toHaveLength(2);
    });
    await act(pause);
    expect(numberingField()).toHaveAccessibleDescription(
      "Questa numerazione non è più disponibile: scegline un'altra.",
    );
    expect(numberingField()).toHaveValue("");
    expect(numberField()).toHaveValue("");
    expect(within(dialog).queryByRole("alert")).not.toBeInTheDocument();
    server.write = null;
    server.issued = [];
    await user.click(issueIn(dialog));
    expect(numberField()).toHaveAccessibleDescription("Campo obbligatorio.");
    await user.type(numberField(), "4");
    await user.click(issueIn(dialog));
    expect(numberingField()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(server.issued).toEqual([]);

    await user.selectOptions(numberingField(), "3");

    expect(numberingField()).not.toHaveAccessibleDescription();
    expect(numberField()).toHaveValue("1");
    await user.click(issueIn(dialog));
    await screen.findByRole("heading", { name: "Fattura 1/bis/2026" });
  });

  it("issues nothing while the numberings load", async () => {
    const user = userEvent.setup();
    let release: () => void = () => undefined;
    server.numberingsHeld = new Promise<void>((resolve) => {
      release = resolve;
    });
    await openForm("/invoices/7");
    await user.click(button("Emetti fattura"));
    const dialog = screen.getByRole("dialog");

    expect(numberingField()).toBeDisabled();
    expect(issueIn(dialog)).toBeDisabled();
    await user.type(numberField(), "3{Enter}");
    expect(server.issued).toEqual([]);
    release();

    await waitFor(() => {
      expect(issueIn(dialog)).toBeEnabled();
    });
    expect(numberField()).toHaveValue("3");
  });

  it("compares with the proposal of the chosen numbering", async () => {
    const user = userEvent.setup();
    const dialog = await openProposed(user);
    const warning = /Numero più alto di quello proposto/;
    await retype(user, numberField(), "5");
    expect(within(dialog).queryByText(warning)).not.toBeInTheDocument();

    await user.selectOptions(numberingField(), "2");
    await retype(user, numberField(), "5");

    expect(within(dialog).getByText(warning)).toBeInTheDocument();
  });

  it("keeps the numbering of a refused number when the default changes elsewhere", async () => {
    const user = userEvent.setup();
    const dialog = await openProposed(user);
    refuse([{ location: "body.number", code: "already_used" }]);
    server.next = 13;
    server.defaultNumbering = 2;

    await user.click(issueIn(dialog));

    expect(
      await within(dialog).findByRole("button", { name: "Prossimo numero libero: 13" }),
    ).toBeVisible();
    expect(numberingField()).toHaveValue("1");
    expect(numberField()).toHaveValue("12");
  });

  it("asks before discarding a changed numbering", async () => {
    const user = userEvent.setup();
    await openProposed(user);
    await user.selectOptions(numberingField(), "2");

    await user.keyboard("{Escape}");

    expect(screen.getByRole("dialog", { name: "Modifiche non salvate" })).toBeInTheDocument();
  });
});

describe("invoice draft across a session end", () => {
  const DRAFT = "nofreelunch:draft:/:record:7";

  afterEach(() => {
    vi.unstubAllGlobals();
    window.sessionStorage.clear();
  });

  it("brings back the due date and the lines of a draft", async () => {
    const user = userEvent.setup();
    const reload = vi.fn<() => void>();
    const first = await openForm("/invoices/7");
    await user.type(field("Note"), "Mie note");
    await retype(user, field("Descrizione, riga 1"), "Posa");
    await user.click(button("Aggiungi riga"));
    await user.type(field("Descrizione, riga 2"), "Altro");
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

    await openForm("/invoices/7");

    expect(field("Note")).toHaveValue("Mie note");
    expect(field("Descrizione, riga 1")).toHaveValue("Posa");
    expect(field("Descrizione, riga 2")).toHaveValue("Altro");
    expect(save()).toBeEnabled();
    expect(server.sent).toEqual([]);
  });

  it("drops the edits of an invoice issued meanwhile and says so", async () => {
    server.invoice = issued({ version: 2 });
    window.sessionStorage.setItem(DRAFT, JSON.stringify({ values: {}, version: 1 }));

    testRoutes(routes, "/invoices/7");

    expect(await screen.findByRole("alert")).toHaveTextContent("non è più una bozza");
    expect(window.sessionStorage.getItem(DRAFT)).toBeNull();
  });
});
