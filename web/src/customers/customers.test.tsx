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

const OK = 200;
const CREATED = 201;
const NOT_FOUND = 404;
const CONFLICT = 409;
const UNPROCESSABLE = 422;
const PAGE_SIZE = 20;
const MANY = 25;

const customer = (id: number, change: Partial<Customer> = {}): Customer => ({
  ...NEW_CUSTOMER,
  id,
  name: `Cliente ${String(id)}`,
  vat_number: "00000000000",
  address: { ...NEW_CUSTOMER.address, city: "Città Esempio" },
  email: "info@example.com",
  phone: "000 000000",
  version: 1,
  ...change,
});

const server = {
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
  if (url.pathname === "/api/v1/settings") {
    return Response.json({
      items: [
        {
          key: "payment_terms_days",
          section: "invoices",
          type: "integer",
          value: 45,
          default_value: 30,
        },
      ],
    });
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
    expect(
      await screen.findByText("Se vuoto vale il valore predefinito delle impostazioni: 45 giorni."),
    ).toBeInTheDocument();

    await user.click(screen.getByRole("radio", { name: "Persona" }));
    await user.type(field("Nome e cognome"), "  Persona Esempio ");
    await user.type(field("Note"), "prima{Enter}seconda");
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
      payment_terms_days: null,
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

  it("requires the name and checks the payment terms before sending", async () => {
    const user = userEvent.setup();
    await openRecord("/customers/new");

    await user.type(field("Giorni di pagamento"), "1,5{Enter}");

    expect(field("Ragione sociale")).toBeInvalid();
    expect(field("Ragione sociale")).toHaveFocus();
    expect(field("Giorni di pagamento")).toHaveAccessibleDescription(/Valore non valido/);
    expect(field("Giorni di pagamento")).toHaveValue("1,5");
    await user.type(field("Ragione sociale"), "Ditta");
    await user.clear(field("Giorni di pagamento"));
    await user.type(field("Giorni di pagamento"), "400{Enter}");
    expect(field("Giorni di pagamento")).toHaveFocus();
    expect(field("Giorni di pagamento")).toHaveAccessibleDescription(/fuori dai limiti/);
    expect(server.sent).toEqual([]);

    await user.clear(field("Giorni di pagamento"));
    await user.type(field("Giorni di pagamento"), "60{Enter}");
    await saved();
    expect(server.sent[0]?.body).toMatchObject({ payment_terms_days: 60 });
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

    await user.type(field("Ragione sociale"), "Ditta{Enter}");

    await waitFor(() => {
      expect(field("Partita IVA")).toHaveAccessibleDescription("Valore già usato.");
    });
    expect(field("Partita IVA")).toHaveFocus();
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

  it("edits a customer and keeps empty terms as none", async () => {
    const user = userEvent.setup();
    server.customers = [customer(1, { name: "Alfa", payment_terms_days: 15 })];
    await openRecord("/customers/1");
    expect(heading("Alfa")).toBeInTheDocument();
    expect(document.title).toBe("Alfa · Clienti · NoFreeLunch");
    expect(field("Giorni di pagamento")).toHaveValue("15");

    await user.clear(field("Giorni di pagamento"));
    await user.click(saveButton());

    await saved();
    expect(writes()).toEqual(["PUT /api/v1/customers/1"]);
    expect(server.sent[0]?.body).toMatchObject({ payment_terms_days: null, version: 1 });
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
    expect(
      await screen.findByText("Leave empty to use the default from the settings: 45 days."),
    ).toBeInTheDocument();
    expect(
      within(screen.getByRole("navigation", { name: "Sections" })).getByRole("link", {
        name: "Customers",
      }),
    ).toHaveAttribute("aria-current", "true");
  });
});
