import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { NEW_PRODUCT } from "./product";
import type { Product } from "./product";

type ProductInput = components["schemas"]["ProductInput"];
type ManagedVatRate = components["schemas"]["ManagedVatRate"];

const CREATED = 201;
const NOT_FOUND = 404;
const CONFLICT = 409;
const UNPROCESSABLE = 422;
const INTERNAL = 500;

const rate = (
  id: number,
  percentage: string,
  change: Partial<ManagedVatRate> = {},
): ManagedVatRate => ({
  id,
  percentage,
  description: `Aliquota ${percentage}`,
  exemption_reason: "",
  archived: false,
  default: false,
  version: 1,
  ...change,
});

const reduced = rate(1, "10");
const ordinary = rate(2, "22", { default: true });
const old = rate(3, "8.25", { description: "Vecchia", archived: true });

const product = (id: number, change: Partial<Product> = {}): Product => ({
  ...NEW_PRODUCT,
  id,
  code: `P${String(id)}`,
  name: `Prodotto ${String(id)}`,
  unit: "pz",
  net_unit_price: "12.50",
  vat_rate: ordinary,
  minimum_quantity: null,
  version: 1,
  ...change,
});

const server = {
  products: [] as Product[],
  rates: [] as ManagedVatRate[],
  queries: [] as string[],
  sent: [] as { method: string; path: string; body: ProductInput | null }[],
  write: null as (() => Response) | null,
  ratesFailing: false,
};

const problem = (status: number, code: string, errors: unknown = null): Response =>
  Response.json({ title: "x", status, code, errors }, { status });

const invalidField = (location: string, code: string): Response =>
  problem(UNPROCESSABLE, "validation_failed", [{ location, code }]);

const list = (url: URL): Response => {
  server.queries.push(url.search);
  const search = (url.searchParams.get("search") ?? "").toLowerCase();
  const status = url.searchParams.get("status");
  const found = server.products.filter(
    (item) =>
      `${item.code} ${item.name}`.toLowerCase().includes(search) &&
      (status === "all" || item.archived === (status === "archived")),
  );
  return Response.json({ items: found, total: found.length });
};

const stored = (body: ProductInput, id: number, version: number): Product => ({
  id,
  code: body.code,
  name: body.name,
  description: body.description,
  unit: body.unit,
  net_unit_price: body.net_unit_price,
  vat_rate: [...server.rates, old].find((item) => item.id === body.vat_rate_id) ?? ordinary,
  kind: body.kind,
  track_stock: body.track_stock,
  minimum_quantity: body.minimum_quantity,
  archived: false,
  version,
});

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  if (url.pathname === "/api/v1/vat-rates") {
    return server.ratesFailing
      ? problem(INTERNAL, "internal_error")
      : Response.json({ items: server.rates });
  }
  if (!url.pathname.startsWith("/api/v1/products")) {
    return Response.json({ version: "1.2.3" });
  }
  if (url.pathname === "/api/v1/products" && request.method === "GET") {
    return list(url);
  }
  const [, , , , id, action] = url.pathname.split("/");
  const found = server.products.find((item) => String(item.id) === id);
  if (action === "stock" && found !== undefined) {
    return Response.json({
      id: found.id,
      code: found.code,
      name: found.name,
      unit: found.unit,
      on_hand: "0",
      minimum_quantity: found.minimum_quantity,
      below_minimum: false,
      below_zero: false,
      archived: false,
    });
  }
  if (action === "stock-movements") {
    return Response.json({ items: [], total: 0 });
  }
  if (request.method === "GET") {
    return found === undefined ? problem(NOT_FOUND, "not_found") : Response.json(found);
  }
  const body = action === undefined ? ((await request.json()) as ProductInput) : null;
  server.sent.push({ method: request.method, path: url.pathname, body });
  if (server.write !== null) {
    return server.write();
  }
  let next: Product;
  if (body === null) {
    if (found === undefined) {
      return problem(NOT_FOUND, "not_found");
    }
    next = { ...found, archived: action === "archive", version: found.version + 1 };
  } else if (request.method === "POST") {
    next = stored(body, server.products.length + 1, 1);
  } else {
    if (found === undefined || body.version !== found.version) {
      return problem(CONFLICT, "outdated");
    }
    next = stored(body, found.id, found.version + 1);
  }
  server.products = [...server.products.filter((item) => item.id !== next.id), next];
  return Response.json(next, {
    status: request.method === "POST" && !action ? CREATED : undefined,
  });
};

const stubbedMedia = window.matchMedia.bind(window);

const wide = (matches: boolean): void => {
  vi.spyOn(window, "matchMedia").mockImplementation((query) =>
    Object.assign(stubbedMedia(query), {
      matches: query === "" || (matches && query.startsWith("(min-width")),
    }),
  );
};

const field = (name: string | RegExp): HTMLElement => screen.getByRole("textbox", { name });
const combobox = (name: RegExp): HTMLElement => screen.getByRole("combobox", { name });
const code = (): HTMLElement => field(/^Codice/);
const nameField = (): HTMLElement => field(/^Nome/);
const price = (): HTMLElement => field("Prezzo unitario netto");
const vatRate = (): HTMLElement => combobox(/^Aliquota IVA/);
const saveButton = (): HTMLElement => screen.getByRole("button", { name: "Salva" });
const rows = (): HTMLElement[] => within(screen.getByRole("table")).getAllByRole("row").slice(1);
const headers = (): string[] =>
  screen.getAllByRole("columnheader").map((header) => header.textContent);

const openList = async (path = "/products"): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, path);
  await screen.findByRole("searchbox");
  await waitFor(() => {
    expect(server.queries.length).toBeGreaterThan(0);
  });
  await act(() => new Promise((resolve) => setTimeout(resolve)));
  return result;
};

const openRecord = async (path: string): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, path);
  await screen.findByRole("form", { name: "Scheda prodotto" });
  return result;
};

const saved = async (): Promise<void> => {
  await waitFor(() => {
    expect(screen.getByText("Salvato")).toBeInTheDocument();
  });
};

const pick = async (user: UserEvent, option: string): Promise<void> => {
  await user.click(vatRate());
  await user.click(screen.getByRole("option", { name: option }));
};

const options = async (user: UserEvent): Promise<string[]> => {
  await user.click(vatRate());
  return screen.getAllByRole("option").map((option) => option.textContent);
};

const fill = async (user: UserEvent): Promise<void> => {
  await user.type(code(), "A1");
  await user.type(nameField(), "Vite");
  await user.type(price(), "0,0125");
};

beforeEach(() => {
  server.products = [
    product(1, { code: "A1", name: "Vite" }),
    product(2, { code: "B2", name: "Montaggio", kind: "service", archived: true }),
  ];
  server.rates = [reduced, ordinary];
  server.queries = [];
  server.sent = [];
  server.write = null;
  server.ratesFailing = false;
  wide(true);
  vi.mocked(fetch).mockImplementation((input) => {
    if (!(input instanceof Request)) {
      throw new TypeError("unexpected input");
    }
    return respond(input);
  });
});

describe("product list", () => {
  it("shows the active products, marked in the navigation", async () => {
    await openList();

    expect(screen.getByRole("heading", { level: 2, name: "Prodotti" })).toBeInTheDocument();
    expect(document.title).toBe("Prodotti · NoFreeLunch");
    const navigation = screen.getByRole("navigation", { name: "Sezioni" });
    expect(within(navigation).getByRole("link", { name: "Prodotti" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(headers()).toEqual(["Codice", "Nome", "Tipo", "Unità", "Prezzo netto", "IVA", "Azioni"]);
    expect(rows()).toHaveLength(1);
    expect(rows()[0]).toHaveTextContent(/A1ViteBenepz12,50\s€22%/);
    expect(screen.getByRole("link", { name: "Apri la riga 1" })).toHaveAttribute(
      "href",
      "/products/1",
    );
    expect(server.queries[0]).toBe("?status=active&sort=name&direction=asc&page=1&page_size=20");
  });

  it("shows only code, name and price on a narrow screen", async () => {
    wide(false);

    await openList();

    expect(headers()).toEqual(["Codice", "Nome", "Prezzo netto", "Azioni"]);
  });

  it("searches, badges the archived ones among all and sorts", async () => {
    const user = userEvent.setup();
    const { router } = await openList();

    await user.type(
      screen.getByRole("searchbox", { name: "Cerca per codice, nome o descrizione" }),
      "mon",
    );
    await screen.findByRole("heading", { name: "Nessun risultato" });
    await user.click(screen.getByRole("radio", { name: "Tutti" }));
    await waitFor(() => {
      expect(rows()[0]).toHaveTextContent("MontaggioArchiviatoServizio");
    });

    await user.click(screen.getByRole("columnheader", { name: /Prezzo netto/ }));
    expect(router.state.location.search).toBe("?search=mon&status=all&sort=net_unit_price");
    await user.click(screen.getByRole("columnheader", { name: /Codice/ }));
    await waitFor(() => {
      expect(server.queries.at(-1)).toContain("sort=code&direction=asc");
    });
  });

  it("invites to create the first product", async () => {
    server.products = [];

    await openList();

    expect(screen.getByRole("heading", { name: "Nessun prodotto attivo" })).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: "Nuovo prodotto" })).toHaveLength(2);
  });
});

describe("new product", () => {
  it("starts with the default rate, also when it is not the ordinary one", async () => {
    server.rates = [
      { ...reduced, default: true },
      { ...ordinary, default: false },
    ];

    await openRecord("/products/new");

    expect(vatRate()).toHaveValue("10% - Aliquota 10");
  });

  it("starts with the new default after it changed elsewhere", async () => {
    const { router } = await openRecord("/products/new");
    expect(vatRate()).toHaveValue("22% - Aliquota 22");
    await act(() => router.navigate("/products"));
    await screen.findByRole("searchbox");
    server.rates = [
      { ...reduced, default: true },
      { ...ordinary, default: false },
    ];

    await act(() => router.navigate("/products/new"));

    expect(await screen.findByRole("combobox", { name: /^Aliquota IVA/ })).toHaveValue(
      "10% - Aliquota 10",
    );
  });

  it("starts without a rate when none is the default", async () => {
    server.rates = [reduced, { ...ordinary, default: false }];

    await openRecord("/products/new");

    expect(vatRate()).toHaveValue("");
  });

  it("creates one with the default rate preselected and stays on its record", async () => {
    const user = userEvent.setup();
    const { router } = await openRecord("/products/new");
    expect(document.title).toBe("Nuovo prodotto · Prodotti · NoFreeLunch");
    expect(vatRate()).toHaveValue("22% - Aliquota 22");
    expect(screen.getByRole("radio", { name: "Bene" })).toBeChecked();

    await fill(user);
    await user.click(combobox(/^Unità di misura/));
    await user.click(screen.getByRole("option", { name: "kg" }));
    await user.click(screen.getByRole("switch", { name: "Gestisci il magazzino" }));
    await user.click(saveButton());

    await saved();
    expect(router.state.location.pathname).toBe("/products/3");
    expect(router.state.historyAction).toBe("REPLACE");
    expect(price()).toHaveValue("0,0125");
    expect(screen.getByRole("button", { name: "Archivia" })).toBeEnabled();
    expect(server.sent[0]?.body).toEqual({
      code: "A1",
      name: "Vite",
      description: "",
      unit: "kg",
      net_unit_price: "0.0125",
      vat_rate_id: 2,
      kind: "goods",
      track_stock: true,
      minimum_quantity: null,
      version: 0,
    });
  });

  it("opens an empty form after a create, and the created record's own data when going back", async () => {
    const user = userEvent.setup();
    const { router } = await openRecord("/products/new");
    await fill(user);
    await user.click(saveButton());
    await saved();

    await act(() => router.navigate("/products"));
    await user.click(await screen.findByRole("link", { name: "Nuovo prodotto" }));
    const name = await screen.findByRole("textbox", { name: /^Nome/ });
    expect(name).toHaveValue("");
    await user.type(name, "Scartato");
    await act(() => router.navigate(-2));
    await user.click(await screen.findByRole("button", { name: "Abbandona modifiche" }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/products/3");
    });
    await waitFor(() => {
      expect(nameField()).toHaveValue("Vite");
    });
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("sends a service without stock tracking", async () => {
    const user = userEvent.setup();
    await openRecord("/products/new");
    await fill(user);
    await user.click(screen.getByRole("switch", { name: "Gestisci il magazzino" }));

    await user.click(screen.getByRole("radio", { name: "Servizio" }));
    expect(screen.queryByRole("switch")).not.toBeInTheDocument();
    await user.click(saveButton());

    await saved();
    expect(server.sent[0]?.body).toMatchObject({ kind: "service", track_stock: false });
  });

  it("checks the required fields and the price before sending", async () => {
    const user = userEvent.setup();
    server.rates = [reduced];
    await openRecord("/products/new");
    expect(vatRate()).toHaveValue("");

    await user.type(price(), "1,23456{Enter}");

    expect(code()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(code()).toHaveFocus();
    expect(nameField()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(price()).toHaveAccessibleDescription("Valore non valido.");
    expect(vatRate()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(server.sent).toEqual([]);
  });

  it("shows a taken code at its field", async () => {
    const user = userEvent.setup();
    server.write = () => invalidField("body.code", "already_used");
    const { router } = await openRecord("/products/new");

    await fill(user);
    await user.click(saveButton());

    await waitFor(() => {
      expect(code()).toHaveAccessibleDescription("Valore già usato.");
    });
    expect(code()).toHaveFocus();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/products/new");
  });

  it("drops a rate the server refuses and asks for another", async () => {
    const user = userEvent.setup();
    server.write = () => {
      server.rates = [reduced];
      return invalidField("body.vat_rate_id", "invalid");
    };
    await openRecord("/products/new");
    await fill(user);

    await user.click(saveButton());

    await waitFor(() => {
      expect(vatRate()).toHaveValue("");
    });
    expect(vatRate()).toHaveAccessibleDescription("Valore non valido.");
    await user.click(saveButton());
    expect(vatRate()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(server.sent).toHaveLength(1);
  });

  it("links to the settings when no rate is active", async () => {
    server.rates = [];

    await openRecord("/products/new");

    expect(screen.getByText(/Non ci sono aliquote IVA attive/)).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Gestisci le aliquote nelle impostazioni" }),
    ).toHaveAttribute("href", "/settings/vat-rates");
  });

  it("offers to retry when the rates cannot be loaded", async () => {
    const user = userEvent.setup();
    server.ratesFailing = true;
    testRoutes(routes, "/products/new");
    expect(await screen.findByRole("button", { name: "Riprova" })).toBeInTheDocument();
    expect(screen.queryByRole("form")).not.toBeInTheDocument();

    server.ratesFailing = false;
    await user.click(screen.getByRole("button", { name: "Riprova" }));

    expect(await screen.findByRole("form", { name: "Scheda prodotto" })).toBeInTheDocument();
  });
});

describe("product record", () => {
  it("keeps the stock card after the cards of the form and outside it", async () => {
    server.products = [product(1, { name: "Vite", track_stock: true })];
    await openRecord("/products/1");
    const form = screen.getByRole("form", { name: "Scheda prodotto" });
    await screen.findByRole("region", { name: "Magazzino" });

    expect(screen.getAllByRole("heading", { level: 3 }).map((card) => card.textContent)).toEqual([
      "Dati",
      "Prezzo",
      "Magazzino",
    ]);
    expect(within(form).queryByRole("region", { name: "Magazzino" })).not.toBeInTheDocument();
  });

  it("edits a product", async () => {
    const user = userEvent.setup();
    await openRecord("/products/1");
    expect(screen.getByRole("heading", { level: 2, name: "Vite" })).toBeInTheDocument();
    expect(document.title).toBe("Vite · Prodotti · NoFreeLunch");
    expect(price()).toHaveValue("12,50");
    expect(await options(user)).toEqual(["10% - Aliquota 10", "22% - Aliquota 22"]);

    await user.click(screen.getByRole("option", { name: "10% - Aliquota 10" }));
    await user.clear(price());
    await user.type(price(), "1.250,5");
    await user.click(saveButton());

    await saved();
    expect(server.sent[0]?.path).toBe("/api/v1/products/1");
    expect(server.sent[0]?.body).toMatchObject({
      net_unit_price: "1250.5",
      vat_rate_id: 1,
      version: 1,
    });
  });

  it("keeps the archived rate of the product", async () => {
    const user = userEvent.setup();
    server.products = [product(1, { name: "Vite", vat_rate: old })];
    await openRecord("/products/1");
    expect(vatRate()).toHaveValue("8,25% - Vecchia (archiviata)");
    expect(await options(user)).toEqual([
      "10% - Aliquota 10",
      "22% - Aliquota 22",
      "8,25% - Vecchia (archiviata)",
    ]);
    await user.keyboard("{Escape}");

    await user.type(nameField(), "!");
    await user.click(saveButton());

    await saved();
    expect(server.sent[0]?.body).toMatchObject({ vat_rate_id: 3 });
    await pick(user, "22% - Aliquota 22");
    await user.click(saveButton());
    await saved();
    expect(await options(user)).toEqual(["10% - Aliquota 10", "22% - Aliquota 22"]);
  });

  it("says that the product changed in the meantime", async () => {
    const user = userEvent.setup();
    server.write = () => problem(CONFLICT, "outdated");
    await openRecord("/products/1");

    await user.type(nameField(), "!{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent("modificati nel frattempo");
    server.products = [product(1, { name: "Bullone", version: 2 })];
    await user.click(screen.getByRole("button", { name: "Ricarica" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Ricarica" }));
    await waitFor(() => {
      expect(nameField()).toHaveValue("Bullone");
    });
  });

  it("archives and restores", async () => {
    const user = userEvent.setup();
    await openRecord("/products/1");

    await user.click(screen.getByRole("button", { name: "Archivia" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Archivia" }));
    await user.click(await screen.findByRole("button", { name: "Ripristina" }));
    await screen.findByRole("button", { name: "Archivia" });

    expect(server.sent.map(({ path }) => path)).toEqual([
      "/api/v1/products/1/archive",
      "/api/v1/products/1/restore",
    ]);
  });

  it("says that a product does not exist", async () => {
    testRoutes(routes, "/products/99");

    expect(
      await screen.findByRole("heading", { name: "Prodotto non trovato" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Torna all'elenco" })).toHaveAttribute(
      "href",
      "/products",
    );
  });

  it("is translated in English and writes the price with a point", async () => {
    await i18n.changeLanguage("en");
    testRoutes(routes, "/products/1");

    expect(await screen.findByRole("textbox", { name: "Net unit price" })).toHaveValue("12.50");
    expect(screen.getByRole("switch", { name: "Track stock" })).not.toBeChecked();
    expect(screen.getByRole("heading", { level: 3, name: "Price" })).toBeInTheDocument();
  });
});

const minimum = (): HTMLElement | null => screen.queryByRole("textbox", { name: "Scorta minima" });
const tracking = (): HTMLElement => screen.getByRole("switch", { name: "Gestisci il magazzino" });
const IN_USE =
  "Ci sono movimenti di magazzino: il prodotto deve restare un bene con il magazzino gestito.";

describe("product minimum quantity", () => {
  it("appears only for tracked goods and sends what is typed, empty as none", async () => {
    const user = userEvent.setup();
    await openRecord("/products/new");
    await fill(user);
    expect(minimum()).not.toBeInTheDocument();

    await user.click(tracking());
    expect(minimum()).toHaveValue("");
    await user.type(screen.getByRole("textbox", { name: "Scorta minima" }), "2,5");
    await user.click(saveButton());

    await saved();
    expect(server.sent[0]?.body).toMatchObject({ track_stock: true, minimum_quantity: "2.5" });
    await user.clear(screen.getByRole("textbox", { name: "Scorta minima" }));
    await user.click(saveButton());
    await saved();
    expect(server.sent[1]?.body).toMatchObject({ minimum_quantity: null });
  });

  it("sends no minimum when the product is not tracked", async () => {
    const user = userEvent.setup();
    server.products = [product(1, { track_stock: true, minimum_quantity: "4" })];
    await openRecord("/products/1");
    expect(minimum()).toHaveValue("4");

    await user.click(tracking());
    expect(minimum()).not.toBeInTheDocument();
    await user.click(saveButton());

    await saved();
    expect(server.sent[0]?.body).toMatchObject({ track_stock: false, minimum_quantity: null });
  });

  it("refuses a negative or too precise minimum before sending", async () => {
    const user = userEvent.setup();
    server.products = [product(1, { track_stock: true })];
    await openRecord("/products/1");

    await user.clear(screen.getByRole("textbox", { name: "Scorta minima" }));
    await user.type(screen.getByRole("textbox", { name: "Scorta minima" }), "-1{Enter}");

    expect(minimum()).toHaveAccessibleDescription("Valore non valido.");
    expect(server.sent).toEqual([]);
  });

  it("explains at the switch why tracking cannot be turned off", async () => {
    const user = userEvent.setup();
    server.products = [product(1, { track_stock: true })];
    server.write = () => invalidField("body.track_stock", "in_use");
    await openRecord("/products/1");

    await user.click(tracking());
    await user.click(saveButton());

    await waitFor(() => {
      expect(tracking()).toHaveAccessibleDescription(IN_USE);
    });
    expect(tracking()).toHaveFocus();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("explains at the kind why a tracked product cannot become a service", async () => {
    const user = userEvent.setup();
    server.products = [product(1, { track_stock: true })];
    server.write = () => invalidField("body.track_stock", "in_use");
    await openRecord("/products/1");

    await user.click(screen.getByRole("radio", { name: "Servizio" }));
    await user.click(saveButton());

    const kind = screen.getByRole("radiogroup", { name: "Tipo" });
    await waitFor(() => {
      expect(kind).toHaveAccessibleDescription(IN_USE);
    });
    expect(screen.getByRole("radio", { name: "Servizio" })).toHaveFocus();
    await user.click(screen.getByRole("radio", { name: "Bene" }));
    expect(tracking()).not.toHaveAccessibleDescription(IN_USE);
    expect(screen.queryByText(IN_USE)).not.toBeInTheDocument();
  });
});
