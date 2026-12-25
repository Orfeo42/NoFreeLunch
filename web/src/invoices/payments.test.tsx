import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { NEW_CUSTOMER } from "../customers/customer";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { today } from "../ui/today";
import { NEW_INVOICE } from "./invoice";
import type { Invoice, InvoiceSummary } from "./invoice";

type Payment = components["schemas"]["Payment"];
type PaymentInput = components["schemas"]["PaymentInput"];

const UNPROCESSABLE = 422;
const CONFLICT = 409;
const SETTLE_MS = 50;

const payment = (id: number, change: Partial<Payment> = {}): Payment => ({
  id,
  date: "2026-03-20",
  amount_cents: 400,
  method: "cash",
  note: "",
  recorded_at: "2026-03-20T10:00:00Z",
  reversed_at: null,
  ...change,
});

const offered = ({ status, owed_cents, cancel_block }: Invoice): Invoice["actions"] =>
  status === "issued"
    ? [
        ...(cancel_block === null ? (["cancel"] as const) : []),
        "create_credit_note",
        ...(owed_cents > 0 ? (["record_payment"] as const) : []),
      ]
    : [];

const invoice = (payments: Payment[] = [], change: Partial<Invoice> = {}): Invoice => {
  const paid = payments
    .filter((item) => item.reversed_at === null)
    .reduce((sum, item) => sum + item.amount_cents, 0);
  const record: Invoice = {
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
    totals: { net_cents: 100000, vat_cents: 22000, gross_cents: 122000, vat_summary: [] },
    gross_cents: 122000,
    version: 2,
    payments,
    paid_cents: paid,
    cancel_block: paid === 0 ? null : "payments",
    owed_cents: 122000 - paid,
    payment_status: paid === 122000 ? "paid" : paid === 0 ? "unpaid" : "partly_paid",
    ...change,
  };
  return { ...record, actions: change.actions ?? offered(record) };
};

const summary = (id: number, change: Partial<InvoiceSummary> = {}): InvoiceSummary => ({
  id,
  order_id: null,
  order_number: null,
  order_year: null,
  customer_id: 1,
  customer_name: "Alfa",
  date: "2026-03-10",
  due_date: "2026-04-09",
  status: "issued",
  gross_cents: 122000,
  number: id,
  number_mark: "",
  imported: false,
  year: 2026,
  owed_cents: 122000,
  payment_status: "unpaid",
  kind: "invoice",
  ...change,
});

const server = {
  invoice: invoice(),
  summaries: [] as InvoiceSummary[],
  balance: { invoiced_cents: 0, paid_cents: 0, owed_cents: 0, overdue_cents: 0, credit_cents: 0 },
  queries: [] as string[],
  sent: [] as { path: string; body: PaymentInput | null }[],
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
    const body = path.endsWith("/payments") ? ((await request.json()) as PaymentInput) : null;
    server.sent.push({ path, body });
    if (server.write !== null) {
      return server.write();
    }
    const payments = server.invoice.payments;
    server.invoice = invoice(
      body === null
        ? payments.map((item) =>
            path === `payments/${String(item.id)}/reverse`
              ? { ...item, reversed_at: "2026-03-21T10:00:00Z" }
              : item,
          )
        : [...payments, payment(payments.length + 1, body)],
    );
    return Response.json(server.invoice);
  }
  if (path === "invoices") {
    server.queries.push(url.search);
    return Response.json({ items: server.summaries, total: server.summaries.length });
  }
  if (path === "invoices/7") {
    return Response.json(server.invoice);
  }
  if (path === "customers/1/balance") {
    return Response.json(server.balance);
  }
  if (path === "customers/1") {
    return Response.json({ ...NEW_CUSTOMER, id: 1, name: "Alfa", version: 1 });
  }
  if (path === "orders") {
    return Response.json({ items: [], total: 0 });
  }
  if (path === "payment-terms") {
    return Response.json({ items: [] });
  }
  return Response.json({ version: "1.2.3" });
};

beforeEach(() => {
  server.invoice = invoice();
  server.summaries = [];
  server.balance = {
    invoiced_cents: 0,
    paid_cents: 0,
    owed_cents: 0,
    overdue_cents: 0,
    credit_cents: 0,
  };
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

const button = (name: string | RegExp): HTMLElement => screen.getByRole("button", { name });
const amount = (): HTMLElement => screen.getByRole("textbox", { name: "Importo" });
const paidOn = (): HTMLElement => screen.getByLabelText(/^Data del pagamento/);
const card = (): HTMLElement => screen.getByRole("region", { name: "Pagamenti" });

const openInvoice = async (): Promise<void> => {
  testRoutes(routes, "/invoices/7");
  await screen.findByRole("heading", { name: "Fattura 12/2026" });
};

const openDialog = async (user: UserEvent): Promise<HTMLElement> => {
  await user.click(button("Registra pagamento"));
  return screen.getByRole("dialog", { name: "Registra pagamento" });
};

const record = async (user: UserEvent, text: string): Promise<void> => {
  await openDialog(user);
  await user.clear(amount());
  await user.type(amount(), text);
  await user.click(button("Registra"));
};

describe("recording a payment", () => {
  it("proposes what is owed, today and a bank transfer, and pays it in full", async () => {
    const user = userEvent.setup();
    await openInvoice();
    const dialog = await openDialog(user);

    expect(amount()).toHaveValue("1220,00");
    expect(paidOn()).toHaveValue(today());
    expect(paidOn()).toHaveAttribute("max", today());
    expect(paidOn()).toHaveAttribute("min", "2000-01-01");
    expect(dialog).toHaveTextContent("Restano da incassare 1.220,00");
    expect(screen.queryByRole("button", { name: "Salda tutto" })).not.toBeInTheDocument();

    await user.type(screen.getByRole("textbox", { name: "Nota" }), "Acconto e saldo");
    await user.dblClick(button("Registra"));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(server.sent).toEqual([
      {
        path: "invoices/7/payments",
        body: {
          date: today(),
          amount_cents: 122000,
          method: "bank_transfer",
          note: "Acconto e saldo",
        },
      },
    ]);
    expect(await within(card()).findByText("Pagata")).toBeInTheDocument();
    expect(card()).toHaveTextContent("Acconto e saldo");
    expect(screen.getByText("Pagamento registrato.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Registra pagamento" })).not.toBeInTheDocument();
  });

  it("starts at the amount and gives the focus back when closed", async () => {
    const user = userEvent.setup();
    await openInvoice();
    await openDialog(user);

    await waitFor(() => {
      expect(amount()).toHaveFocus();
    });
    await user.keyboard("{Escape}");

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(button("Registra pagamento")).toHaveFocus();
  });

  it("takes two parts written either way and puts the rest back on request", async () => {
    const user = userEvent.setup();
    await openInvoice();

    await record(user, "1.000,50");
    await within(card()).findByText("Pagata in parte");
    await waitFor(() => {
      expect(button("Registra pagamento")).toHaveFocus();
    });
    await openDialog(user);
    expect(amount()).toHaveValue("219,50");
    await user.clear(amount());
    await user.type(amount(), "12.5");
    await user.click(button("Salda tutto"));
    expect(amount()).toHaveValue("219,50");
    await user.clear(amount());
    await user.type(amount(), "12.5");
    await user.click(button("Registra"));

    await waitFor(() => {
      expect(server.sent.map((item) => item.body?.amount_cents)).toEqual([100050, 1250]);
    });
  });

  it.each([
    ["1,234.56", "Valore non valido."],
    ["1,234", "Valore non valido."],
    ["0", "Valore non valido."],
    ["", "Campo obbligatorio."],
  ])("refuses the amount %j without sending it", async (text, message) => {
    const user = userEvent.setup();
    await openInvoice();
    await openDialog(user);
    await user.clear(amount());
    if (text !== "") {
      await user.type(amount(), text);
    }

    await user.click(button("Registra"));

    expect(amount()).toHaveAccessibleDescription(message);
    expect(server.sent).toEqual([]);
  });

  it.each([
    ["body.amount_cents", "more_than_remaining", amount, "Più di quanto resta da incassare."],
    [
      "body.date",
      "out_of_range",
      paidOn,
      "La data deve essere compresa tra il 1° gennaio 2000 e oggi.",
    ],
    ["body.date", "invalid", paidOn, "Valore non valido."],
  ])("shows the refusal of %s %s at its field", async (location, code, element, message) => {
    const user = userEvent.setup();
    await openInvoice();
    await openDialog(user);
    refuse(location, code);

    await user.click(button("Registra"));

    await waitFor(() => {
      expect(element()).toHaveAccessibleDescription(message);
    });
    expect(screen.queryByText(/nel frattempo/)).not.toBeInTheDocument();
  });

  it("says when somebody else paid meanwhile and shows the new rest", async () => {
    const user = userEvent.setup();
    await openInvoice();
    const dialog = await openDialog(user);
    server.invoice = invoice([payment(1, { amount_cents: 2000 })]);
    refuse("body.amount_cents", "more_than_remaining");

    await user.click(button("Registra"));

    expect(await within(dialog).findByRole("alert")).toHaveTextContent("nel frattempo");
    expect(dialog).toHaveTextContent("Restano da incassare 1.200,00");
    await user.click(button("Salda tutto"));
    expect(amount()).toHaveValue("1200,00");
  });

  it("says when the invoice is not issued any more and stays until reloaded", async () => {
    const user = userEvent.setup();
    await openInvoice();
    const dialog = await openDialog(user);
    server.write = () => problem(CONFLICT, "invoice_not_issued");
    server.invoice = invoice([], {
      status: "cancelled",
      cancelled_at: "2026-03-11T10:00:00Z",
      owed_cents: 0,
      payment_status: null,
    });

    await user.click(within(dialog).getByRole("button", { name: "Registra" }));
    const alert = await within(dialog).findByRole("alert");
    await act(() => new Promise((resolve) => setTimeout(resolve, SETTLE_MS)));

    expect(alert).toBeVisible();
    expect(alert).toHaveTextContent("La fattura non è emessa.");
    expect(screen.queryByText(/Fattura annullata il/)).not.toBeInTheDocument();

    await user.click(within(dialog).getByRole("button", { name: "Ricarica" }));

    expect(await screen.findByText(/Fattura annullata il/)).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Pagamenti" })).not.toBeInTheDocument();
    await waitFor(() => {
      expect(document.body).not.toHaveFocus();
    });
  });

  it("takes a bank receipt and lists it", async () => {
    const user = userEvent.setup();
    await openInvoice();
    await openDialog(user);
    await user.selectOptions(screen.getByRole("combobox", { name: "Metodo" }), "bank_receipt");

    await user.click(button("Registra"));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(server.sent.map((item) => item.body?.method)).toEqual(["bank_receipt"]);
    expect(await within(card()).findByText("Ricevuta bancaria")).toBeInTheDocument();
  });
});

describe("focus around cancelling a paid invoice", () => {
  it("stays on the actions when the cancel action is gone after a reload", async () => {
    const user = userEvent.setup();
    await openInvoice();
    await user.click(button("Annulla fattura"));
    const dialog = screen.getByRole("dialog");
    await user.type(within(dialog).getByRole("textbox", { name: "Motivo" }), "No");
    server.write = () => problem(CONFLICT, "invoice_has_payments");
    await user.click(within(dialog).getByRole("button", { name: "Annulla fattura" }));
    server.invoice = invoice([payment(1)]);

    await user.click(await within(dialog).findByRole("button", { name: "Ricarica" }));

    await waitFor(() => {
      expect(screen.queryByRole("button", { name: "Annulla fattura" })).not.toBeInTheDocument();
    });
    await waitFor(() => {
      expect(document.activeElement).not.toBe(document.body);
    });
    expect(document.activeElement).toContainElement(screen.getByText(/Prima storna/));
  });

  it("leaves the focus to the payments after the dialog was only dismissed", async () => {
    const user = userEvent.setup();
    await openInvoice();
    await user.click(button("Annulla fattura"));
    await user.click(screen.getByRole("button", { name: "Non annullare" }));

    await record(user, "1");

    await within(card()).findByText("Pagata in parte");
    await waitFor(() => {
      expect(button("Registra pagamento")).toHaveFocus();
    });
  });
});

describe("reversing a payment", () => {
  it("confirms, keeps it visible and owes the amount again", async () => {
    const user = userEvent.setup();
    server.invoice = invoice([payment(1, { amount_cents: 122000 })]);
    await openInvoice();
    expect(screen.queryByRole("button", { name: "Annulla fattura" })).not.toBeInTheDocument();
    expect(screen.getByText(/Prima storna i pagamenti/)).toBeInTheDocument();

    await user.click(button(/^Storna il pagamento del 20\/03\/2026/));
    const dialog = screen.getByRole("dialog", { name: "Stornare il pagamento?" });
    expect(dialog).toHaveTextContent("torna da incassare");
    await user.click(within(dialog).getByRole("button", { name: "Storna" }));

    expect(await within(card()).findByText("Stornato il 21/03/2026")).toBeInTheDocument();
    expect(within(card()).getByText("Non pagata")).toBeInTheDocument();
    expect(server.sent).toEqual([{ path: "payments/1/reverse", body: null }]);
    expect(screen.queryByRole("button", { name: /^Storna il/ })).not.toBeInTheDocument();
    expect(button("Annulla fattura")).toBeInTheDocument();
    expect(screen.queryByText(/Prima storna/)).not.toBeInTheDocument();
    await waitFor(() => {
      expect(button("Registra pagamento")).toHaveFocus();
    });
  });
});

describe("payments on the invoice page", () => {
  it.each([
    ["unpaid", "Non pagata"],
    ["partly_paid", "Pagata in parte"],
    ["paid", "Pagata"],
    ["overdue", "Scaduta"],
  ] as const)("shows the status %s", async (status, label) => {
    server.invoice = invoice([], { payment_status: status });

    await openInvoice();

    expect(within(card()).getByText(label)).toBeInTheDocument();
  });

  it("shows only the list on a cancelled invoice that has payments", async () => {
    server.invoice = invoice([payment(1, { reversed_at: "2026-03-21T10:00:00Z" })], {
      status: "cancelled",
      cancelled_at: "2026-03-22T10:00:00Z",
      owed_cents: 0,
      payment_status: null,
    });

    await openInvoice();

    expect(card()).toHaveTextContent("Stornato il 21/03/2026");
    expect(card()).not.toHaveTextContent("Da incassare");
    expect(screen.queryByRole("button", { name: "Registra pagamento" })).not.toBeInTheDocument();
  });
});

describe("payments in the list", () => {
  it("shows the status and what is owed", async () => {
    server.summaries = [
      summary(1),
      summary(2, { payment_status: "partly_paid", owed_cents: 500 }),
      summary(3, { payment_status: "paid", owed_cents: 0 }),
      summary(4, { payment_status: "overdue" }),
      summary(5, { status: "draft", number: null, year: null, payment_status: null }),
    ];

    testRoutes(routes, "/invoices");

    const table = await screen.findByRole("table");
    await within(table).findAllByText("Alfa");
    const [, unpaid, partly, paid, overdue, draft] = within(table).getAllByRole("row");
    expect(unpaid).toHaveTextContent("Non pagata");
    expect(partly).toHaveTextContent("Pagata in parte");
    expect(paid).toHaveTextContent("Pagata");
    expect(overdue).toHaveTextContent("Scaduta");
    expect(draft).not.toHaveTextContent("pagata");
  });

  it("keeps the payment filter in the address", async () => {
    const user = userEvent.setup();
    server.summaries = [summary(4, { payment_status: "overdue" })];
    const { router } = testRoutes(routes, "/invoices?payment_status=overdue");
    await screen.findByRole("table");
    const select = screen.getByRole("combobox", { name: "Pagamento" });

    expect(select).toHaveValue("overdue");
    expect(server.queries[0]).toContain("payment_status=overdue");

    await user.selectOptions(select, "owed");

    await waitFor(() => {
      expect(server.queries.at(-1)).toContain("payment_status=owed");
    });
    expect(router.state.location.search).toBe("?payment_status=owed");
  });
});

describe("customer balance", () => {
  it("shows the totals and the oldest unpaid invoices", async () => {
    server.balance = {
      invoiced_cents: 500000,
      paid_cents: 100000,
      owed_cents: 400000,
      overdue_cents: 122000,
      credit_cents: 0,
    };
    server.summaries = [summary(4, { payment_status: "overdue" })];

    testRoutes(routes, "/customers/1");

    const region = await screen.findByRole("region", { name: "Saldo" });
    const list = await within(region).findByRole("list", { name: "Fatture da incassare" });
    expect(region).toHaveTextContent("5.000,00");
    expect(region).toHaveTextContent("1.000,00");
    expect(region).toHaveTextContent("4.000,00");
    expect(list).toHaveTextContent("Scaduta");
    expect(within(list).getByRole("link", { name: "4/2026" })).toHaveAttribute(
      "href",
      "/invoices/4",
    );
    expect(
      within(region).getByRole("link", { name: "Vedi tutte quelle da incassare (1)" }),
    ).toHaveAttribute(
      "href",
      "/invoices?customer_id=1&payment_status=owed&sort=due_date&direction=asc",
    );
    expect(server.queries).toContain(
      "?customer_id=1&payment_status=owed&sort=due_date&direction=asc&page_size=5",
    );
  });

  it("leaves out the due date of an invoice that has none", async () => {
    server.summaries = [summary(4, { number_mark: "E", imported: true, due_date: null })];

    testRoutes(routes, "/customers/1");

    const list = await screen.findByRole("list", { name: "Fatture da incassare" });
    expect(within(list).getByRole("link", { name: "4/E/2026" })).toHaveAttribute(
      "href",
      "/invoices/4",
    );
    expect(list).not.toHaveTextContent("Scadenza");
  });

  it("says when nothing is owed", async () => {
    testRoutes(routes, "/customers/1");

    const region = await screen.findByRole("region", { name: "Saldo" });

    expect(await within(region).findByText("Niente da incassare.")).toBeInTheDocument();
  });
});
