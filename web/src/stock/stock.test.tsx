import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { NEW_PRODUCT } from "../products/product";
import type { Product } from "../products/product";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { today } from "../ui/today";

type StockLevel = components["schemas"]["StockLevel"];
type Movement = components["schemas"]["StockMovement"];
type MovementInput = components["schemas"]["StockMovementInput"];

const CREATED = 201;
const UNPROCESSABLE = 422;
const INTERNAL = 500;
const PAGE_SIZE = 20;
const MANY = 25;

const level = (id: number, change: Partial<StockLevel> = {}): StockLevel => ({
  id,
  code: `P${String(id)}`,
  name: `Prodotto ${String(id)}`,
  unit: "pz",
  on_hand: "5",
  promised: "0",
  available: "5",
  minimum_quantity: null,
  below_minimum: false,
  below_zero: false,
  archived: false,
  ...change,
});

const product = (change: Partial<Product> = {}): Product => ({
  ...NEW_PRODUCT,
  id: 1,
  code: "P1",
  name: "Vite",
  unit: "pz",
  net_unit_price: "1",
  vat_rate: {
    id: 1,
    percentage: "22",
    description: "Ordinaria",
    exemption_reason: "",
    archived: false,
    version: 1,
  },
  track_stock: true,
  minimum_quantity: "3",
  version: 1,
  ...change,
});

const movement = (id: number, change: Partial<Movement> = {}): Movement => ({
  id,
  kind: "load",
  date: "2026-03-01",
  quantity: "10",
  reason: `Motivo ${String(id)}`,
  recorded_at: "2026-03-01T12:30:00Z",
  invoice_id: null,
  invoice_number: null,
  invoice_number_mark: "",
  invoice_year: null,
  ...change,
});

const server = {
  product: product(),
  levels: [] as StockLevel[],
  level: level(1),
  movements: [] as Movement[],
  queries: [] as string[],
  sent: [] as MovementInput[],
  write: null as (() => Promise<Response>) | null,
};

const problem = (status: number, code: string, errors: unknown = null): Response =>
  Response.json({ title: "x", status, code, errors }, { status });

const refused = (location: string, code: string): Promise<Response> =>
  Promise.resolve(problem(UNPROCESSABLE, "validation_failed", [{ location, code }]));

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  if (url.pathname === "/api/v1/stock") {
    server.queries.push(url.search);
    const found = server.levels.filter(
      (item) => url.searchParams.get("below_minimum") !== "true" || item.below_minimum,
    );
    return Response.json({ items: found, total: found.length });
  }
  if (url.pathname === "/api/v1/vat-rates") {
    return Response.json({ items: [server.product.vat_rate] });
  }
  if (url.pathname === "/api/v1/products/1") {
    if (request.method === "PUT") {
      const body = (await request.json()) as components["schemas"]["ProductInput"];
      server.product = { ...server.product, name: body.name, version: body.version + 1 };
    }
    return Response.json(server.product);
  }
  if (url.pathname === "/api/v1/products/1/stock") {
    return Response.json(server.level);
  }
  if (url.pathname === "/api/v1/products/1/stock-movements") {
    if (request.method === "GET") {
      const start = (Number(url.searchParams.get("page")) - 1) * PAGE_SIZE;
      return Response.json({
        items: server.movements.slice(start, start + PAGE_SIZE),
        total: server.movements.length,
      });
    }
    const body = (await request.json()) as MovementInput;
    server.sent.push(body);
    if (server.write !== null) {
      return server.write();
    }
    const quantity = `${body.kind === "unload" ? "-" : ""}${body.quantity}`;
    server.movements = [
      movement(server.movements.length + 1, { ...body, quantity }),
      ...server.movements,
    ];
    server.level = {
      ...server.level,
      on_hand: String(Number(server.level.on_hand) + Number(quantity)),
    };
    return Response.json(server.level, { status: CREATED });
  }
  return Response.json({ version: "1.2.3" });
};

beforeEach(() => {
  server.product = product();
  server.level = level(1, { minimum_quantity: "3" });
  server.levels = [
    level(1, {
      name: "Vite",
      on_hand: "-2",
      minimum_quantity: "3",
      below_minimum: true,
      below_zero: true,
    }),
    level(2, { name: "Dado", on_hand: "1", minimum_quantity: "4", below_minimum: true }),
    level(3, { name: "Rondella", unit: "kg", on_hand: "7.5" }),
  ];
  server.movements = [];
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

const rows = (table: HTMLElement): HTMLElement[] => within(table).getAllByRole("row").slice(1);

const openList = async (path = "/stock"): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, path);
  await screen.findByRole("searchbox");
  await waitFor(() => {
    expect(server.queries.length).toBeGreaterThan(0);
  });
  await act(() => new Promise((resolve) => setTimeout(resolve)));
  return result;
};

const card = (): HTMLElement => screen.getByRole("region", { name: "Magazzino" });
const addButton = (): HTMLElement => screen.getByRole("button", { name: "Nuovo movimento" });

const openCard = async (): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, "/products/1");
  await screen.findByRole("form", { name: "Scheda prodotto" });
  await waitFor(() => {
    expect(addButton()).toBeEnabled();
  });
  await within(card()).findByRole("table");
  return result;
};

const dialog = (): HTMLElement => screen.getByRole("dialog", { name: "Nuovo movimento" });
const quantity = (): HTMLElement => within(dialog()).getByRole("textbox", { name: /^Quantità/ });
const reason = (): HTMLElement => within(dialog()).getByRole("textbox", { name: /^Motivo/ });
const date = (): HTMLElement => within(dialog()).getByLabelText(/^Data/);
const record = (): HTMLElement => within(dialog()).getByRole("button", { name: "Registra" });

const openDialog = async (user: UserEvent, kind?: string): Promise<void> => {
  await user.click(addButton());
  if (kind !== undefined) {
    await user.click(within(dialog()).getByRole("radio", { name: kind }));
  }
};

const closed = async (): Promise<void> => {
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
};

const unload = (): boolean => {
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
};

describe("promised quantities", () => {
  it("shows what is promised and available on the list and on the product", async () => {
    server.levels = [level(1, { on_hand: "5", promised: "7", available: "-2" })];
    await openList();

    expect(screen.getByRole("columnheader", { name: /Disponibile/ })).toBeInTheDocument();
    expect(screen.queryByRole("columnheader", { name: /Impegnato/ })).not.toBeInTheDocument();
    expect(rows(screen.getByRole("table"))[0]).toHaveTextContent("-2 pz");
  });

  it("adds them to the card only when something is promised", async () => {
    server.level = level(1, { promised: "7", available: "-2" });
    await openCard();

    expect(card()).toHaveTextContent("Impegnato: 7 pz");
    expect(card()).toHaveTextContent("Disponibile: -2 pz");
  });

  it("leaves them out of the card otherwise", async () => {
    await openCard();

    expect(card()).not.toHaveTextContent("Impegnato");
  });
});

describe("stock list", () => {
  it("shows quantities, minimums and state badges, marked in the navigation", async () => {
    vi.spyOn(window, "matchMedia").mockImplementation((query) =>
      Object.assign(new EventTarget(), {
        matches: query === "" || query.startsWith("(min-width"),
        media: query,
        onchange: null,
        addListener: () => undefined,
        removeListener: () => undefined,
      }),
    );

    await openList();

    expect(document.title).toBe("Magazzino · NoFreeLunch");
    expect(
      within(screen.getByRole("navigation", { name: "Sezioni" })).getByRole("link", {
        name: "Magazzino",
      }),
    ).toHaveAttribute("aria-current", "page");
    const [screw, nut, washer] = rows(screen.getByRole("table"));
    expect(screw).toHaveTextContent("-2 pz0 pz5 pz3 pzSotto zero");
    expect(screw).not.toHaveTextContent("Sotto scorta");
    expect(nut).toHaveTextContent("1 pz0 pz5 pz4 pzSotto scorta");
    expect(washer).toHaveTextContent("7,5 kg");
    expect(washer).not.toHaveTextContent("Sotto");
    expect(screen.queryByRole("link", { name: /Nuovo/ })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Apri la riga 1" })).toHaveAttribute(
      "href",
      "/products/1",
    );
    expect(server.queries[0]).toBe(
      "?status=active&below_minimum=false&sort=name&direction=asc&page=1&page_size=20",
    );
  });

  it("keeps the filter in the address, and clears it when nothing matches", async () => {
    const user = userEvent.setup();
    server.levels = [level(3)];
    const { router } = await openList();

    await user.click(screen.getByRole("switch", { name: "Solo sotto la scorta minima" }));
    expect(router.state.location.search).toBe("?below_minimum=true");
    await screen.findByRole("heading", { name: "Nessun risultato" });
    expect(server.queries.at(-1)).toContain("below_minimum=true");

    await user.click(screen.getByRole("button", { name: "Azzera ricerca e filtro" }));
    expect(router.state.location.search).toBe("");
    expect(screen.getByRole("switch", { name: "Solo sotto la scorta minima" })).not.toBeChecked();
  });

  it("reads the filter from the address and sorts by quantity", async () => {
    const user = userEvent.setup();
    const { router } = await openList("/stock?below_minimum=true");
    expect(screen.getByRole("switch", { name: "Solo sotto la scorta minima" })).toBeChecked();

    await user.click(screen.getByRole("columnheader", { name: /Giacenza/ }));

    expect(router.state.location.search).toBe("?sort=on_hand&below_minimum=true");
  });

  it("explains which products appear and links to them", async () => {
    server.levels = [];

    await openList();

    expect(
      screen.getByRole("heading", { name: "Nessun prodotto a magazzino" }),
    ).toBeInTheDocument();
    expect(screen.getByText(/Gestisci il magazzino/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Vai ai prodotti" })).toHaveAttribute(
      "href",
      "/products",
    );
  });

  it("is translated in English", async () => {
    await i18n.changeLanguage("en");
    await openList();

    expect(screen.getByRole("heading", { level: 2, name: "Stock" })).toBeInTheDocument();
    expect(
      screen.getByRole("switch", { name: "Only below the minimum quantity" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: /On hand/ })).toBeInTheDocument();
  });
});

describe("stock card", () => {
  it("is absent for a product that is not tracked", async () => {
    server.product = product({ track_stock: false });

    testRoutes(routes, "/products/1");
    await screen.findByRole("form", { name: "Scheda prodotto" });

    expect(screen.queryByRole("region", { name: "Magazzino" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Nuovo movimento" })).not.toBeInTheDocument();
  });

  it("shows the quantity, the minimum, the alert, the badge and the history", async () => {
    server.level = level(1, {
      on_hand: "-2",
      minimum_quantity: "3",
      below_minimum: true,
      below_zero: true,
    });
    server.movements = [movement(1, { kind: "unload", quantity: "-12" })];

    await openCard();

    expect(card()).toHaveTextContent("Giacenza: -2 pz");
    expect(card()).toHaveTextContent("Scorta minima: 3 pz");
    expect(within(card()).getByText("Sotto scorta")).toBeInTheDocument();
    expect(within(card()).getByRole("alert")).toHaveTextContent(
      "La giacenza è sotto zero: manca un carico o serve una rettifica.",
    );
    const [first] = rows(within(card()).getByRole("table"));
    expect(first).toHaveTextContent(/01\/03\/2026Registrato il .*ScaricoMotivo 1-12/);
  });

  it("shows neither minimum nor alert when there is nothing to say", async () => {
    server.level = level(1);

    await openCard();

    expect(card()).not.toHaveTextContent("Scorta minima");
    expect(within(card()).queryByRole("alert")).not.toBeInTheDocument();
    expect(card()).toHaveTextContent("Nessun movimento");
  });

  it("pages the history and goes back to the first page after a movement", async () => {
    const user = userEvent.setup();
    server.movements = Array.from({ length: MANY }, (_, index) => movement(MANY - index));
    await openCard();

    await user.click(within(card()).getByRole("button", { name: "Pagina 2" }));
    await within(card()).findByText("Motivo 5");
    await openDialog(user);
    await user.type(quantity(), "3");
    await user.click(record());

    await closed();
    await waitFor(() => {
      expect(rows(within(card()).getByRole("table"))[0]).toHaveTextContent("Carico3");
    });
    expect(card()).toHaveTextContent("Giacenza: 8 pz");
  });

  it("is translated in English", async () => {
    await i18n.changeLanguage("en");
    const user = userEvent.setup();
    testRoutes(routes, "/products/1");

    const button = await screen.findByRole("button", { name: "New movement" });
    await waitFor(() => {
      expect(button).toBeEnabled();
    });
    await user.click(button);

    const english = screen.getByRole("dialog", { name: "New movement" });
    expect(within(english).getByRole("radio", { name: "Unload" })).toBeInTheDocument();
    expect(english).toHaveTextContent("A recorded movement cannot be edited or deleted.");
  });
});

describe("movement dialog", () => {
  it("records a load, closes, refreshes, announces it and returns the focus", async () => {
    const user = userEvent.setup();
    await openCard();
    await openDialog(user);
    expect(date()).toHaveValue(today());
    expect(dialog()).toHaveTextContent("Un movimento registrato non si può modificare");

    await user.type(quantity(), "10,5");
    fireEvent.change(date(), { target: { value: "2026-03-02" } });
    await user.click(record());

    await closed();
    expect(server.sent).toEqual([
      { kind: "load", date: "2026-03-02", quantity: "10.5", reason: "" },
    ]);
    await waitFor(() => {
      expect(card()).toHaveTextContent("Giacenza: 15,5 pz");
    });
    await waitFor(() => {
      expect(rows(within(card()).getByRole("table"))[0]).toHaveTextContent("Carico10,5");
    });
    expect(within(card()).getByText("Movimento salvato")).toHaveAttribute("role", "status");
    expect(addButton()).toHaveFocus();
  });

  it("records an unload", async () => {
    const user = userEvent.setup();
    await openCard();
    await openDialog(user, "Scarico");

    await user.type(quantity(), "2{Enter}");

    await closed();
    expect(server.sent[0]).toMatchObject({ kind: "unload", quantity: "2" });
  });

  it("records a correction with a minus, asking for its reason", async () => {
    const user = userEvent.setup();
    await openCard();
    await openDialog(user, "Rettifica");
    expect(quantity()).toHaveAccessibleDescription(
      "La rettifica aggiunge questa quantità; con il meno davanti la toglie.",
    );
    expect(quantity()).toHaveAttribute("inputmode", "text");

    await user.type(quantity(), "-1,5{Enter}");
    expect(reason()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(reason()).toHaveFocus();
    expect(server.sent).toEqual([]);
    await user.type(reason(), "Conta di magazzino{Enter}");

    await closed();
    expect(server.sent[0]).toMatchObject({
      kind: "correction",
      quantity: "-1.5",
      reason: "Conta di magazzino",
    });
  });

  it("refuses a minus on a load, a zero, an empty date and a long reason", async () => {
    const user = userEvent.setup();
    await openCard();
    await openDialog(user);
    expect(quantity()).toHaveAttribute("inputmode", "decimal");

    await user.type(quantity(), "-1");
    fireEvent.change(date(), { target: { value: "" } });
    await user.click(reason());
    await user.paste("a".repeat(201));
    await user.click(record());

    expect(quantity()).toHaveAccessibleDescription("Valore non valido.");
    expect(date()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(reason()).toHaveAccessibleDescription("Il testo è troppo lungo.");
    await user.clear(quantity());
    await user.type(quantity(), "0{Enter}");
    expect(quantity()).toHaveAccessibleDescription("Valore non valido.");
    expect(server.sent).toEqual([]);
  });

  it("shows a refused unload at the quantity and can send again", async () => {
    const user = userEvent.setup();
    server.write = () => refused("body.quantity", "stock_too_low");
    await openCard();
    await openDialog(user, "Scarico");

    await user.type(quantity(), "99{Enter}");

    await waitFor(() => {
      expect(quantity()).toHaveAccessibleDescription("Giacenza insufficiente.");
    });
    expect(quantity()).toHaveFocus();
    expect(within(dialog()).queryByRole("alert")).not.toBeInTheDocument();
    server.write = null;
    await user.clear(quantity());
    await user.type(quantity(), "1{Enter}");
    await closed();
    expect(server.sent).toHaveLength(2);
  });

  it("shows a movement that was stored although the answer failed", async () => {
    const user = userEvent.setup();
    server.write = () => {
      server.movements = [movement(1, { reason: "Arrivata comunque" })];
      return Promise.resolve(Response.error());
    };
    await openCard();
    await openDialog(user);

    await user.type(quantity(), "1{Enter}");

    expect(await within(dialog()).findByRole("alert")).toBeInTheDocument();
    expect(await screen.findByText("Arrivata comunque")).toBeInTheDocument();
  });

  it("says which dates are allowed", async () => {
    const user = userEvent.setup();
    server.write = () => refused("body.date", "out_of_range");
    await openCard();
    await openDialog(user);

    await user.type(quantity(), "1{Enter}");

    await waitFor(() => {
      expect(date()).toHaveAccessibleDescription(
        "La data deve essere compresa tra il 1° gennaio 2000 e oggi.",
      );
    });
  });

  it("shows a failure that belongs to no field", async () => {
    const user = userEvent.setup();
    server.write = () => Promise.resolve(problem(INTERNAL, "internal_error"));
    await openCard();
    await openDialog(user);

    await user.type(quantity(), "1{Enter}");

    expect(await within(dialog()).findByRole("alert")).toHaveTextContent(
      "Errore interno del server.",
    );
  });

  it("records once on a double click and stays open while sending", async () => {
    const user = userEvent.setup();
    let release: (response: Response) => void = () => undefined;
    server.write = () =>
      new Promise((resolve) => {
        release = resolve;
      });
    await openCard();
    await openDialog(user);
    await user.type(quantity(), "1");

    await user.dblClick(record());
    await user.keyboard("{Escape}");

    expect(dialog()).toBeInTheDocument();
    expect(server.sent).toHaveLength(1);
    await act(async () => {
      release(Response.json(server.level, { status: CREATED }));
      await Promise.resolve();
    });
    await closed();
    expect(server.sent).toHaveLength(1);
  });

  it("closes at once when nothing was typed", async () => {
    const user = userEvent.setup();
    await openCard();
    await openDialog(user);

    await user.click(within(dialog()).getByRole("button", { name: "Chiudi" }));

    await closed();
    expect(addButton()).toHaveFocus();
    expect(within(card()).queryByText("Movimento salvato")).not.toBeInTheDocument();
  });

  it("asks before closing with input, keeping the unsaved product form", async () => {
    const user = userEvent.setup();
    await openCard();
    const name = screen.getByRole("textbox", { name: /^Nome/ });
    await user.type(name, " lunga");
    await openDialog(user);
    await user.type(quantity(), "4");

    await user.keyboard("{Escape}");
    const question = screen.getByRole("dialog", { name: "Modifiche non salvate" });
    await user.click(within(question).getByRole("button", { name: "Resta" }));
    expect(quantity()).toHaveValue("4");
    expect(quantity()).toHaveFocus();
    await user.keyboard("{Escape}");
    await user.click(screen.getByRole("button", { name: "Abbandona modifiche" }));

    await closed();
    expect(name).toHaveValue("Vite lunga");
    expect(addButton()).toHaveFocus();
    expect(server.sent).toEqual([]);
  });

  it("does not touch the unsaved product form when it records", async () => {
    const user = userEvent.setup();
    await openCard();
    const name = screen.getByRole("textbox", { name: /^Nome/ });
    await user.type(name, " lunga");
    await openDialog(user);

    await user.type(quantity(), "4{Enter}");

    await closed();
    await waitFor(() => {
      expect(card()).toHaveTextContent("Giacenza: 9 pz");
    });
    expect(name).toHaveValue("Vite lunga");
    expect(screen.getByRole("button", { name: "Salva" })).toHaveAttribute("aria-disabled", "false");
  });

  it("warns about leaving the page while it holds input", async () => {
    const user = userEvent.setup();
    const { router } = await openCard();
    await openDialog(user);
    expect(unload()).toBe(false);

    await user.type(quantity(), "4");
    expect(unload()).toBe(true);
    await act(() => router.navigate("/stock"));

    expect(screen.getByRole("dialog", { name: "Modifiche non salvate" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/products/1");
  });
});

describe("stock history of invoices", () => {
  it("names sales and their cancellation with a link, and cannot record them", async () => {
    const user = userEvent.setup();
    const sold = { invoice_id: 7, invoice_number: 12, invoice_year: 2026, reason: "" };
    server.movements = [
      movement(1, { ...sold, kind: "sale_cancelled", quantity: "4" }),
      movement(2, { ...sold, kind: "sale", quantity: "-4" }),
    ];

    server.movements.push(
      movement(3, { ...sold, invoice_id: 8, invoice_number: 13, kind: "return", quantity: "1" }),
    );

    testRoutes(routes, "/products/1");

    expect(await screen.findByText("Vendita")).toBeInTheDocument();
    expect(screen.getByText("Reso")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Nota di credito 13/2026" })).toHaveAttribute(
      "href",
      "/invoices/8",
    );
    expect(screen.getByText("Vendita annullata")).toBeInTheDocument();
    const links = screen.getAllByRole("link", { name: "Fattura 12/2026" });
    expect(links).toHaveLength(2);
    expect(links[0]).toHaveAttribute("href", "/invoices/7");

    await user.click(await screen.findByRole("button", { name: "Nuovo movimento" }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).queryByText(/Vendita/)).not.toBeInTheDocument();
  });
});

describe("movements of a document with a marked number", () => {
  it("names the invoice and the credit note with their marks", async () => {
    const sold = { invoice_id: 7, invoice_number: 12, invoice_year: 2026, reason: "" };
    server.movements = [
      movement(1, { ...sold, kind: "sale", quantity: "-4", invoice_number_mark: "bis" }),
      movement(2, { ...sold, invoice_id: 8, kind: "return", invoice_number_mark: "E bis" }),
    ];

    testRoutes(routes, "/products/1");

    expect(await screen.findByRole("link", { name: "Fattura 12/bis/2026" })).toHaveAttribute(
      "href",
      "/invoices/7",
    );
    expect(screen.getByRole("link", { name: "Nota di credito 12/E bis/2026" })).toHaveAttribute(
      "href",
      "/invoices/8",
    );
  });
});
