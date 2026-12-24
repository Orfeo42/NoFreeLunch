import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { today } from "../ui/today";
import type { CashReceipt } from "./cashReceipt";

type CashReceiptInput = components["schemas"]["CashReceiptInput"];
type VatRate = components["schemas"]["VatRate"];

const UNPROCESSABLE = 422;
const CONFLICT = 409;
const SERVER_ERROR = 500;

const RATE: VatRate = {
  id: 3,
  percentage: "22",
  description: "Ordinaria",
  exemption_reason: "",
  archived: false,
  version: 1,
};

const receipt = (id: number, change: Partial<CashReceipt> = {}): CashReceipt => ({
  id,
  date: "2026-03-20",
  gross_cents: 12200,
  vat_cents: null,
  net_cents: null,
  vat_rate: null,
  method: "cash",
  note: "Banco",
  recorded_at: "2026-03-20T10:00:00Z",
  cancelled_at: null,
  cancel_reason: "",
  ...change,
});

const cancelledReceipt = (id: number): CashReceipt =>
  receipt(id, { cancelled_at: "2026-03-21T10:00:00Z", cancel_reason: "Errore" });

const server = {
  receipts: [] as CashReceipt[],
  sum: 0,
  queries: [] as string[],
  rateQueries: [] as string[],
  rates: [] as VatRate[],
  reads: [] as string[],
  record: null as (() => Response) | null,
  sent: [] as { path: string; body: unknown }[],
  write: null as (() => Response) | null,
};

const problem = (status: number, code: string, errors: unknown = null): Response =>
  Response.json({ title: "x", status, code, errors }, { status });

const refuse = (location: string, code: string): void => {
  server.write = () => problem(UNPROCESSABLE, "validation_failed", [{ location, code }]);
};

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  const path = url.pathname.replace("/api/v1/", "");
  if (request.method === "POST") {
    const body: unknown = await request.json();
    server.sent.push({ path, body });
    if (server.write !== null) {
      return server.write();
    }
    if (path === "cash-receipts") {
      const input = body as CashReceiptInput;
      const added = receipt(server.receipts.length + 1, {
        date: input.date,
        gross_cents: input.gross_cents,
        method: input.method,
        note: input.note,
      });
      server.receipts = [...server.receipts, added];
      server.sum += added.gross_cents;
      return Response.json(added, { status: 201 });
    }
    const found = server.receipts[0];
    const changed = { ...cancelledReceipt(found?.id ?? 1), cancel_reason: "Doppio" };
    server.receipts = [changed];
    server.sum = 0;
    return Response.json(changed);
  }
  if (path === "cash-receipts") {
    server.queries.push(url.search);
    const status = url.searchParams.get("status");
    const items = server.receipts.filter(
      (item) => status === null || (item.cancelled_at !== null) === (status === "cancelled"),
    );
    return Response.json({ items, total: items.length, gross_cents: server.sum });
  }
  if (path === "vat-rates") {
    server.rateQueries.push(url.search);
    return Response.json({ items: server.rates });
  }
  if (path.startsWith("cash-receipts/")) {
    server.reads.push(path);
    return server.record?.() ?? Response.json(server.receipts[0]);
  }
  if (path === "invoices") {
    return Response.json({ items: [], total: 0 });
  }
  return Response.json({ version: "1.2.3" });
};

beforeEach(() => {
  server.receipts = [];
  server.sum = 0;
  server.queries = [];
  server.rateQueries = [];
  server.rates = [RATE];
  server.reads = [];
  server.record = null;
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
const amount = (): HTMLElement => screen.getByRole("textbox", { name: "Importo IVA inclusa" });
const reason = (): HTMLElement => screen.getByRole("textbox", { name: "Motivo" });
const closeAction = (dialog: HTMLElement): HTMLElement =>
  within(dialog).getAllByRole("button", { name: "Chiudi" }).at(-1) ?? dialog;
const noDialog = async (): Promise<void> => {
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
};

const openPage = async (path = "/cash-receipts"): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, path);
  await screen.findByRole("heading", { name: "Incassi senza fattura" });
  return result;
};

const openRecord = async (user: UserEvent): Promise<HTMLElement> => {
  await screen.findByText("Nessun incasso");
  const [first] = screen.getAllByRole("button", { name: "Registra incasso" });
  await user.click(first ?? document.body);
  return screen.getByRole("dialog", { name: "Registra incasso" });
};

const firstRow = async (): Promise<HTMLElement> => {
  const table = await screen.findByRole("table");
  const [, row] = within(table).getAllByRole("row");
  return row ?? table;
};

const openDetails = async (user: UserEvent): Promise<HTMLElement> => {
  await user.click(await firstRow());
  return screen.getByRole("dialog", { name: /^Incasso del/ });
};

describe("switching between invoices and cash receipts", () => {
  it("follows the address, marks the menu and goes back", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes, "/invoices");
    const tabs = await screen.findByRole("navigation", { name: "Tipo di incasso" });
    expect(within(tabs).getByRole("link", { name: "Fatture" })).toHaveAttribute(
      "aria-current",
      "page",
    );

    await user.click(within(tabs).getByRole("link", { name: "Incassi senza fattura" }));
    await screen.findByRole("heading", { name: "Incassi senza fattura" });
    expect(router.state.location.pathname).toBe("/cash-receipts");
    const menu = screen.getByRole("navigation", { name: "Sezioni" });
    expect(within(menu).getByRole("link", { name: "Fatture" })).toHaveAttribute("aria-current");
    expect(screen.getByRole("link", { name: "Incassi senza fattura" })).toHaveAttribute(
      "aria-current",
      "page",
    );

    await router.navigate(-1);
    await screen.findByRole("heading", { name: "Fatture" });
    expect(router.state.location.pathname).toBe("/invoices");
  });
});

describe("the list of cash receipts", () => {
  it("shows date, note, method, rate, amount, the cancelled mark and the sum", async () => {
    server.receipts = [
      receipt(1, { vat_rate: RATE, net_cents: 10000, vat_cents: 2200 }),
      receipt(2, {
        note: "Fiera",
        method: "card",
        gross_cents: 500,
        cancelled_at: "2026-03-21T10:00:00Z",
        cancel_reason: "Errore",
      }),
    ];
    server.sum = 12200;
    await openPage();

    const table = await screen.findByRole("table");
    const [, first, second] = within(table).getAllByRole("row");
    expect(first).toHaveTextContent("Banco");
    expect(first).toHaveTextContent("Contanti");
    expect(first).toHaveTextContent("22");
    expect(first).toHaveTextContent("122,00");
    expect(first).not.toHaveTextContent("Annullato");
    expect(second).toHaveTextContent("Non specificata");
    expect(second).toHaveTextContent("Annullato");
    expect(
      screen.getByText(/^Totale di tutti gli incassi trovati, esclusi gli annullati: 122,00/),
    ).toBeInTheDocument();
    expect(server.queries).toEqual(["?sort=date&direction=desc&page=1&page_size=20"]);
  });

  it("reads search, filters, sorting and page from the address and writes them there", async () => {
    server.receipts = [receipt(1)];
    const user = userEvent.setup();
    const { router } = await openPage(
      "/cash-receipts?search=banco&from=2026-03-01&to=2026-03-31&status=active&sort=gross&direction=asc",
    );
    await screen.findByRole("table");

    expect(server.queries).toEqual([
      "?search=banco&status=active&from=2026-03-01&to=2026-03-31&sort=gross&direction=asc&page=1&page_size=20",
    ]);
    expect(screen.queryByRole("combobox", { name: "Cliente" })).not.toBeInTheDocument();

    await user.selectOptions(screen.getByRole("combobox", { name: "Stato" }), "Annullati");
    await waitFor(() => {
      expect(router.state.location.search).toContain("status=cancelled");
    });
    await screen.findByText("Nessun risultato");
    expect(server.queries.at(-1)).toContain("status=cancelled");
  });

  it("tells apart an empty list from no results", async () => {
    await openPage();
    expect(await screen.findByText("Nessun incasso")).toBeInTheDocument();
    expect(screen.getByText("Qui registri gli incassi che non hanno una fattura.")).toBeVisible();
  });

  it("says that nothing matches the filters", async () => {
    await openPage("/cash-receipts?from=2026-01-01");
    expect(await screen.findByText("Nessun risultato")).toBeInTheDocument();
    expect(screen.queryByText("Nessun incasso")).not.toBeInTheDocument();
  });
});

describe("recording a cash receipt", () => {
  it("proposes today and cash, sends once without a rate and refreshes list and sum", async () => {
    const user = userEvent.setup();
    await openPage();
    const dialog = await openRecord(user);

    const date = within(dialog).getByLabelText(/^Data/);
    expect(date).toHaveValue(today());
    expect(date).toHaveAttribute("max", today());
    expect(date).toHaveAttribute("min", "2000-01-01");
    expect(within(dialog).getByRole("combobox", { name: "Metodo" })).toHaveValue("cash");
    expect(within(dialog).getByRole("combobox", { name: "Aliquota IVA" })).toHaveValue("");
    expect(dialog).toHaveTextContent("La giacenza non cambia");
    expect(dialog).toHaveTextContent("non si può modificare, solo annullare");
    expect(server.rateQueries).toEqual(["?status=active"]);

    await user.type(amount(), "12,5");
    await user.dblClick(within(dialog).getByRole("button", { name: "Registra" }));

    await noDialog();
    expect(server.sent).toEqual([
      {
        path: "cash-receipts",
        body: { date: today(), gross_cents: 1250, vat_rate_id: null, method: "cash", note: "" },
      },
    ]);
    expect(await screen.findByText(/esclusi gli annullati: 12,50/)).toBeInTheDocument();
    expect(screen.getByRole("table")).toHaveTextContent("12,50");
  });

  it("sends the chosen rate, method and note", async () => {
    const user = userEvent.setup();
    await openPage();
    const dialog = await openRecord(user);
    await user.type(amount(), "122");
    await user.selectOptions(
      within(dialog).getByRole("combobox", { name: "Aliquota IVA" }),
      await within(dialog).findByRole("option", { name: /Ordinaria/ }),
    );
    await user.selectOptions(within(dialog).getByRole("combobox", { name: "Metodo" }), "Carta");
    await user.type(within(dialog).getByRole("textbox", { name: "Nota" }), "Mercatino");
    await user.click(within(dialog).getByRole("button", { name: "Registra" }));

    await noDialog();
    expect(server.sent[0]?.body).toEqual({
      date: today(),
      gross_cents: 12200,
      vat_rate_id: 3,
      method: "card",
      note: "Mercatino",
    });
  });

  it("asks for an amount above zero before sending", async () => {
    const user = userEvent.setup();
    await openPage();
    await openRecord(user);

    await user.click(button("Registra"));
    expect(amount()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(amount()).toHaveFocus();
    await user.type(amount(), "0");
    await user.click(button("Registra"));
    expect(amount()).toHaveAccessibleDescription("Valore non valido.");
    expect(server.sent).toEqual([]);
  });

  it.each([
    ["body.date", "out_of_range", /^Data/, "La data deve essere compresa"],
    ["body.gross_cents", "out_of_range", /^Importo IVA inclusa/, "Valore fuori dai limiti"],
    ["body.note", "too_long", /^Nota/, "Il testo è troppo lungo."],
  ])("shows a refusal of %s at the field", async (location, code, label, message) => {
    refuse(location, code);
    const user = userEvent.setup();
    await openPage();
    const dialog = await openRecord(user);
    await user.type(amount(), "5");
    await user.click(button("Registra"));

    const field = within(dialog).getByLabelText(label);
    await waitFor(() => {
      expect(field).toHaveAccessibleDescription(expect.stringContaining(message) as string);
    });
    expect(field).toHaveFocus();
  });

  it("keeps a rate that is gone selected until the user chooses", async () => {
    server.write = () => {
      server.rates = [];
      return problem(UNPROCESSABLE, "validation_failed", [
        { location: "body.vat_rate_id", code: "invalid" },
      ]);
    };
    const user = userEvent.setup();
    await openPage();
    const dialog = await openRecord(user);
    const rate = within(dialog).getByRole("combobox", { name: "Aliquota IVA" });
    await user.type(amount(), "5");
    await user.selectOptions(rate, await within(dialog).findByRole("option", { name: /Ordin/ }));
    await user.click(button("Registra"));

    await within(dialog).findByRole("option", { name: /Ordinaria \(archiviata\)/ });
    expect(rate).toHaveValue("3");
    expect(rate).toBeInvalid();
    expect(rate).toHaveAccessibleDescription(
      "L'aliquota non è più disponibile: scegline un'altra o «Non specificata».",
    );

    await user.click(button("Registra"));
    await waitFor(() => {
      expect(server.sent).toHaveLength(2);
    });
    expect(server.sent.map((item) => (item.body as CashReceiptInput).vat_rate_id)).toEqual([3, 3]);
    expect(rate).toHaveValue("3");

    server.write = null;
    await user.selectOptions(rate, "Non specificata");
    expect(rate).toBeValid();
    expect(within(dialog).queryByRole("option", { name: /Ordin/ })).not.toBeInTheDocument();
    await user.click(button("Registra"));
    await noDialog();
    expect((server.sent[2]?.body as CashReceiptInput).vat_rate_id).toBeNull();
  });

  it("shows any other failure in the dialog and allows another try", async () => {
    server.write = () => problem(SERVER_ERROR, "internal_error");
    const user = userEvent.setup();
    await openPage();
    await openRecord(user);
    await user.type(amount(), "5");
    await user.click(button("Registra"));

    expect(await screen.findByRole("alert")).toHaveTextContent("Errore interno del server.");
    server.write = null;
    await user.click(button("Registra"));
    await noDialog();
    expect(server.sent).toHaveLength(2);
  });
});

describe("the details of a cash receipt", () => {
  it("shows every field, with net and VAT from the server", async () => {
    server.receipts = [receipt(1, { vat_rate: RATE, net_cents: 9999, vat_cents: 2201 })];
    const user = userEvent.setup();
    await openPage();
    const dialog = await openDetails(user);

    for (const text of ["122,00", "Contanti", "Ordinaria", "99,99", "22,01", "Banco"]) {
      expect(dialog).toHaveTextContent(text);
    }
    expect(dialog).toHaveTextContent("Registrato il");
    expect(dialog).not.toHaveTextContent("Annullato il");
    expect(within(dialog).queryByRole("button", { name: /Modifica/ })).not.toBeInTheDocument();
  });

  it("opens with the keyboard and leaves out net and VAT without a rate", async () => {
    server.receipts = [cancelledReceipt(1)];
    const user = userEvent.setup();
    await openPage();
    const row = await firstRow();
    row.focus();
    await user.keyboard("{Enter}");
    const dialog = screen.getByRole("dialog", { name: /^Incasso del/ });

    expect(dialog).toHaveTextContent("Non specificata");
    expect(dialog).not.toHaveTextContent("Imponibile");
    expect(dialog).toHaveTextContent("Annullato il");
    expect(dialog).toHaveTextContent("Errore");
    expect(
      within(dialog).queryByRole("button", { name: "Annulla incasso" }),
    ).not.toBeInTheDocument();
    await user.click(closeAction(dialog));
    await noDialog();
    expect(row).toHaveFocus();
  });
});

describe("cancelling a cash receipt", () => {
  it("moves the focus to the page when the row has left the filtered list", async () => {
    server.receipts = [receipt(1)];
    const user = userEvent.setup();
    await openPage("/cash-receipts?status=active");
    const row = await firstRow();
    row.focus();
    await user.keyboard("{Enter}");
    const dialog = screen.getByRole("dialog", { name: /^Incasso del/ });
    await user.click(within(dialog).getByRole("button", { name: "Annulla incasso" }));
    await user.type(within(dialog).getByRole("textbox", { name: "Motivo" }), "Errore");
    await user.click(within(dialog).getByRole("button", { name: "Annulla incasso" }));
    await waitFor(() => {
      expect(row).not.toBeInTheDocument();
    });

    await user.click(closeAction(dialog));

    await noDialog();
    expect(screen.getByRole("main")).toHaveFocus();
  });

  it("requires a reason, sends once and shows the new state and sum", async () => {
    server.receipts = [receipt(1)];
    server.sum = 12200;
    const user = userEvent.setup();
    await openPage();
    const dialog = await openDetails(user);
    await user.click(within(dialog).getByRole("button", { name: "Annulla incasso" }));
    expect(reason()).toHaveFocus();
    await user.click(button("Annulla incasso"));
    expect(reason()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(server.sent).toEqual([]);

    let answer = (): void => undefined;
    const gate = new Promise<void>((resolve) => {
      answer = resolve;
    });
    vi.mocked(fetch).mockImplementation(async (input) => {
      if (!(input instanceof Request)) {
        throw new TypeError("unexpected input");
      }
      if (input.method === "POST") {
        await gate;
      }
      return respond(input);
    });
    await user.type(reason(), "  Doppio  ");
    await user.dblClick(button("Annulla incasso"));
    answer();

    await waitFor(() => {
      expect(dialog).toHaveTextContent("Annullato il");
    });
    expect(dialog).toHaveTextContent("Doppio");
    expect(server.sent).toEqual([{ path: "cash-receipts/1/cancel", body: { reason: "Doppio" } }]);
    expect(closeAction(dialog)).toHaveFocus();
    expect(await screen.findByText(/esclusi gli annullati: 0,00/)).toBeInTheDocument();
  });

  it("goes back without cancelling", async () => {
    server.receipts = [receipt(1)];
    const user = userEvent.setup();
    await openPage();
    await openDetails(user);
    await user.click(button("Annulla incasso"));
    await user.click(button("Non annullare"));

    expect(screen.queryByRole("textbox", { name: "Motivo" })).not.toBeInTheDocument();
    expect(button("Annulla incasso")).toHaveFocus();
    expect(server.sent).toEqual([]);
  });

  it("says that somebody else cancelled it and shows the current state", async () => {
    server.receipts = [receipt(1)];
    server.write = () => {
      server.receipts = [cancelledReceipt(1)];
      return problem(CONFLICT, "receipt_cancelled");
    };
    const user = userEvent.setup();
    await openPage("/cash-receipts?status=active");
    const dialog = await openDetails(user);
    await user.click(button("Annulla incasso"));
    await user.type(reason(), "Doppio");
    await user.click(button("Annulla incasso"));

    expect(await screen.findByRole("alert")).toHaveTextContent("L'incasso è già stato annullato.");
    await waitFor(() => {
      expect(dialog).toHaveTextContent("Errore");
    });
    expect(dialog).toHaveTextContent("Annullato il");
    expect(screen.queryByRole("textbox", { name: "Motivo" })).not.toBeInTheDocument();
    expect(server.reads).toEqual(["cash-receipts/1"]);
  });

  it("says so when the current state cannot be read", async () => {
    server.receipts = [receipt(1)];
    server.write = () => problem(CONFLICT, "receipt_cancelled");
    server.record = () => problem(SERVER_ERROR, "internal_error");
    const user = userEvent.setup();
    await openPage();
    const dialog = await openDetails(user);
    await user.click(button("Annulla incasso"));
    await user.type(reason(), "Doppio");
    await user.click(button("Annulla incasso"));

    expect(await within(dialog).findByText("Errore interno del server.")).toBeInTheDocument();
    expect(dialog).toHaveTextContent("L'incasso è già stato annullato.");
    expect(
      within(dialog).queryByRole("button", { name: "Annulla incasso" }),
    ).not.toBeInTheDocument();
  });

  it("shows a refused reason at the field", async () => {
    server.receipts = [receipt(1)];
    refuse("body.reason", "too_long");
    const user = userEvent.setup();
    await openPage();
    await openDetails(user);
    await user.click(button("Annulla incasso"));
    await user.type(reason(), "x");
    await user.click(button("Annulla incasso"));

    await waitFor(() => {
      expect(reason()).toHaveAccessibleDescription("Il testo è troppo lungo.");
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});
