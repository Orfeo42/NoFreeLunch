import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { NEW_CUSTOMER } from "../customers/customer";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { today } from "../ui/today";
import { NEW_INVOICE } from "./invoice";
import type { Invoice, InvoiceSummary } from "./invoice";

type CreditUse = components["schemas"]["CreditUse"];
type InvoiceLine = components["schemas"]["InvoiceLine"];
type CreditableLine = components["schemas"]["CreditableLine"];

const CREATED = 201;
const CONFLICT = 409;
const UNPROCESSABLE = 422;

const RATE = {
  id: 1,
  percentage: "22",
  description: "Ordinaria",
  exemption_reason: "",
  archived: false,
  version: 1,
  default: true,
};

const line = (id: number, change: Partial<InvoiceLine> = {}): InvoiceLine => ({
  id,
  order_line_id: null,
  credited_line_id: null,
  returned: false,
  product_id: 5,
  product_code: "V-001",
  description: `Voce ${String(id)}`,
  quantity: "4",
  unit: "pz",
  net_unit_price: "2.00",
  vat_rate: RATE,
  net_cents: 800,
  ...change,
});

const issuedInvoice = (change: Partial<Invoice> = {}): Invoice => ({
  ...NEW_INVOICE,
  id: 7,
  customer_id: 1,
  customer_name: "Alfa",
  date: "2026-03-10",
  due_date: "2026-04-09",
  status: "issued",
  number: 12,
  year: 2026,
  issued_at: "2026-03-10T10:00:00Z",
  lines: [line(1), line(2, { product_id: null, product_code: "", description: "Posa" })],
  totals: { net_cents: 1600, vat_cents: 352, gross_cents: 1952, vat_summary: [] },
  gross_cents: 1952,
  owed_cents: 1952,
  payment_status: "unpaid",
  version: 2,
  actions: ["cancel", "create_credit_note", "record_payment"],
  ...change,
});

const creditUse = (change: Partial<CreditUse> = {}): CreditUse => ({
  id: 3,
  credit_note_id: 9,
  credit_note_number: 13,
  credit_note_number_mark: "",
  credit_note_year: 2026,
  invoice_id: 7,
  invoice_number: 12,
  invoice_number_mark: "",
  invoice_year: 2026,
  date: "2026-03-20",
  amount_cents: 500,
  method: null,
  note: "",
  recorded_at: "2026-03-20T10:00:00Z",
  reversed_at: null,
  ...change,
});

const creditNote = (change: Partial<Invoice> = {}): Invoice => ({
  ...issuedInvoice(),
  id: 9,
  kind: "credit_note",
  actions: ["cancel", "use_credit"],
  number: 13,
  credited_invoice: { id: 7, number: 12, number_mark: "", year: 2026, date: "2026-03-10" },
  lines: [line(11, { credited_line_id: 1, returned: true })],
  totals: { net_cents: 800, vat_cents: 176, gross_cents: 976, vat_summary: [] },
  gross_cents: -976,
  owed_cents: -476,
  credited_cents: 500,
  payment_status: "credit_left",
  credit_uses: [creditUse()],
  ...change,
});

const owedSummary = (id: number, owed: number): InvoiceSummary => ({
  id,
  kind: "invoice",
  order_id: null,
  order_number: null,
  order_year: null,
  customer_id: 1,
  customer_name: "Alfa",
  date: "2026-03-10",
  due_date: "2026-04-09",
  status: "issued",
  gross_cents: 1952,
  number: id,
  number_mark: "",
  imported: false,
  year: 2026,
  owed_cents: owed,
  payment_status: "unpaid",
});

const creditableLine = (
  id: number,
  remaining: number,
  change: Partial<CreditableLine> = {},
): CreditableLine => ({
  invoice_line_id: id,
  returnable_quantity: "3",
  remaining_net_cents: remaining,
  proposal: remaining === 0 ? null : { quantity: "4", net_unit_price: "2.00" },
  ...change,
});

const server = {
  creditable: { remaining_cents: 0, lines: [] as CreditableLine[] },
  records: {} as Record<number, Invoice>,
  summaries: [] as InvoiceSummary[],
  credit: 0,
  defaultNumbering: 1,
  queries: [] as string[],
  reads: [] as string[],
  sent: [] as { path: string; body: unknown }[],
  write: null as (() => Response) | null,
};

const problem = (status: number, code: string, errors: unknown = null): Response =>
  Response.json({ title: "x", status, code, errors }, { status });

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  const path = url.pathname.replace("/api/v1/", "");
  if (request.method === "GET") {
    server.reads.push(path);
  } else if (path !== "document-totals") {
    const text = await request.text();
    server.sent.push({ path, body: text === "" ? null : (JSON.parse(text) as unknown) });
    if (server.write !== null) {
      return server.write();
    }
    if (path === "invoices") {
      server.records[20] = creditNote({
        id: 20,
        status: "draft",
        actions: ["delete", "edit", "issue"],
        number: null,
        year: null,
        owed_cents: 0,
        payment_status: null,
        credit_uses: [],
        credited_cents: 0,
      });
      return Response.json(server.records[20], { status: CREATED });
    }
    if (path === "invoices/9/credit-uses") {
      server.records[9] = creditNote({ owed_cents: 0, payment_status: "paid" });
    }
    if (path === "credit-uses/3/reverse") {
      server.records[9] = creditNote({
        credit_uses: [creditUse({ reversed_at: "2026-03-21T10:00:00Z" })],
      });
      server.records[7] = issuedInvoice({
        credit_uses: [creditUse({ reversed_at: "2026-03-21T10:00:00Z" })],
      });
    }
    if (path === "invoices/20/issue") {
      server.records[20] = creditNote({ id: 20 });
      return Response.json(server.records[20]);
    }
    return Response.json(server.records[9]);
  }
  if (path === "invoices") {
    server.queries.push(url.search);
    return Response.json({ items: server.summaries, total: server.summaries.length });
  }
  if (path === "invoices/7/creditable") {
    return Response.json(server.creditable);
  }
  const record = /^invoices\/(\d+)$/.exec(path)?.[1];
  if (record !== undefined) {
    return Response.json(server.records[Number(record)]);
  }
  if (path === "customers/1/balance") {
    return Response.json({
      invoiced_cents: 1952,
      paid_cents: 0,
      owed_cents: 1952,
      overdue_cents: 0,
      credit_cents: server.credit,
    });
  }
  if (path === "customers/1") {
    return Response.json({ ...NEW_CUSTOMER, id: 1, name: "Alfa", version: 1 });
  }
  if (path === "customers") {
    return Response.json({ items: [], total: 0 });
  }
  if (path === "numberings") {
    return Response.json({
      year: 2026,
      items: [
        { id: 1, mark: "", next_number: 14 },
        { id: 2, mark: "E", next_number: 3 },
      ].map((item) => ({
        ...item,
        description: "",
        default: item.id === server.defaultNumbering,
        archived: false,
        used: true,
        version: 1,
      })),
    });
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
  if (path === "orders" || path === "products") {
    return Response.json({ items: [], total: 0 });
  }
  if (path === "payment-terms") {
    return Response.json({ items: [] });
  }
  return Response.json({ version: "1.2.3" });
};

beforeEach(async () => {
  await i18n.changeLanguage("it");
  server.records = { 7: issuedInvoice(), 9: creditNote() };
  server.creditable = {
    remaining_cents: 1952,
    lines: [creditableLine(1, 800), creditableLine(2, 800)],
  };
  server.summaries = [];
  server.credit = 0;
  server.defaultNumbering = 1;
  server.queries = [];
  server.reads = [];
  server.sent = [];
  server.write = null;
  vi.mocked(fetch).mockImplementation((input) => {
    if (!(input instanceof Request)) {
      throw new TypeError("unexpected input");
    }
    return respond(input);
  });
});

const button = (name: string | RegExp): HTMLElement => screen.getByRole("button", { name });
const field = (name: string): HTMLElement => screen.getByRole("textbox", { name });
const region = (name: string): HTMLElement => screen.getByRole("region", { name });

const openPage = async (path: string, heading: string): Promise<void> => {
  testRoutes(routes, path);
  await screen.findByRole("heading", { level: 2, name: heading });
};

const openNewCredit = async (): Promise<void> => {
  testRoutes(routes, "/invoices/new?credit=7");
  await screen.findByRole("form", { name: "Scheda fattura" });
};

describe("credit note from an invoice", () => {
  it("proposes every line with the customer fixed, no due date and what is left", async () => {
    await openNewCredit();

    expect(
      screen.getByRole("heading", { level: 2, name: "Nuova nota di credito" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: "Cliente" })).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/^Scadenza/)).not.toBeInTheDocument();
    expect(screen.getByLabelText(/^Data/)).toHaveValue(today());
    expect(screen.getByRole("link", { name: "Fattura 12/2026" })).toHaveAttribute(
      "href",
      "/invoices/7",
    );
    expect(screen.getByText(/Ancora stornabile: 19,52/)).toBeInTheDocument();
    expect(field("Quantità, riga 1")).toHaveValue("4");
    expect(field("Quantità, riga 2")).toHaveValue("4");
    expect(field("Prodotto, riga 1")).toHaveAttribute("readonly");
    expect(screen.getByText(/ancora da rendere: 3 pz/)).toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: "Merce restituita, riga 1" })).not.toBeChecked();
    expect(
      screen.queryByRole("checkbox", { name: "Merce restituita, riga 2" }),
    ).not.toBeInTheDocument();
    expect(server.reads).not.toContain("proposed-due-date");
  });

  it("refuses to return more than can be returned", async () => {
    const user = userEvent.setup();
    await openNewCredit();

    await user.click(screen.getByRole("checkbox", { name: "Merce restituita, riga 1" }));
    await user.click(button("Salva"));

    expect(field("Quantità, riga 1")).toHaveAccessibleDescription(
      "Più di quanto si può ancora rendere.",
    );
    expect(server.sent).toEqual([]);
  });

  it("leaves a line out, puts it back and saves the draft", async () => {
    const user = userEvent.setup();
    await openNewCredit();

    await user.click(button("Rimuovi riga 2"));
    expect(screen.getByText("Righe della fattura non incluse")).toBeInTheDocument();
    await user.click(button("Aggiungi: Posa"));
    await user.click(screen.getByRole("checkbox", { name: "Merce restituita, riga 1" }));
    await user.clear(field("Quantità, riga 1"));
    await user.type(field("Quantità, riga 1"), "2");
    await user.click(button("Salva"));

    await screen.findByRole("heading", { level: 2, name: "Bozza nota di credito" });
    expect(server.sent[0]?.body).toMatchObject({
      kind: "credit_note",
      credited_invoice_id: 7,
      order_id: null,
      customer_id: 1,
      due_date: null,
      lines: [
        { id: null, credited_line_id: 1, returned: true, quantity: "2" },
        { id: null, credited_line_id: 2, returned: false, quantity: "4" },
      ],
    });
  });

  it("keeps to the lines and VAT rates of the invoice", async () => {
    const user = userEvent.setup();
    await openNewCredit();

    expect(screen.queryByRole("button", { name: "Aggiungi riga" })).not.toBeInTheDocument();
    expect(
      within(screen.getByRole("combobox", { name: "IVA, riga 1" })).getAllByRole("option"),
    ).toHaveLength(1);

    await user.click(button("Rimuovi riga 2"));
    await user.click(button("Rimuovi riga 1"));
    expect(document.activeElement).toHaveAttribute("data-path", "lines");
    await user.click(button("Salva"));

    expect(await screen.findByText("Aggiungi almeno una riga.")).toBeInTheDocument();
    expect(server.sent).toEqual([]);
  });

  it("explains a price above the invoice and a date before it", async () => {
    const user = userEvent.setup();
    server.write = () =>
      problem(UNPROCESSABLE, "validation_failed", [
        { location: "body.lines[0].net_unit_price", code: "out_of_range" },
        { location: "body.date", code: "out_of_range" },
      ]);
    await openNewCredit();

    await user.click(button("Salva"));

    await waitFor(() => {
      expect(field("Prezzo netto, riga 1")).toHaveAccessibleDescription(
        "Più alto del prezzo in fattura.",
      );
    });
    expect(screen.getByLabelText(/^Data/)).toHaveAccessibleDescription(
      "La data non può essere prima di quella della fattura.",
    );
  });

  it("shows a refusal above what is left next to the quantity", async () => {
    const user = userEvent.setup();
    server.write = () =>
      problem(UNPROCESSABLE, "validation_failed", [
        { location: "body.lines[0].quantity", code: "more_than_remaining" },
      ]);
    await openNewCredit();

    await user.click(button("Salva"));

    await waitFor(() => {
      expect(field("Quantità, riga 1")).toHaveAccessibleDescription(
        /^Restano da stornare 8,00.*netti\.$/,
      );
    });
  });
});

describe("credit note without an invoice", () => {
  it("has a free customer, no due date and no order", async () => {
    testRoutes(routes, "/invoices/new?kind=credit_note&customer=1");
    await screen.findByRole("form", { name: "Scheda fattura" });

    expect(
      screen.getByRole("heading", { level: 2, name: "Nuova nota di credito" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Cliente" })).toBeInTheDocument();
    expect(screen.queryByLabelText(/^Scadenza/)).not.toBeInTheDocument();
    expect(
      screen.queryByRole("checkbox", { name: "Merce restituita, riga 1" }),
    ).not.toBeInTheDocument();
  });
});

describe("issuing and cancelling", () => {
  it("issues a credit note without checking the stock", async () => {
    const user = userEvent.setup();
    server.records[20] = creditNote({
      id: 20,
      status: "draft",
      actions: ["delete", "edit", "issue"],
      number: null,
      year: null,
      owed_cents: 0,
      payment_status: null,
      credit_uses: [],
      credited_cents: 0,
    });
    testRoutes(routes, "/invoices/20");
    await screen.findByRole("form", { name: "Scheda fattura" });

    await user.click(button("Emetti nota di credito"));
    const dialog = screen.getByRole("dialog", { name: "Emettere la nota di credito?" });
    expect(dialog).toHaveTextContent("sulla fattura 12/2026");
    expect(dialog).not.toHaveTextContent("giacenza");
    await waitFor(() => {
      expect(within(dialog).getByRole("textbox", { name: "Numero" })).toHaveValue("14");
    });
    await user.click(within(dialog).getByRole("button", { name: "Emetti nota di credito" }));

    await screen.findByRole("heading", { level: 2, name: "Nota di credito 13/2026" });
    expect(server.reads).not.toContain("invoices/20/stock-shortages");
  });

  it("says why the returned goods cannot leave the stock again", async () => {
    const user = userEvent.setup();
    server.write = () =>
      problem(UNPROCESSABLE, "validation_failed", [{ location: "lines", code: "stock_too_low" }]);
    await openPage("/invoices/9", "Nota di credito 13/2026");

    await user.click(button("Annulla nota di credito"));
    const dialog = screen.getByRole("dialog");
    await user.type(within(dialog).getByRole("textbox"), "Errore");
    await user.click(within(dialog).getByRole("button", { name: "Annulla nota di credito" }));

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "La merce restituita non è più tutta a magazzino.",
    );
  });

  it("says what cancelling a credit note does", async () => {
    const user = userEvent.setup();
    await openPage("/invoices/9", "Nota di credito 13/2026");

    await user.click(button("Annulla nota di credito"));

    expect(screen.getByRole("dialog")).toHaveTextContent(
      "torna da incassare sulla fattura 12/2026",
    );
  });

  it("hides cancelling once the credit was used elsewhere", async () => {
    server.records[9] = creditNote({ cancel_block: "credit_used", actions: ["use_credit"] });
    await openPage("/invoices/9", "Nota di credito 13/2026");

    expect(
      screen.queryByRole("button", { name: "Annulla nota di credito" }),
    ).not.toBeInTheDocument();
    expect(screen.getByText(/prima storna gli usi/)).toBeInTheDocument();
  });

  it("cannot cancel an invoice with an issued credit note", async () => {
    server.records[7] = issuedInvoice({
      cancel_block: "credit_notes",
      actions: ["create_credit_note", "record_payment"],
      credit_notes: [
        {
          id: 9,
          number: 13,
          number_mark: "",
          year: 2026,
          date: "2026-03-12",
          status: "issued",
          gross_cents: -976,
        },
      ],
    });
    await openPage("/invoices/7", "Fattura 12/2026");

    expect(screen.queryByRole("button", { name: "Annulla fattura" })).not.toBeInTheDocument();
    expect(
      screen.getByText("La fattura ha una nota di credito emessa: non si può annullare."),
    ).toBeInTheDocument();
    expect(
      within(region("Note di credito")).getByRole("link", { name: "13/2026" }),
    ).toHaveAttribute("href", "/invoices/9");
    expect(screen.getByRole("link", { name: "Crea nota di credito" })).toHaveAttribute(
      "href",
      "/invoices/new?credit=7",
    );
  });
});

describe("page of an issued credit note", () => {
  it("shows the credit, the invoice and the uses", async () => {
    await openPage("/invoices/9", "Nota di credito 13/2026");

    const card = region("Credito");
    expect(card).toHaveTextContent("9,76");
    expect(card).toHaveTextContent("5,00");
    expect(card).toHaveTextContent("4,76");
    expect(card).toHaveTextContent("Credito aperto");
    expect(within(card).getByRole("link", { name: "Fattura 12/2026" })).toHaveAttribute(
      "href",
      "/invoices/7",
    );
    expect(screen.queryByText("Scadenza")).not.toBeInTheDocument();
    expect(screen.getByText("Merce restituita")).toBeInTheDocument();
  });

  it("uses the credit on an owed invoice with the largest amount", async () => {
    const user = userEvent.setup();
    server.summaries = [owedSummary(8, 300), owedSummary(10, 9000)];
    await openPage("/invoices/9", "Nota di credito 13/2026");

    await user.click(button("Usa il credito"));
    const dialog = screen.getByRole("dialog", { name: "Usa il credito" });
    const amount = await within(dialog).findByRole("textbox", { name: "Importo" });
    expect(amount).toHaveValue("3,00");
    await waitFor(() => {
      expect(amount).toHaveFocus();
    });
    await user.selectOptions(within(dialog).getByRole("combobox"), "10");
    expect(amount).toHaveValue("4,76");
    await user.dblClick(within(dialog).getByRole("button", { name: "Conferma" }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(server.sent).toEqual([
      {
        path: "invoices/9/credit-uses",
        body: { invoice_id: 10, date: today(), amount_cents: 476, method: null, note: "" },
      },
    ]);
    expect(within(region("Credito")).getByText("Credito usato")).toBeInTheDocument();
    expect(server.queries).toContain(
      "?customer_id=1&kind=invoice&payment_status=owed&sort=due_date&direction=asc&page_size=100",
    );
  });

  it("pays the credit back when nothing is owed", async () => {
    const user = userEvent.setup();
    await openPage("/invoices/9", "Nota di credito 13/2026");

    await user.click(button("Usa il credito"));
    const dialog = screen.getByRole("dialog", { name: "Usa il credito" });
    expect(await within(dialog).findByRole("textbox", { name: "Importo" })).toHaveValue("4,76");
    expect(within(dialog).getByRole("radio", { name: "Paga una fattura aperta" })).toBeDisabled();
    await user.selectOptions(within(dialog).getByRole("combobox", { name: "Metodo" }), "cash");
    await user.click(within(dialog).getByRole("button", { name: "Conferma" }));

    await waitFor(() => {
      expect(server.sent[0]?.body).toEqual({
        invoice_id: null,
        date: today(),
        amount_cents: 476,
        method: "cash",
        note: "",
      });
    });
  });

  it("keeps the dialog with the refusal next to the amount", async () => {
    const user = userEvent.setup();
    server.write = () =>
      problem(UNPROCESSABLE, "validation_failed", [
        { location: "body.amount_cents", code: "more_than_remaining" },
      ]);
    await openPage("/invoices/9", "Nota di credito 13/2026");

    await user.click(button("Usa il credito"));
    const amount = await screen.findByRole("textbox", { name: "Importo" });
    await user.click(button("Conferma"));

    await waitFor(() => {
      expect(amount).toHaveAccessibleDescription("Più di quanto si può usare.");
    });
  });

  it("offers a reload when the other invoice refuses the credit", async () => {
    const user = userEvent.setup();
    server.write = () => problem(CONFLICT, "not_an_invoice");
    server.summaries = [owedSummary(8, 300)];
    await openPage("/invoices/9", "Nota di credito 13/2026");

    await user.click(button("Usa il credito"));
    await screen.findByRole("textbox", { name: "Importo" });
    await user.click(button("Conferma"));

    expect(
      await screen.findByText("Questa operazione vale solo per le fatture."),
    ).toBeInTheDocument();
    expect(button("Ricarica")).toBeInTheDocument();
  });

  it("reverses a use after confirming", async () => {
    const user = userEvent.setup();
    await openPage("/invoices/9", "Nota di credito 13/2026");

    await user.click(button(/^Storna l'uso del/));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Storna" }));

    expect(await screen.findByText(/^Stornato il/)).toBeInTheDocument();
    expect(server.sent[0]?.path).toBe("credit-uses/3/reverse");
  });
});

describe("invoice with credits", () => {
  it("shows the credited amount and reverses a use", async () => {
    const user = userEvent.setup();
    server.records[7] = issuedInvoice({
      cancel_block: "credits",
      actions: ["create_credit_note", "record_payment"],
      credited_cents: 500,
      credit_uses: [creditUse()],
    });
    await openPage("/invoices/7", "Fattura 12/2026");

    const card = region("Pagamenti");
    expect(card).toHaveTextContent("Stornato con crediti");
    expect(within(card).getByRole("link", { name: "Nota di credito 13/2026" })).toHaveAttribute(
      "href",
      "/invoices/9",
    );
    expect(
      screen.getByText("Prima storna pagamenti e crediti usati per annullare la fattura."),
    ).toBeInTheDocument();

    await user.click(button(/^Storna l'uso del/));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Storna" }));

    expect(await within(region("Pagamenti")).findByText(/^Stornato il/)).toBeInTheDocument();
  });
});

describe("what is left of the invoice", () => {
  const draft = (change: Partial<Invoice> = {}): Invoice =>
    creditNote({
      id: 20,
      status: "draft",
      actions: ["delete", "edit", "issue"],
      number: null,
      year: null,
      owed_cents: 0,
      payment_status: null,
      credit_uses: [],
      credited_cents: 0,
      ...change,
    });

  it("shows the proposal as it is and lists a line without one as left out", async () => {
    server.creditable = {
      remaining_cents: 488,
      lines: [
        creditableLine(1, 500, { proposal: { quantity: "1", net_unit_price: "1.6667" } }),
        creditableLine(2, 0),
      ],
    };
    await openNewCredit();

    expect(field("Quantità, riga 1")).toHaveValue("1");
    expect(field("Prezzo netto, riga 1")).toHaveValue("1,6667");
    expect(screen.queryByRole("textbox", { name: "Quantità, riga 2" })).not.toBeInTheDocument();
    expect(screen.getByText(/ancora stornabile: 5,00.*netti/)).toBeInTheDocument();
    expect(screen.getByText("Righe della fattura non incluse")).toBeInTheDocument();
    expect(screen.getByText("Posa (4 pz)")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Aggiungi: Posa" })).not.toBeInTheDocument();
  });

  it.each([
    ["free goods", 0, "2", "0.00", "2", "0,00"],
    ["whole pieces back after a discount", 8000, "1", "80.00", "1", "80,00"],
    ["goods still out after everything was credited", 0, "3", "0.00", "3", "0,00"],
  ])(
    "proposes %s and saves it unchanged as returned",
    async (_name, remaining, quantity, price, shownQuantity, shownPrice) => {
      const user = userEvent.setup();
      server.creditable = {
        remaining_cents: remaining,
        lines: [
          creditableLine(1, remaining, { proposal: { quantity, net_unit_price: price } }),
          creditableLine(2, 0),
        ],
      };
      await openNewCredit();

      expect(field("Quantità, riga 1")).toHaveValue(shownQuantity);
      expect(field("Prezzo netto, riga 1")).toHaveValue(shownPrice);
      await user.click(screen.getByRole("checkbox", { name: "Merce restituita, riga 1" }));
      await user.click(button("Salva"));

      await screen.findByRole("heading", { level: 2, name: "Bozza nota di credito" });
      expect(server.sent[0]?.body).toMatchObject({
        lines: [{ credited_line_id: 1, quantity, returned: true }],
      });
    },
  );

  it("names what is left when a line is refused", async () => {
    const user = userEvent.setup();
    server.write = () =>
      problem(UNPROCESSABLE, "validation_failed", [
        { location: "body.lines[0].net_unit_price", code: "more_than_remaining" },
      ]);
    server.creditable = {
      remaining_cents: 799,
      lines: [creditableLine(1, 799), creditableLine(2, 0)],
    };
    await openNewCredit();

    await user.click(button("Salva"));

    await waitFor(() => {
      expect(field("Prezzo netto, riga 1")).toHaveAccessibleDescription(
        /^Restano da stornare 7,99.*netti\.$/,
      );
    });
    await user.click(screen.getByRole("checkbox", { name: "Merce restituita, riga 1" }));
    await user.clear(field("Quantità, riga 1"));
    await user.type(field("Quantità, riga 1"), "3");
    expect(field("Prezzo netto, riga 1")).toHaveAccessibleDescription(
      /^Restano da stornare 7,99.*netti e da rendere 3 pz\.$/,
    );
  });

  it("names what is left when the issue is refused", async () => {
    const user = userEvent.setup();
    server.records[20] = draft();
    server.creditable = { remaining_cents: 799, lines: [creditableLine(1, 799)] };
    server.write = () =>
      problem(UNPROCESSABLE, "validation_failed", [
        { location: "lines[0].quantity", code: "more_than_remaining" },
      ]);
    testRoutes(routes, "/invoices/20");
    await screen.findByRole("form", { name: "Scheda fattura" });

    await user.click(button("Emetti nota di credito"));
    const dialog = screen.getByRole("dialog");
    await waitFor(() => {
      expect(within(dialog).getByRole("textbox", { name: "Numero" })).toHaveValue("14");
    });
    await user.click(within(dialog).getByRole("button", { name: "Emetti nota di credito" }));

    expect(
      await within(dialog).findByText(
        /^Riga 1: Restano da stornare 7,99.*netti e da rendere 3 pz\.$/,
      ),
    ).toBeInTheDocument();
  });

  it("shows no form for an invoice with nothing left", async () => {
    server.creditable = {
      remaining_cents: 0,
      lines: [creditableLine(1, 0), creditableLine(2, 0)],
    };
    testRoutes(routes, "/invoices/new?credit=7");

    expect(
      await screen.findByText("Sulla fattura non resta nulla da stornare."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("form")).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Fattura 12/2026" })).toHaveAttribute(
      "href",
      "/invoices/7",
    );
  });

  it("only deletes a draft that the server only lets delete", async () => {
    server.records[20] = draft({ actions: ["delete"] });
    testRoutes(routes, "/invoices/20");

    expect(await screen.findByRole("button", { name: "Elimina bozza" })).toBeInTheDocument();
    expect(screen.queryByRole("form")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Emetti nota di credito" }),
    ).not.toBeInTheDocument();
  });

  it("only deletes a draft whose invoice was cancelled", async () => {
    const user = userEvent.setup();
    server.records[7] = issuedInvoice({ status: "cancelled", actions: [] });
    server.records[20] = draft({ actions: ["delete"] });
    server.creditable = {
      remaining_cents: 0,
      lines: [creditableLine(1, 0), creditableLine(2, 0)],
    };
    const { router } = testRoutes(routes, "/invoices/20");

    expect(
      await screen.findByText("La fattura è stata annullata: questa bozza non si può emettere."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("form")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Salva" })).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Emetti nota di credito" }),
    ).not.toBeInTheDocument();
    await user.click(button("Elimina bozza"));
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Elimina bozza" }),
    );

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/invoices/7");
    });
    expect(server.sent[0]?.path).toBe("invoices/20");
  });

  it("shows the totals of the server until the draft is changed", async () => {
    const user = userEvent.setup();
    server.records[20] = draft({
      totals: { net_cents: 1003, vat_cents: 220, gross_cents: 1223, vat_summary: [] },
    });
    testRoutes(routes, "/invoices/20");
    await screen.findByRole("form", { name: "Scheda fattura" });
    const totals = region("Totali");

    expect(totals).toHaveTextContent("12,23");
    await user.type(field("Note"), "Sconto");

    await waitFor(() => {
      expect(totals).toHaveTextContent("1,22");
    });
    expect(totals).not.toHaveTextContent("12,23");
  });

  it("offers no credit note when nothing can be credited", async () => {
    server.records[7] = issuedInvoice({ actions: ["cancel", "record_payment"] });
    await openPage("/invoices/7", "Fattura 12/2026");

    expect(screen.queryByRole("link", { name: "Crea nota di credito" })).not.toBeInTheDocument();
  });

  it("says that a credit cannot be used before the date of its note", async () => {
    const user = userEvent.setup();
    server.write = () =>
      problem(UNPROCESSABLE, "validation_failed", [
        { location: "body.date", code: "out_of_range" },
      ]);
    await openPage("/invoices/9", "Nota di credito 13/2026");

    await user.click(button("Usa il credito"));
    await screen.findByRole("textbox", { name: "Importo" });
    await user.click(button("Conferma"));

    await waitFor(() => {
      expect(
        within(screen.getByRole("dialog")).getByLabelText(/^Data/),
      ).toHaveAccessibleDescription(
        "La data non può essere prima di quella della nota di credito.",
      );
    });
  });
});

describe("list and customer", () => {
  it("marks credit notes, filters by kind and offers a new one", async () => {
    const user = userEvent.setup();
    server.summaries = [
      {
        ...owedSummary(13, -476),
        kind: "credit_note",
        gross_cents: -976,
        payment_status: "credit_left",
      },
    ];
    testRoutes(routes, "/invoices");
    const table = await screen.findByRole("table");

    expect((await within(table).findAllByText("Nota di credito")).length).toBeGreaterThan(0);
    expect(table).toHaveTextContent("-9,76");
    expect(table).not.toHaveTextContent("09/04/2026");
    expect(within(table).getAllByText("Credito aperto").length).toBeGreaterThan(0);
    expect(screen.getByRole("link", { name: "Nuova nota di credito" })).toHaveAttribute(
      "href",
      "/invoices/new?kind=credit_note",
    );
    await user.selectOptions(screen.getByRole("combobox", { name: "Tipo" }), "credit_note");

    await waitFor(() => {
      expect(server.queries.at(-1)).toContain("kind=credit_note");
    });
  });

  it("shows the available credit of a customer with a link to it", async () => {
    server.credit = 476;
    testRoutes(routes, "/customers/1");

    const card = await screen.findByRole("region", { name: "Saldo" });

    expect(await within(card).findByText("Credito disponibile")).toBeInTheDocument();
    expect(
      within(card).getByRole("link", { name: "Vedi le note di credito aperte" }),
    ).toHaveAttribute(
      "href",
      "/invoices?customer_id=1&kind=credit_note&payment_status=credit_left",
    );
    expect(screen.getByRole("link", { name: "Nuova nota di credito" })).toHaveAttribute(
      "href",
      "/invoices/new?kind=credit_note&customer=1",
    );
  });
});

describe("imported documents and marked numbers", () => {
  it("shows the marks of the invoice and of the uses on a credit note", async () => {
    server.records[9] = creditNote({
      number_mark: "E",
      credited_invoice: {
        id: 7,
        number: 12,
        number_mark: "bis",
        year: 2026,
        date: "2026-03-10",
      },
      credit_uses: [creditUse({ invoice_number_mark: "bis" })],
    });

    await openPage("/invoices/9", "Nota di credito 13/E/2026");

    expect(screen.getAllByRole("link", { name: "Fattura 12/bis/2026" })).toHaveLength(2);
  });

  it("shows the marks of the credit notes and of the uses on an invoice", async () => {
    server.records[7] = issuedInvoice({
      number_mark: "bis",
      credit_notes: [
        {
          id: 9,
          number: 13,
          number_mark: "E",
          year: 2026,
          date: "2026-03-12",
          status: "issued",
          gross_cents: -976,
        },
      ],
      credit_uses: [creditUse({ credit_note_number_mark: "E" })],
    });

    await openPage("/invoices/7", "Fattura 12/bis/2026");

    expect(
      within(region("Note di credito")).getByRole("link", { name: "13/E/2026" }),
    ).toHaveAttribute("href", "/invoices/9");
    expect(screen.getByRole("link", { name: "Nota di credito 13/E/2026" })).toHaveAttribute(
      "href",
      "/invoices/9",
    );
  });

  it("shows an imported credit note with its total only", async () => {
    server.records[9] = creditNote({
      imported: true,
      credited_invoice: null,
      lines: [],
      due_date: null,
      totals: null,
      gross_cents: -976,
    });

    await openPage("/invoices/9", "Nota di credito 13/2026");

    expect(screen.getByText("Importata dal foglio Excel")).toBeInTheDocument();
    expect(region("Totale")).toHaveTextContent("9,76");
    expect(region("Totale")).not.toHaveTextContent("-9,76");
    expect(region("Credito")).toHaveTextContent("9,76");
    expect(region("Credito")).not.toHaveTextContent("-9,76");
    expect(screen.queryByRole("region", { name: "Righe" })).not.toBeInTheDocument();
    expect(button("Usa il credito")).toBeInTheDocument();
  });

  it("offers an invoice without a due date for the credit", async () => {
    const user = userEvent.setup();
    server.summaries = [
      { ...owedSummary(8, 300), number_mark: "E", imported: true, due_date: null },
      owedSummary(10, 900),
    ];
    await openPage("/invoices/9", "Nota di credito 13/2026");

    await user.click(button("Usa il credito"));

    const select = await screen.findByRole("combobox", { name: "Fattura da pagare" });
    const [undated, dated] = within(select).getAllByRole("option");
    expect(undated).toHaveTextContent(/^8\/E\/2026 · 3,00\s€$/);
    expect(dated).toHaveTextContent(/^10\/2026 · 9,00\s€ · 09\/04\/2026$/);
  });
});

describe("numbering of a credit note", () => {
  it("issues with the chosen numbering", async () => {
    const user = userEvent.setup();
    server.records[20] = creditNote({
      id: 20,
      status: "draft",
      actions: ["delete", "edit", "issue"],
      number: null,
      year: null,
    });
    testRoutes(routes, "/invoices/20");
    await screen.findByRole("form", { name: "Scheda fattura" });
    await user.click(button("Emetti nota di credito"));
    const dialog = screen.getByRole("dialog", { name: "Emettere la nota di credito?" });
    await waitFor(() => {
      expect(within(dialog).getByRole("textbox", { name: "Numero" })).toHaveValue("14");
    });

    await user.selectOptions(within(dialog).getByRole("combobox", { name: "Numerazione" }), "2");
    await user.click(within(dialog).getByRole("button", { name: "Emetti nota di credito" }));

    await waitFor(() => {
      expect(server.sent).toEqual([
        { path: "invoices/20/issue", body: { number: 3, numbering_id: 2, version: 2 } },
      ]);
    });
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  });
});

describe("default numbering of a credit note", () => {
  it("preselects a default that is not the normal one", async () => {
    const user = userEvent.setup();
    server.defaultNumbering = 2;
    server.records[20] = creditNote({
      id: 20,
      status: "draft",
      actions: ["delete", "edit", "issue"],
      number: null,
      year: null,
    });
    testRoutes(routes, "/invoices/20");
    await screen.findByRole("form", { name: "Scheda fattura" });

    await user.click(button("Emetti nota di credito"));
    const dialog = screen.getByRole("dialog", { name: "Emettere la nota di credito?" });

    await waitFor(() => {
      expect(within(dialog).getByRole("textbox", { name: "Numero" })).toHaveValue("3");
    });
    expect(within(dialog).getByRole("combobox", { name: "Numerazione" })).toHaveValue("2");
  });
});
