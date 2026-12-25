import { focusManager } from "@tanstack/react-query";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { NEW_CUSTOMER } from "./customer";
import type { Customer } from "./customer";

type CustomerInput = components["schemas"]["CustomerInput"];
type PaymentTerm = components["schemas"]["PaymentTerm"];

const OK = 200;
const CREATED = 201;
const NOT_FOUND = 404;
const CONFLICT = 409;
const UNPROCESSABLE = 422;
const FAILED = 500;
const PAGE_SIZE = 20;
const MANY = 25;

const customer = (id: number, change: Partial<Customer> = {}): Customer => ({
  ...NEW_CUSTOMER,
  id,
  name: `Cliente ${String(id)}`,
  vat_number: "00000000000",
  address: {
    ...NEW_CUSTOMER.address,
    street: "Via di Prova 1",
    postal_code: "00000",
    city: "Città Esempio",
  },
  email: "info@example.com",
  phone: "000 000000",
  version: 1,
  ...change,
});

const term = (id: number, days: number, change: Partial<PaymentTerm> = {}): PaymentTerm => ({
  id,
  days,
  end_of_month: false,
  description: `Termine ${String(days)}`,
  default: false,
  archived: false,
  version: 1,
  ...change,
});

const standard = term(1, 30, { default: true });
const long = term(2, 60);
const retired = term(3, 90, { archived: true });

const server = {
  terms: [] as PaymentTerm[],
  termsFailing: false,
  termQueries: [] as string[],
  customers: [] as Customer[],
  queries: [] as string[],
  sent: [] as { method: string; path: string; body: CustomerInput | null }[],
  write: null as (() => Promise<Response>) | null,
  gate: Promise.resolve(),
};

const problem = (status: number, code: string, errors: unknown = null): Response =>
  Response.json({ title: "x", status, code, errors }, { status });

const list = (url: URL): Response => {
  server.queries.push(url.search);
  const search = (url.searchParams.get("search") ?? "").toLowerCase();
  const status = url.searchParams.get("status");
  const found = server.customers.filter(
    (item) =>
      item.name.toLowerCase().includes(search) &&
      (status === "all" || item.archived === (status === "archived")),
  );
  const start = (Number(url.searchParams.get("page")) - 1) * PAGE_SIZE;
  return Response.json({ items: found.slice(start, start + PAGE_SIZE), total: found.length });
};

const replace = (next: Customer): Response => {
  server.customers = server.customers.map((item) => (item.id === next.id ? next : item));
  return Response.json(next);
};

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  if (url.pathname === "/api/v1/payment-terms") {
    server.termQueries.push(url.search);
    return server.termsFailing
      ? problem(FAILED, "internal_error")
      : Response.json({ items: server.terms });
  }
  if (url.pathname.endsWith("/balance")) {
    return Response.json({ invoiced_cents: 0, paid_cents: 0, owed_cents: 0, overdue_cents: 0 });
  }
  if (url.pathname === "/api/v1/orders" || url.pathname === "/api/v1/invoices") {
    return Response.json({ items: [], total: 0 });
  }
  if (!url.pathname.startsWith("/api/v1/customers")) {
    return Response.json({ version: "1.2.3" });
  }
  if (url.pathname === "/api/v1/customers" && request.method === "GET") {
    await server.gate;
    return list(url);
  }
  const [, , , , id, action] = url.pathname.split("/");
  const found = server.customers.find((item) => String(item.id) === id);
  if (request.method === "GET") {
    return found === undefined ? problem(NOT_FOUND, "not_found") : Response.json(found);
  }
  const body = action === undefined ? ((await request.json()) as CustomerInput) : null;
  server.sent.push({ method: request.method, path: url.pathname, body });
  if (server.write !== null) {
    return server.write();
  }
  if (action !== undefined && found !== undefined) {
    return replace({ ...found, archived: action === "archive", version: found.version + 1 });
  }
  if (body === null) {
    return problem(NOT_FOUND, "not_found");
  }
  if (request.method === "POST") {
    const next = {
      ...body,
      id: server.customers.length + 1,
      name: body.name.trim(),
      archived: false,
      version: 1,
    };
    server.customers = [...server.customers, next];
    return Response.json(next, { status: CREATED });
  }
  if (found === undefined || body.version !== found.version) {
    return problem(CONFLICT, "outdated");
  }
  return replace({ ...found, ...body, version: found.version + 1 });
};

const stubbedMedia = window.matchMedia.bind(window);

const wide = (matches: boolean): void => {
  vi.spyOn(window, "matchMedia").mockImplementation((query) =>
    Object.assign(stubbedMedia(query), {
      matches: query === "" || (matches && query.startsWith("(min-width")),
    }),
  );
};

const field = (name: string): HTMLElement => screen.getByRole("textbox", { name });
const searchField = (): HTMLElement =>
  screen.getByRole("searchbox", { name: "Cerca per nome o partita IVA" });
const saveButton = (): HTMLElement => screen.getByRole("button", { name: "Salva" });
const rows = (): HTMLElement[] => within(screen.getByRole("table")).getAllByRole("row").slice(1);
const headers = (): string[] =>
  screen.getAllByRole("columnheader").map((header) => header.textContent);
const heading = (name: string): HTMLElement => screen.getByRole("heading", { level: 2, name });
const writes = (): string[] => server.sent.map(({ method, path }) => `${method} ${path}`);

const terms = (): HTMLElement => screen.getByRole("combobox", { name: "Termini di pagamento" });
const offeredTerms = async (user: UserEvent): Promise<string[]> => {
  await user.click(terms());
  const list = screen.getByRole("listbox", { name: "Termini di pagamento" });
  return within(list)
    .getAllByRole("option")
    .map((option) => option.textContent);
};
const chooseTerm = async (user: UserEvent, name: string): Promise<void> => {
  await user.click(await screen.findByRole("combobox", { name: "Termini di pagamento" }));
  await user.click(screen.getByRole("option", { name }));
};
const combobox = (): HTMLElement => screen.getByRole("combobox", { name: "Paese" });
const fillRequired = async (user: UserEvent): Promise<void> => {
  await user.type(field("Codice fiscale"), "00000000000");
  await user.type(field("Via e numero civico"), "Via di Prova 1");
  await user.type(field("CAP"), "00000");
  await user.type(field("Città"), "Città Esempio");
};

const openList = async (path = "/customers"): Promise<ReturnType<typeof testRoutes>> => {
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
  await screen.findByRole("form", { name: "Scheda cliente" });
  return result;
};

const saved = async (): Promise<void> => {
  await waitFor(() => {
    expect(screen.getByText("Salvato")).toBeInTheDocument();
  });
};

const archive = async (user: UserEvent): Promise<void> => {
  await user.click(screen.getByRole("button", { name: "Archivia" }));
  await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Archivia" }));
  await screen.findByRole("button", { name: "Ripristina" });
};

beforeEach(() => {
  server.customers = [customer(1, { name: "Alfa" }), customer(2, { name: "Beta", archived: true })];
  server.queries = [];
  server.terms = [standard, long, retired];
  server.termsFailing = false;
  server.termQueries = [];
  server.sent = [];
  server.write = null;
  server.gate = Promise.resolve();
  wide(true);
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

describe("customer list", () => {
  it("shows the active customers, marked in the navigation", async () => {
    await openList();

    expect(heading("Clienti")).toBeInTheDocument();
    expect(document.title).toBe("Clienti · NoFreeLunch");
    const navigation = screen.getByRole("navigation", { name: "Sezioni" });
    const links = within(navigation).getAllByRole("link");
    expect(links.map((link) => link.textContent)).toEqual([
      "Home",
      "Clienti",
      "Ordini",
      "Fatture",
      "Prodotti",
      "Magazzino",
      "Impostazioni",
    ]);
    expect(links[1]).toHaveAttribute("aria-current", "page");
    expect(headers()).toEqual(["Nome", "Partita IVA", "Città", "Email", "Telefono", "Azioni"]);
    expect(rows()).toHaveLength(1);
    expect(rows()[0]).toHaveTextContent("Alfa00000000000Città Esempioinfo@example.com000 000000");
    expect(screen.getByRole("link", { name: "Nuovo cliente" })).toHaveAttribute(
      "href",
      "/customers/new",
    );
    expect(screen.getByRole("link", { name: "Apri la riga 1" })).toHaveAttribute(
      "href",
      "/customers/1",
    );
    expect(server.queries[0]).toBe("?status=active&sort=name&direction=asc&page=1&page_size=20");
  });

  it("shows only name and city on a narrow screen", async () => {
    wide(false);

    await openList();

    expect(headers()).toEqual(["Nome", "Città", "Azioni"]);
  });

  it("searches as typed, keeping the focus and one history entry", async () => {
    const user = userEvent.setup();
    server.customers = [customer(1, { name: "Alfa" }), customer(3, { name: "Gamma" })];
    const { router } = await openList("/customers?page=1");

    await user.type(searchField(), "gam");

    await waitFor(() => {
      expect(rows()).toHaveLength(1);
    });
    expect(rows()[0]).toHaveTextContent("Gamma");
    expect(router.state.location.search).toBe("?search=gam");
    expect(router.state.historyAction).toBe("REPLACE");
    expect(searchField()).toHaveFocus();
  });

  it("filters by status, badging the archived ones among all", async () => {
    const user = userEvent.setup();
    const { router } = await openList();
    expect(screen.queryByText("Archiviato")).not.toBeInTheDocument();

    await user.click(screen.getByRole("radio", { name: "Tutti" }));

    await waitFor(() => {
      expect(rows()).toHaveLength(2);
    });
    expect(router.state.location.search).toBe("?status=all");
    expect(rows()[1]).toHaveTextContent("BetaArchiviato");
    expect(rows()[0]).not.toHaveTextContent("Archiviato");

    await user.click(screen.getByRole("radio", { name: "Archiviati" }));
    await waitFor(() => {
      expect(rows()).toHaveLength(1);
    });
    expect(screen.queryByText("Archiviato")).not.toBeInTheDocument();

    await act(() => router.navigate(-1));
    expect(screen.getByRole("radio", { name: "Tutti" })).toBeChecked();
  });

  it("sorts by city and then by name, keeping the old rows while loading", async () => {
    const user = userEvent.setup();
    const { router } = await openList("/customers?page=1");
    let release: () => void = () => undefined;
    server.gate = new Promise((resolve) => {
      release = resolve;
    });

    await user.click(screen.getByRole("columnheader", { name: /Città/ }));

    expect(router.state.location.search).toBe("?sort=city");
    expect(rows()[0]).toHaveTextContent("Alfa");
    release();
    await waitFor(() => {
      expect(server.queries.at(-1)).toContain("sort=city&direction=asc");
    });
    await user.click(screen.getByRole("columnheader", { name: /Nome/ }));
    expect(router.state.location.search).toBe("");
  });

  it("pages, and shows the last page when the page is beyond the end", async () => {
    const user = userEvent.setup();
    server.customers = Array.from({ length: MANY }, (_, index) => customer(index + 1));
    const { router } = await openList();

    await user.click(screen.getByRole("button", { name: "Pagina successiva" }));
    await waitFor(() => {
      expect(rows()).toHaveLength(MANY - PAGE_SIZE);
    });
    expect(router.state.location.search).toBe("?page=2");

    await act(() => router.navigate("/customers?page=9"));

    await waitFor(() => {
      expect(router.state.location.search).toBe("?page=2");
    });
    await waitFor(() => {
      expect(rows()).toHaveLength(MANY - PAGE_SIZE);
    });
  });

  it("invites to create the first customer", async () => {
    server.customers = [];

    await openList();

    expect(screen.getByRole("heading", { name: "Nessun cliente attivo" })).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: "Nuovo cliente" })).toHaveLength(2);
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("offers to clear the filters when nothing matches", async () => {
    const user = userEvent.setup();
    const { router } = await openList("/customers?search=zzz&status=archived&sort=city");

    expect(screen.getByRole("heading", { name: "Nessun risultato" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Azzera ricerca e filtro" }));

    await waitFor(() => {
      expect(rows()).toHaveLength(1);
    });
    expect(searchField()).toHaveValue("");
    expect(router.state.location.search).toBe("?sort=city");
  });
});

describe("new customer", () => {
  it("creates one and stays on its record, saved", async () => {
    const user = userEvent.setup();
    const { router } = await openRecord("/customers/new");
    expect(heading("Nuovo cliente")).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: "Azienda" })).toBeChecked();
    expect(screen.getByRole("combobox", { name: "Paese" })).toHaveDisplayValue("Italia");
    expect(screen.queryByRole("button", { name: "Archivia" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Annulla" })).toHaveAttribute("href", "/customers");
    await waitFor(() => {
      expect(terms()).toHaveValue("Predefinito (30 giorni)");
    });

    await user.click(screen.getByRole("radio", { name: "Persona" }));
    await user.type(field("Nome e cognome"), "  Persona Esempio ");
    await user.type(field("Note"), "prima{Enter}seconda");
    await fillRequired(user);
    await user.click(saveButton());

    await saved();
    expect(router.state.location.pathname).toBe("/customers/3");
    expect(router.state.historyAction).toBe("REPLACE");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(heading("Persona Esempio")).toBeInTheDocument();
    expect(field("Nome e cognome")).toHaveValue("Persona Esempio");
    expect(screen.getByRole("button", { name: "Archivia" })).toBeEnabled();
    expect(screen.queryByRole("link", { name: "Annulla" })).not.toBeInTheDocument();
    expect(saveButton()).toHaveFocus();
    expect(server.sent[0]?.body).toMatchObject({
      kind: "person",
      name: "  Persona Esempio ",
      notes: "prima\nseconda",
      payment_term_id: null,
      address: { country: "IT" },
      version: 0,
    });

    await user.type(field("Telefono"), "1{Enter}");
    await saved();
    expect(writes()).toEqual(["POST /api/v1/customers", "PUT /api/v1/customers/3"]);
    expect(server.sent[1]?.body).toMatchObject({ version: 1 });
  });

  it("creates only once however it is submitted, keeping what is typed meanwhile", async () => {
    const user = userEvent.setup();
    let answer: (response: Response) => void = () => undefined;
    server.write = () =>
      new Promise<Response>((resolve) => {
        answer = resolve;
      });
    const { router } = await openRecord("/customers/new");

    await fillRequired(user);
    await user.type(field("Ragione sociale"), "Ditta{Enter}{Enter}");
    await user.dblClick(saveButton());
    await user.type(field("Telefono"), "123");
    server.write = null;
    const created = customer(9, { ...NEW_CUSTOMER, id: 9, name: "Ditta", version: 1 });
    server.customers = [...server.customers, created];
    answer(Response.json(created, { status: CREATED }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/customers/9");
    });
    expect(writes()).toEqual(["POST /api/v1/customers"]);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(field("Telefono")).toHaveValue("123");
    expect(saveButton()).toHaveAttribute("aria-disabled", "false");
  });

  it("does not pull the user back after leaving while creating", async () => {
    const user = userEvent.setup();
    let answer: (response: Response) => void = () => undefined;
    server.write = () =>
      new Promise<Response>((resolve) => {
        answer = resolve;
      });
    const { router } = await openRecord("/customers/new");
    await fillRequired(user);
    await user.type(field("Ragione sociale"), "Ditta{Enter}");

    await user.click(screen.getByRole("link", { name: "Annulla" }));
    await user.click(await screen.findByRole("button", { name: "Abbandona modifiche" }));
    await screen.findByRole("searchbox");
    answer(Response.json(customer(9), { status: CREATED }));
    await act(() => new Promise((resolve) => setTimeout(resolve)));

    expect(router.state.location.pathname).toBe("/customers");
    await act(() => router.navigate("/customers/new"));
    expect(await screen.findByRole("textbox", { name: "Ragione sociale" })).toHaveValue("");
  });

  it("asks before cancelling typed input, and starts empty again", async () => {
    const user = userEvent.setup();
    const { router } = await openRecord("/customers/new");
    await user.type(field("Ragione sociale"), "Ditta");

    await user.click(screen.getByRole("link", { name: "Annulla" }));
    await user.click(await screen.findByRole("button", { name: "Abbandona modifiche" }));

    await screen.findByRole("searchbox");
    expect(router.state.location.pathname).toBe("/customers");
    await user.click(screen.getByRole("link", { name: "Nuovo cliente" }));
    expect(await screen.findByRole("textbox", { name: "Ragione sociale" })).toHaveValue("");
  });

  it("requires the name before sending, and sends the chosen term", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");
    await fillRequired(user);

    await user.click(saveButton());

    expect(field("Ragione sociale")).toBeInvalid();
    expect(field("Ragione sociale")).toHaveFocus();
    expect(server.sent).toEqual([]);

    await user.type(field("Ragione sociale"), "Ditta");
    await chooseTerm(user, "Termine 60 (60 giorni)");
    await user.click(saveButton());
    await saved();
    expect(server.sent[0]?.body).toMatchObject({ payment_term_id: long.id });
  });

  it("shows a used value next to its field", async () => {
    const user = userEvent.setup();
    server.write = () =>
      Promise.resolve(
        problem(UNPROCESSABLE, "validation_failed", [
          { location: "body.vat_number", code: "already_used" },
        ]),
      );
    await openRecord("/customers/new");
    await fillRequired(user);
    await user.type(field("Partita IVA"), "00000000000");

    await user.type(field("Ragione sociale"), "Ditta{Enter}");

    await waitFor(() => {
      expect(field("Partita IVA")).toHaveAccessibleDescription("Valore già usato.");
    });
    expect(field("Partita IVA")).toHaveFocus();

    await user.click(screen.getByRole("radio", { name: "Persona" }));
    expect(field("Partita IVA")).toHaveAccessibleDescription("Valore già usato.");
  });
});

const BUSINESS_HELP = "Se non c'è, per esempio per un'associazione, basta il codice fiscale.";
const PERSON_HELP = "In alternativa basta la partita IVA.";

const marks = (): boolean[] =>
  [
    field("Via e numero civico"),
    field("CAP"),
    field("Città"),
    field("Partita IVA"),
    field("Codice fiscale"),
    combobox(),
  ].map((input) => input.hasAttribute("required"));

const submitTouched = async (user: UserEvent): Promise<void> => {
  await user.type(field("Telefono"), "1{Enter}");
};

const importedOne = (): Customer =>
  customer(1, {
    name: "Importata",
    vat_number: "",
    address: { ...NEW_CUSTOMER.address, country: "" },
    email: "",
    phone: "",
  });

describe("what an invoice needs", () => {
  it("is explained and marked for a business in Italy", async () => {
    await openRecord("/customers/new");

    expect(marks()).toEqual([true, true, true, true, false, true]);
    expect(field("Ragione sociale")).toBeRequired();
    expect(field("Partita IVA")).toHaveAccessibleDescription(BUSINESS_HELP);
    expect(
      screen.getByText("I campi contrassegnati con * servono per emettere le fatture."),
    ).toBeInTheDocument();
  });

  it("moves the mark off the VAT number once a tax code is typed", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");

    await user.type(field("Codice fiscale"), "0");

    expect(marks()).toEqual([true, true, true, false, false, true]);
    expect(screen.queryByText(BUSINESS_HELP)).not.toBeInTheDocument();
  });

  it("marks the tax code of a person in Italy", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");

    await user.click(screen.getByRole("radio", { name: "Persona" }));

    expect(marks()).toEqual([true, true, true, false, true, true]);
    expect(field("Codice fiscale")).toHaveAccessibleDescription(PERSON_HELP);
  });

  it("moves the mark off the tax code once a person has a VAT number", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");
    await user.click(screen.getByRole("radio", { name: "Persona" }));

    await user.type(field("Partita IVA"), "0");

    expect(marks()).toEqual([true, true, true, false, false, true]);
    expect(screen.queryByText(PERSON_HELP)).not.toBeInTheDocument();
  });

  it("marks only street, city and country abroad", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");

    await user.selectOptions(combobox(), "Francia");

    expect(marks()).toEqual([true, false, true, false, false, true]);
    expect(screen.queryByText(BUSINESS_HELP)).not.toBeInTheDocument();
  });

  it("sends nothing with empty fields and focuses the first one", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");

    await submitTouched(user);

    expect(screen.getAllByText("Campo obbligatorio.")).toHaveLength(5);
    expect(field("Ragione sociale")).toHaveFocus();
    expect(server.sent).toEqual([]);
  });

  it("asks for a name made only of spaces", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");

    await user.type(field("Ragione sociale"), "  {Enter}");

    expect(field("Ragione sociale")).toHaveFocus();
    expect(field("Ragione sociale")).toHaveAccessibleDescription(/Campo obbligatorio/);
    expect(server.sent).toEqual([]);
  });

  it("asks an Italian person for the tax code", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");
    await user.click(screen.getByRole("radio", { name: "Persona" }));

    await submitTouched(user);

    expect(field("Codice fiscale")).toHaveAccessibleDescription(/Campo obbligatorio/);
    expect(field("Partita IVA")).not.toHaveAttribute("aria-invalid");
  });

  it("drops the errors that no longer apply to the kind", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");
    await submitTouched(user);
    expect(field("Partita IVA")).toHaveAttribute("aria-invalid", "true");

    await user.click(screen.getByRole("radio", { name: "Persona" }));

    expect(field("Partita IVA")).not.toHaveAttribute("aria-invalid");
  });

  it("drops the errors that no longer apply to the country", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");
    await submitTouched(user);

    await user.selectOptions(combobox(), "Francia");

    expect(field("CAP")).not.toHaveAttribute("aria-invalid");
    expect(field("Partita IVA")).not.toHaveAttribute("aria-invalid");
    expect(field("Città")).toHaveAttribute("aria-invalid", "true");
  });

  it("drops the VAT number error once a tax code is typed", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");
    await submitTouched(user);

    await user.type(field("Codice fiscale"), "0");

    expect(field("Partita IVA")).not.toHaveAttribute("aria-invalid");
  });

  it("saves a customer abroad with street, city and country only", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");
    await user.selectOptions(combobox(), "Francia");
    await user.type(field("Ragione sociale"), "Ditta");
    await user.type(field("Via e numero civico"), "Via di Prova 1");
    await user.type(field("Città"), "Città Esempio{Enter}");

    await saved();

    expect(server.sent[0]?.body).toMatchObject({ vat_number: "", address: { country: "FR" } });
  });

  it("shows a server refusal of a missing field at that field", async () => {
    const user = userEvent.setup();
    server.write = () =>
      Promise.resolve(
        problem(UNPROCESSABLE, "validation_failed", [
          { location: "body.address.street", code: "required" },
        ]),
      );
    await openRecord("/customers/1");

    await user.type(field("Telefono"), "1{Enter}");

    await waitFor(() => {
      expect(field("Via e numero civico")).toHaveAccessibleDescription("Campo obbligatorio.");
    });
    expect(field("Via e numero civico")).toHaveFocus();
  });

  it("opens an imported customer without errors and asks on saving", async () => {
    const user = userEvent.setup();
    server.customers = [importedOne()];
    await openRecord("/customers/1");
    expect(screen.queryByText("Campo obbligatorio.")).not.toBeInTheDocument();
    expect(marks()).toEqual([true, true, true, true, false, true]);

    await submitTouched(user);

    expect(field("Partita IVA")).toHaveFocus();
    expect(field("Via e numero civico")).toHaveAttribute("aria-invalid", "true");
    expect(field("CAP")).toHaveAttribute("aria-invalid", "true");
    expect(field("Città")).toHaveAttribute("aria-invalid", "true");
    expect(combobox()).toHaveAttribute("aria-invalid", "true");
    expect(server.sent).toEqual([]);
  });

  it("archives an imported customer as it is", async () => {
    const user = userEvent.setup();
    server.customers = [importedOne()];
    await openRecord("/customers/1");

    await archive(user);

    expect(writes()).toEqual(["POST /api/v1/customers/1/archive"]);
  });
});

describe("customer record", () => {
  it("keeps the order of the cards and the related cards outside the form", async () => {
    await openRecord("/customers/1");
    const form = screen.getByRole("form", { name: "Scheda cliente" });
    await screen.findByRole("region", { name: "Fatture" });

    expect(screen.getAllByRole("heading", { level: 3 }).map((card) => card.textContent)).toEqual([
      "Dati",
      "Indirizzo",
      "Contatti",
      "Pagamento",
      "Note",
      "Ordini",
      "Saldo",
      "Fatture",
    ]);
    expect(within(form).getByRole("region", { name: "Note" })).toHaveAttribute("data-wide");
    expect(within(form).queryByRole("region", { name: "Ordini" })).not.toBeInTheDocument();
    expect(within(form).queryByRole("region", { name: "Fatture" })).not.toBeInTheDocument();
  });

  it("shows the term of a customer and removes it", async () => {
    const user = userEvent.setup();
    server.customers = [customer(1, { name: "Alfa", payment_term_id: long.id })];
    await openRecord("/customers/1");
    expect(heading("Alfa")).toBeInTheDocument();
    expect(document.title).toBe("Alfa · Clienti · NoFreeLunch");
    await waitFor(() => {
      expect(terms()).toHaveValue("Termine 60 (60 giorni)");
    });
    expect(await offeredTerms(user)).toEqual([
      "Predefinito (30 giorni)",
      "Termine 30 (30 giorni)",
      "Termine 60 (60 giorni)",
    ]);
    expect(server.termQueries).toEqual(["?status=all"]);

    await user.click(screen.getByRole("option", { name: "Predefinito (30 giorni)" }));
    await user.click(saveButton());

    await saved();
    expect(writes()).toEqual(["PUT /api/v1/customers/1"]);
    expect(server.sent[0]?.body).toMatchObject({ payment_term_id: null, version: 1 });
  });

  it("keeps the archived term of a customer and offers it no longer once replaced", async () => {
    const user = userEvent.setup();
    server.customers = [customer(1, { name: "Alfa", payment_term_id: retired.id })];
    await openRecord("/customers/1");
    await waitFor(() => {
      expect(terms()).toHaveValue("Termine 90 (90 giorni), archiviato");
    });
    expect(await offeredTerms(user)).toEqual([
      "Predefinito (30 giorni)",
      "Termine 30 (30 giorni)",
      "Termine 60 (60 giorni)",
      "Termine 90 (90 giorni), archiviato",
    ]);
    await user.keyboard("{Escape}");

    await user.type(field("Telefono"), "1{Enter}");
    await saved();
    expect(server.sent[0]?.body).toMatchObject({ payment_term_id: retired.id });

    await chooseTerm(user, "Termine 60 (60 giorni)");
    await user.click(saveButton());
    await saved();
    expect(server.sent[1]?.body).toMatchObject({ payment_term_id: long.id });
    expect(await offeredTerms(user)).not.toContain("Termine 90 (90 giorni), archiviato");
  });

  it("shows a refused term at the field and loads the terms again", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/1");
    await chooseTerm(user, "Termine 60 (60 giorni)");
    server.write = () => {
      server.terms = [standard, { ...long, archived: true }];
      return Promise.resolve(
        problem(UNPROCESSABLE, "validation_failed", [
          { location: "body.payment_term_id", code: "invalid" },
        ]),
      );
    };

    await user.click(saveButton());

    await waitFor(() => {
      expect(terms()).toHaveValue("");
    });
    expect(terms()).toHaveAccessibleDescription("Valore non valido.");
    expect(terms()).toHaveFocus();
    expect(server.termQueries).toHaveLength(2);
    await user.click(saveButton());
    expect(server.sent).toHaveLength(1);

    server.write = null;
    await chooseTerm(user, "Termine 30 (30 giorni)");
    await user.click(saveButton());
    await saved();
    expect(server.sent[1]?.body).toMatchObject({ payment_term_id: standard.id });
  });

  it("keeps the term of a customer when the terms cannot be loaded", async () => {
    const user = userEvent.setup();
    server.termsFailing = true;
    server.customers = [customer(1, { name: "Alfa", payment_term_id: long.id })];
    await openRecord("/customers/1");
    const retry = await screen.findByRole("button", { name: "Riprova" });
    expect(
      screen.queryByRole("combobox", { name: "Termini di pagamento" }),
    ).not.toBeInTheDocument();

    await user.type(field("Telefono"), "1{Enter}");
    await saved();
    expect(server.sent[0]?.body).toMatchObject({ payment_term_id: long.id });

    server.termsFailing = false;
    await user.click(retry);
    await waitFor(() => {
      expect(terms()).toHaveValue("Termine 60 (60 giorni)");
    });
  });

  it("archives and restores, and saves afterwards with the new version", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/1");

    await archive(user);
    expect(screen.getByText("Archiviato")).toBeInTheDocument();
    await user.type(field("Telefono"), "1{Enter}");
    await saved();
    await user.click(screen.getByRole("button", { name: "Ripristina" }));
    await screen.findByRole("button", { name: "Archivia" });
    expect(screen.queryByText("Archiviato")).not.toBeInTheDocument();
    await user.type(field("Telefono"), "2{Enter}");
    await saved();

    expect(server.sent[1]?.body).toMatchObject({ version: 2 });
    expect(server.sent[3]?.body).toMatchObject({ version: 4 });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("explains a refused restore until the customer is changed", async () => {
    const user = userEvent.setup();
    server.customers = [customer(1, { name: "Alfa", archived: true })];
    await openRecord("/customers/1");
    server.write = () => Promise.resolve(problem(CONFLICT, "vat_number_in_use"));

    await user.click(screen.getByRole("button", { name: "Ripristina" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Un altro cliente attivo ha la stessa partita IVA.",
    );
    server.write = null;
    await user.type(field("Telefono"), "1{Enter}");
    await saved();

    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Ripristina" })).toBeEnabled();
  });

  it("opens an empty form after a create, and the created customer as it is when going back", async () => {
    const user = userEvent.setup();
    const { router } = await openRecord("/customers/new");
    await fillRequired(user);
    await user.type(field("Ragione sociale"), "Alfa{Enter}");
    await saved();
    const address = router.state.location.pathname;
    await act(() => router.navigate("/customers"));
    await act(() => router.navigate("/customers/new"));
    expect(field("Ragione sociale")).toHaveValue("");
    await user.type(field("Ragione sociale"), "Altra");

    act(() => {
      void router.navigate(-2);
    });
    await user.click(await screen.findByRole("button", { name: "Abbandona modifiche" }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe(address);
      expect(field("Ragione sociale")).toHaveValue("Alfa");
    });
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("keeps the new version for input typed while archiving", async () => {
    const user = userEvent.setup();
    let answer: (response: Response) => void = () => undefined;
    server.write = () =>
      new Promise<Response>((resolve) => {
        answer = resolve;
      });
    await openRecord("/customers/1");

    await user.click(screen.getByRole("button", { name: "Archivia" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Archivia" }));
    await user.type(field("Telefono"), "9");
    server.write = null;
    const next = customer(1, { name: "Alfa", archived: true, version: 2 });
    server.customers = [next];
    answer(Response.json(next, { status: OK }));
    await screen.findByRole("button", { name: "Ripristina" });
    expect(screen.getByRole("button", { name: "Ripristina" })).toBeDisabled();
    await user.click(saveButton());

    await saved();
    expect(server.sent[1]?.body).toMatchObject({ version: 2, phone: "000 0000009" });
  });

  it("offers archiving only without unsaved changes", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/1");

    await user.type(field("Telefono"), "1");

    expect(screen.getByRole("button", { name: "Archivia" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Annulla modifiche" }));
    expect(screen.getByRole("button", { name: "Archivia" })).toBeEnabled();
  });

  it.each(["/customers/99", "/customers/abc", "/customers/0"])(
    "says that %s does not exist",
    async (path) => {
      testRoutes(routes, path);

      expect(
        await screen.findByRole("heading", { name: "Cliente non trovato" }),
      ).toBeInTheDocument();
      expect(screen.getByRole("link", { name: "Torna all'elenco" })).toHaveAttribute(
        "href",
        "/customers",
      );
      expect(screen.queryByRole("form")).not.toBeInTheDocument();
    },
  );

  it("is translated in English", async () => {
    await i18n.changeLanguage("en");
    testRoutes(routes, "/customers/2");

    expect(await screen.findByRole("textbox", { name: "Business name" })).toHaveValue("Beta");
    expect(screen.getByText("Archived")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Restore" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 3, name: "Payment" })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole("combobox", { name: "Payment terms" })).toHaveValue(
        "Default (30 days)",
      );
    });
    expect(
      within(screen.getByRole("navigation", { name: "Sections" })).getByRole("link", {
        name: "Customers",
      }),
    ).toHaveAttribute("aria-current", "true");
  });
});

describe("default term to the end of the month", () => {
  const monthly = term(1, 30, { default: true, end_of_month: true });

  it("says it in the option of the default", async () => {
    server.terms = [monthly, long];
    await openRecord("/customers/new");

    await waitFor(() => {
      expect(terms()).toHaveValue("Predefinito (30 giorni fine mese)");
    });
  });

  it("says it for every other term, whatever its description", async () => {
    const user = userEvent.setup();
    server.terms = [
      standard,
      term(4, 60, { description: "Accordo speciale", end_of_month: true }),
      term(5, 30, { description: "30 giorni fine mese" }),
      term(6, 90, { description: "90 Giorni fine mese", end_of_month: true }),
    ];
    await openRecord("/customers/new");
    await screen.findByDisplayValue("Predefinito (30 giorni)");

    expect(await offeredTerms(user)).toEqual([
      "Predefinito (30 giorni)",
      "Termine 30 (30 giorni)",
      "Accordo speciale (60 giorni fine mese)",
      "30 giorni fine mese (30 giorni)",
      "90 Giorni fine mese",
    ]);
  });

  it("says it in English", async () => {
    await i18n.changeLanguage("en");
    server.terms = [monthly, long];
    testRoutes(routes, "/customers/new");

    await waitFor(() => {
      expect(screen.getByRole("combobox", { name: "Payment terms" })).toHaveValue(
        "Default (30 days end of month)",
      );
    });
  });
});
