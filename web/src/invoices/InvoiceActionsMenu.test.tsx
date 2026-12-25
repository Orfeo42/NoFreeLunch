import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { NEW_INVOICE } from "./invoice";
import type { Invoice, InvoiceSummary } from "./invoice";

const NO_CONTENT = 204;
const NOT_FOUND = 404;
const CONFLICT = 409;
const FAILED = 500;
const GROSS_CENTS = 976;

type Action = Invoice["actions"][number];

const record = (change: Partial<Invoice> = {}): Invoice => ({
  ...NEW_INVOICE,
  id: 7,
  customer_id: 1,
  customer_name: "Alfa",
  date: "2026-03-10",
  due_date: "2026-04-09",
  status: "issued",
  number: 12,
  year: 2026,
  gross_cents: GROSS_CENTS,
  owed_cents: GROSS_CENTS,
  payment_status: "unpaid",
  version: 2,
  actions: ["cancel", "create_credit_note", "record_payment"],
  ...change,
});

const draft = (change: Partial<Invoice> = {}): Invoice =>
  record({
    status: "draft",
    number: null,
    year: null,
    owed_cents: 0,
    payment_status: null,
    actions: ["delete", "edit", "issue"],
    ...change,
  });

const creditNote = (change: Partial<Invoice> = {}): Invoice =>
  record({
    kind: "credit_note",
    number: 13,
    gross_cents: -GROSS_CENTS,
    owed_cents: -GROSS_CENTS,
    payment_status: "credit_left",
    actions: ["cancel", "use_credit"],
    ...change,
  });

const summarize = (invoice: Invoice): InvoiceSummary => ({
  id: invoice.id,
  order_id: invoice.order_id,
  order_number: invoice.order_number,
  order_year: invoice.order_year,
  customer_id: invoice.customer_id,
  customer_name: invoice.customer_name,
  date: invoice.date,
  due_date: invoice.due_date,
  status: invoice.status,
  gross_cents: invoice.gross_cents,
  number: invoice.number,
  number_mark: invoice.number_mark,
  imported: invoice.imported,
  year: invoice.year,
  owed_cents: invoice.owed_cents,
  payment_status: invoice.payment_status,
  kind: invoice.kind,
});

const server = {
  records: [] as Invoice[],
  lists: [] as string[],
  reads: [] as number[],
  sent: [] as { method: string; path: string; body: unknown }[],
  write: null as (() => Response) | null,
  readFails: null as number | null,
  shown: {} as Partial<InvoiceSummary>,
};

const problem = (status: number, code: string): Response =>
  Response.json({ title: "x", status, code, errors: null }, { status });

const change = (id: number, next: Partial<Invoice>): Response => {
  server.records = server.records.map((item) =>
    item.id === id ? { ...item, ...next, version: item.version + 1 } : item,
  );
  return Response.json(server.records.find((item) => item.id === id));
};

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  const path = url.pathname.replace("/api/v1/", "");
  if (request.method !== "GET") {
    const text = await request.text();
    server.sent.push({
      method: request.method,
      path,
      body: text === "" ? null : (JSON.parse(text) as unknown),
    });
    if (server.write !== null) {
      return server.write();
    }
    const id = Number(path.split("/")[1]);
    if (request.method === "DELETE") {
      server.records = server.records.filter((item) => item.id !== id);
      return new Response(null, { status: NO_CONTENT });
    }
    if (path.endsWith("/issue")) {
      return change(id, {
        status: "issued",
        number: 12,
        year: 2026,
        owed_cents: GROSS_CENTS,
        actions: ["cancel", "create_credit_note", "record_payment"],
      });
    }
    if (path.endsWith("/cancel")) {
      return change(id, { status: "cancelled", payment_status: null, actions: [] });
    }
    if (path.endsWith("/payments")) {
      return change(id, { owed_cents: 0, payment_status: "paid", actions: [] });
    }
    return change(id, { owed_cents: 0, payment_status: "paid", actions: ["cancel"] });
  }
  if (path === "invoices") {
    server.lists.push(url.search);
    const status = url.searchParams.get("status");
    const items = server.records
      .filter((item) => status === null || item.status === status)
      .filter((item) => item.kind === (url.searchParams.get("kind") ?? item.kind))
      .map((item) => ({ ...summarize(item), ...server.shown }));
    return Response.json({ items, total: items.length, gross_cents: 0, owed_cents: 0 });
  }
  const id = /^invoices\/(\d+)$/.exec(path)?.[1];
  if (id !== undefined) {
    server.reads.push(Number(id));
    if (server.readFails !== null) {
      return problem(
        server.readFails,
        server.readFails === NOT_FOUND ? "not_found" : "internal_error",
      );
    }
    return Response.json(server.records.find((item) => item.id === Number(id)));
  }
  if (path.endsWith("/stock-shortages")) {
    return Response.json({ items: [] });
  }
  if (path === "numberings") {
    return Response.json({
      year: 2026,
      items: [
        {
          id: 1,
          mark: "",
          description: "",
          default: true,
          archived: false,
          used: true,
          next_number: 12,
          version: 1,
        },
      ],
    });
  }
  if (path === "customers") {
    return Response.json({ items: [], total: 0 });
  }
  return Response.json({ version: "1.2.3" });
};

beforeEach(async () => {
  await i18n.changeLanguage("it");
  server.records = [record()];
  server.lists = [];
  server.reads = [];
  server.sent = [];
  server.write = null;
  server.readFails = null;
  server.shown = {};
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

const NAME = "Azioni per la fattura 12/2026";

const trigger = (name = NAME): HTMLElement => screen.getByRole("button", { name });

const openList = async (path = "/invoices"): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, path);
  await screen.findByRole("table");
  await screen.findByText("Alfa");
  return result;
};

const openMenu = async (user: UserEvent, name = NAME): Promise<HTMLElement> => {
  await user.click(trigger(name));
  const menu = await screen.findByRole("menu");
  await waitFor(() => {
    expect(
      within(menu).queryByRole("menuitem", { name: "Caricamento in corso" }),
    ).not.toBeInTheDocument();
  });
  return menu;
};

const choose = async (user: UserEvent, item: string, name = NAME): Promise<HTMLElement> => {
  const menu = await openMenu(user, name);
  await user.click(within(menu).getByRole("menuitem", { name: item }));
  return screen.findByRole("dialog");
};

const items = (menu: HTMLElement): (string | null)[] =>
  within(menu)
    .getAllByRole("menuitem")
    .map((item) => item.getAttribute("aria-label") ?? item.textContent);

const announced = async (message: string): Promise<void> => {
  expect(await screen.findByText(message)).toBeInTheDocument();
};

describe("menu of an invoice", () => {
  it.each<[string, Invoice, string, string[]]>([
    [
      "a draft",
      draft(),
      "Azioni per la bozza di fattura di Alfa",
      ["Modifica bozza", "Emetti fattura", "Elimina bozza"],
    ],
    [
      "an unpaid invoice",
      record(),
      NAME,
      ["Apri", "Registra pagamento", "Crea nota di credito", "Annulla fattura"],
    ],
    [
      "a paid invoice",
      record({ actions: ["create_credit_note"] }),
      NAME,
      ["Apri", "Crea nota di credito"],
    ],
    ["a cancelled invoice", record({ status: "cancelled", actions: [] }), NAME, ["Apri"]],
    [
      "a draft credit note",
      creditNote({
        status: "draft",
        number: null,
        year: null,
        actions: ["delete", "edit", "issue"],
      }),
      "Azioni per la bozza di nota di credito di Alfa",
      ["Modifica bozza", "Emetti nota di credito", "Elimina bozza"],
    ],
    [
      "a draft credit note of a cancelled invoice",
      creditNote({ status: "draft", number: null, year: null, actions: ["delete"] }),
      "Azioni per la bozza di nota di credito di Alfa",
      ["Apri", "Elimina bozza"],
    ],
    [
      "a credit note with credit left",
      creditNote(),
      "Azioni per la nota di credito 13/2026",
      ["Apri", "Usa il credito", "Annulla nota di credito"],
    ],
    [
      "a used credit note",
      creditNote({ actions: [] }),
      "Azioni per la nota di credito 13/2026",
      ["Apri"],
    ],
    [
      "a cancelled credit note",
      creditNote({ status: "cancelled", actions: [] }),
      "Azioni per la nota di credito 13/2026",
      ["Apri"],
    ],
  ])("offers for %s what the server allows", async (_name, invoice, name, expected) => {
    const user = userEvent.setup();
    server.records = [invoice];
    await openList();
    expect(server.reads).toEqual([]);

    const menu = await openMenu(user, name);

    expect(items(menu)).toEqual(expected);
    expect(server.reads).toEqual([7]);
  });

  it("links to the document and to a new credit note", async () => {
    const user = userEvent.setup();
    await openList();

    const menu = await openMenu(user);

    expect(within(menu).getByRole("menuitem", { name: "Apri" })).toHaveAttribute(
      "href",
      "/invoices/7",
    );
    expect(within(menu).getByRole("menuitem", { name: "Crea nota di credito" })).toHaveAttribute(
      "href",
      "/invoices/new?credit=7",
    );
  });

  it.each<[Invoice["cancel_block"] & string, string, Action[]]>([
    ["payments", "Prima storna i pagamenti per annullare la fattura.", []],
    ["credits", "Prima storna pagamenti e crediti usati per annullare la fattura.", []],
    ["credit_notes", "La fattura ha una nota di credito emessa: non si può annullare.", []],
    [
      "credit_used",
      "Il credito è stato usato o rimborsato: prima storna gli usi per annullare la nota di credito.",
      [],
    ],
  ])("keeps cancelling visible but blocked by %s", async (block, reason, actions) => {
    const user = userEvent.setup();
    server.records = [record({ cancel_block: block, actions })];
    await openList();
    const menu = await openMenu(user);

    const item = within(menu).getByRole("menuitem", { name: "Annulla fattura" });
    expect(item).toHaveAttribute("aria-disabled", "true");
    expect(item).toHaveAccessibleDescription(reason);

    await user.click(item);

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(screen.getByRole("menu")).toBeInTheDocument();
  });

  it("is reached and left with the keyboard, the blocked item included", async () => {
    const user = userEvent.setup();
    server.records = [record({ cancel_block: "payments", actions: [] })];
    await openList();
    trigger().focus();

    await user.keyboard("{Enter}");
    const menu = await screen.findByRole("menu");
    await within(menu).findByRole("menuitem", { name: "Apri" });
    await waitFor(() => {
      expect(menu).toHaveFocus();
    });
    await user.keyboard("{ArrowDown}");
    expect(within(menu).getByRole("menuitem", { name: "Apri" })).toHaveFocus();
    await user.keyboard("{ArrowDown}");
    expect(within(menu).getByRole("menuitem", { name: "Annulla fattura" })).toHaveFocus();
    await user.keyboard("{Enter}{Escape}");

    await waitFor(() => {
      expect(trigger()).toHaveFocus();
    });
    expect(screen.queryByRole("menu")).not.toBeInTheDocument();
  });

  it("names its button in English", async () => {
    await openList();

    await act(() => i18n.changeLanguage("en"));

    expect(trigger("Actions for invoice 12/2026")).toBeInTheDocument();
  });

  it("shows a failed read and retries", async () => {
    const user = userEvent.setup();
    server.readFails = FAILED;
    await openList();
    const menu = await openMenu(user);
    expect(await within(menu).findByRole("alert")).toBeInTheDocument();

    server.readFails = null;
    await user.click(within(menu).getByRole("menuitem", { name: "Riprova" }));

    expect(await within(menu).findByRole("menuitem", { name: "Apri" })).toBeInTheDocument();
  });

  it.each<[string, Invoice, Partial<InvoiceSummary>, string, string[]]>([
    [
      "issued since",
      record({ actions: ["cancel"] }),
      { status: "draft", payment_status: null },
      NAME,
      ["Apri", "Annulla fattura"],
    ],
    [
      "paid since",
      record({ payment_status: "paid", actions: ["create_credit_note"] }),
      { payment_status: "unpaid" },
      NAME,
      ["Apri", "Crea nota di credito"],
    ],
  ])("shows the items of a document %s and reads the list again", async (...args) => {
    const [, invoice, shown, name, expected] = args;
    const user = userEvent.setup();
    server.records = [invoice];
    server.shown = shown;
    await openList();
    const reads = server.lists.length;

    const menu = await openMenu(user, name);

    expect(items(menu)).toEqual(expected);
    expect(server.lists).toHaveLength(reads);
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(server.lists.length).toBeGreaterThan(reads);
    });
  });

  it("says that the document no longer exists and refreshes the list", async () => {
    const user = userEvent.setup();
    await openList();
    server.readFails = NOT_FOUND;
    server.records = [record({ id: 8, number: 14 })];
    const menu = await openMenu(user);
    expect(await within(menu).findByRole("alert")).toHaveTextContent("La fattura non esiste più.");

    await user.keyboard("{Escape}");

    expect(
      await screen.findByRole("button", { name: "Azioni per la fattura 14/2026" }),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(document.body).not.toHaveFocus();
    });
  });
});

describe("actions from the list", () => {
  it("issues a draft that then leaves the filtered list", async () => {
    const user = userEvent.setup();
    server.records = [draft()];
    const { router } = await openList("/invoices?status=draft&search=Al");
    const dialog = await choose(user, "Emetti fattura", "Azioni per la bozza di fattura di Alfa");
    const submit = within(dialog).getByRole("button", { name: "Emetti fattura" });
    await waitFor(() => {
      expect(submit).toBeEnabled();
    });

    await user.click(submit);

    await announced("Fattura 12/2026 emessa.");
    expect(server.sent).toEqual([
      {
        method: "POST",
        path: "invoices/7/issue",
        body: { number: 12, numbering_id: 1, version: 2 },
      },
    ]);
    await waitFor(() => {
      expect(screen.queryByRole("table")).not.toBeInTheDocument();
    });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(router.state.location.search).toBe("?status=draft&search=Al");
    await waitFor(() => {
      expect(screen.getByRole("main")).toHaveFocus();
    });
  });

  it("records a payment, refreshes the list and comes back to the button", async () => {
    const user = userEvent.setup();
    const { router } = await openList("/invoices?search=Al");
    const dialog = await choose(user, "Registra pagamento");
    const reads = server.lists.length;

    await user.click(within(dialog).getByRole("button", { name: "Registra" }));

    await announced("Pagamento registrato.");
    expect(server.sent[0]?.path).toBe("invoices/7/payments");
    await waitFor(() => {
      expect(server.lists.length).toBeGreaterThan(reads);
    });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/invoices");
    expect(router.state.location.search).toBe("?search=Al");
    expect(trigger()).toHaveFocus();
  });

  it("uses a credit", async () => {
    const user = userEvent.setup();
    server.records = [creditNote()];
    await openList();
    const dialog = await choose(user, "Usa il credito", "Azioni per la nota di credito 13/2026");
    const submit = within(dialog).getByRole("button", { name: "Conferma" });
    await waitFor(() => {
      expect(submit).toBeEnabled();
    });

    await user.click(submit);

    await announced("Credito usato.");
    expect(server.sent[0]?.path).toBe("invoices/7/credit-uses");
  });

  it("cancels with a reason", async () => {
    const user = userEvent.setup();
    await openList();
    const dialog = await choose(user, "Annulla fattura");

    await user.type(within(dialog).getByRole("textbox", { name: "Motivo" }), "Errore");
    await user.click(within(dialog).getByRole("button", { name: "Annulla fattura" }));

    await announced("Fattura 12/2026 annullata.");
    expect(server.sent).toEqual([
      { method: "POST", path: "invoices/7/cancel", body: { reason: "Errore", version: 2 } },
    ]);
    expect(await screen.findAllByText("Annullata")).not.toHaveLength(0);
    expect(trigger()).toHaveFocus();
  });

  it.each([
    ["free", null, "La bozza non si può recuperare."],
    [
      "from an order",
      4,
      "Le quantità tornano disponibili sull'ordine. La bozza non si può recuperare.",
    ],
  ])("deletes a draft %s after asking", async (_name, orderId, message) => {
    const user = userEvent.setup();
    server.records = [draft({ order_id: orderId }), record({ id: 8, number: 14 })];
    testRoutes(routes, "/invoices");
    await screen.findByRole("table");
    await screen.findAllByText("Alfa");
    const name = "Azioni per la bozza di fattura di Alfa";
    const dialog = await choose(user, "Elimina bozza", name);
    expect(dialog).toHaveTextContent(message);

    await user.click(within(dialog).getByRole("button", { name: "Elimina bozza" }));

    await announced("Bozza eliminata.");
    expect(server.sent).toEqual([{ method: "DELETE", path: "invoices/7", body: null }]);
    await waitFor(() => {
      expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
    });
    await waitFor(() => {
      expect(trigger("Azioni per la fattura 14/2026")).toHaveFocus();
    });
  });

  it("shows why a draft could not be deleted and refreshes the list", async () => {
    const user = userEvent.setup();
    server.records = [draft()];
    server.write = () => problem(CONFLICT, "invoice_not_draft");
    await openList();
    const dialog = await choose(user, "Elimina bozza", "Azioni per la bozza di fattura di Alfa");
    const reads = server.lists.length;

    await user.click(within(dialog).getByRole("button", { name: "Elimina bozza" }));

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      i18n.t("errors.invoice_not_draft"),
    );
    await waitFor(() => {
      expect(server.lists.length).toBeGreaterThan(reads);
    });
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("keeps the dialog after a refusal, as the page does", async () => {
    const user = userEvent.setup();
    server.write = () => problem(CONFLICT, "invoice_not_issued");
    await openList();
    const dialog = await choose(user, "Annulla fattura");

    await user.type(within(dialog).getByRole("textbox", { name: "Motivo" }), "Errore");
    await user.click(within(dialog).getByRole("button", { name: "Annulla fattura" }));

    expect(await within(dialog).findByRole("alert")).toHaveTextContent("non è emessa");
    await user.click(within(dialog).getByRole("button", { name: "Ricarica" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(trigger()).toHaveFocus();
  });

  it("never opens the row from the menu or a dialog", async () => {
    const user = userEvent.setup();
    const { router } = await openList();
    const menu = await openMenu(user);
    await user.click(menu);
    await user.click(within(menu).getByRole("menuitem", { name: "Registra pagamento" }));
    const dialog = await screen.findByRole("dialog");

    await user.click(within(dialog).getByRole("textbox", { name: "Nota" }));
    await user.keyboard("x{Escape}");
    await user.click(screen.getByRole("button", { name: "Resta" }));
    await user.click(within(dialog).getByRole("button", { name: "Annulla" }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(router.state.location.pathname).toBe("/invoices");
    expect(trigger()).toHaveFocus();
    expect(server.sent).toEqual([]);
  });
});
