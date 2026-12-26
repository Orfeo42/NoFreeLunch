import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JSX } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { UNAUTHORIZED } from "../api/session";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { RouteError } from "../shell/RouteError";
import { testRoutes } from "../ui/testRender";
import type * as OverviewChartModule from "./OverviewChart";
import type { Overview } from "./overview";

const chart = vi.hoisted(() => ({ broken: false }));

vi.mock("./OverviewChart", async (importOriginal) => {
  const actual = await importOriginal<typeof OverviewChartModule>();
  return {
    OverviewChart: (props: Parameters<typeof actual.OverviewChart>[0]): JSX.Element => {
      if (chart.broken) {
        throw new Error("chart not loaded");
      }
      return <actual.OverviewChart {...props} />;
    },
  };
});

const FAILED = 500;
const ACCEPTED = 202;
const CHART_WIDTH = 900;
const CHART_HEIGHT = 300;
const OVERDUE_TOTAL = 7;
const ORDERS_TOTAL = 6;
const LOW_TOTAL = 1;

const MONTHS = [
  "2025-04",
  "2025-05",
  "2025-06",
  "2025-07",
  "2025-08",
  "2025-09",
  "2025-10",
  "2025-11",
  "2025-12",
  "2026-01",
  "2026-02",
  "2026-03",
];

const NOTHING = { items: [], total: 0 };
const NO_INVOICES = { ...NOTHING, gross_cents: 0, owed_cents: 0 };

const overview = (change: Partial<Overview> = {}): Overview => ({
  month: {
    from: "2026-02-01",
    to: "2026-02-28",
    invoiced_cents: 123456789,
    collected_cents: 2000,
    owed_cents: 3000,
    receipts_cents: 4000,
  },
  year: {
    from: "2026-01-01",
    to: "2026-12-31",
    invoiced_cents: 5000,
    collected_cents: 6000,
    owed_cents: 7000,
    receipts_cents: 8000,
  },
  months: MONTHS.map((month) => ({
    month,
    invoiced_cents: month === "2026-03" ? 111100 : 0,
    collected_cents: month === "2026-03" ? 22200 : 0,
    receipts_cents: month === "2026-03" ? 3300 : 0,
  })),
  overdue: {
    items: [
      {
        id: 11,
        number: 3,
        year: 2026,
        status: "issued",
        order_id: null,
        order_number: null,
        order_year: null,
        customer_id: 1,
        customer_name: "Officina Esempio",
        date: "2026-01-02",
        due_date: "2026-02-01",
        gross_cents: 90000,
        payment_status: "overdue",
        kind: "invoice",
        number_mark: "",
        imported: false,
        owed_cents: 50000,
      },
    ],
    total: OVERDUE_TOTAL,
    gross_cents: 90000,
    owed_cents: 99900,
  },
  to_invoice: {
    items: [
      {
        id: 21,
        number: 4,
        year: 2026,
        status: "partly_invoiced",
        customer_id: 2,
        customer_name: "Bottega Prova",
        date: "2026-01-05",
        expected_delivery_date: null,
        gross_cents: 1000,
      },
    ],
    total: ORDERS_TOTAL,
  },
  below_minimum: {
    items: [
      {
        id: 31,
        code: "VT-1",
        name: "Vite di prova",
        unit: "pz",
        on_hand: "2",
        promised: "0",
        available: "2",
        minimum_quantity: "10",
        below_minimum: true,
        below_zero: false,
        archived: false,
      },
    ],
    total: LOW_TOTAL,
  },
  setup: {
    company: true,
    customers: true,
    products: true,
    orders: true,
    figures: true,
  },
  ...change,
});

const empty = (change: Partial<Overview["setup"]> = {}): Overview =>
  overview({
    overdue: NO_INVOICES,
    to_invoice: NOTHING,
    below_minimum: NOTHING,
    setup: {
      company: false,
      customers: false,
      products: false,
      orders: false,
      figures: false,
      ...change,
    },
  });

const answer = (body: Overview): void => {
  vi.mocked(fetch).mockImplementation((input) =>
    Promise.resolve(
      input instanceof Request && input.url.endsWith("/api/v1/overview")
        ? Response.json(body)
        : Response.json({ version: "1.2.3", items: [], total: 0 }),
    ),
  );
};

const requested = (): string[] =>
  vi
    .mocked(fetch)
    .mock.calls.map(([input]) => (input instanceof Request ? input.url : ""))
    .filter((url) => url !== "");

const card = (name: string): HTMLElement => screen.getByRole("region", { name });

const hrefs = (element: HTMLElement): (string | null)[] =>
  within(element)
    .queryAllByRole("link")
    .map((link) => link.getAttribute("href"));

describe("overview page", () => {
  beforeEach(() => {
    vi.spyOn(HTMLElement.prototype, "getClientRects").mockReturnValue(
      Object.assign([new DOMRect()], { item: () => null }),
    );
    vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(CHART_WIDTH);
    vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(CHART_HEIGHT);
    vi.spyOn(Element.prototype, "clientWidth", "get").mockReturnValue(CHART_WIDTH);
    vi.spyOn(Element.prototype, "clientHeight", "get").mockReturnValue(CHART_HEIGHT);
  });

  it("shows the figures with links to the lists they come from", async () => {
    answer(overview());
    testRoutes(routes);

    const invoiced = await screen.findByRole("region", { name: "Fatturato" });

    expect(invoiced).toHaveTextContent(
      "Fatture emesse meno le note di credito, per data del documento.",
    );
    expect(screen.getByRole("region", { name: "Incassato" })).toHaveTextContent(
      "Pagamenti ricevuti meno i soldi resi ai clienti, per data.",
    );
    expect(
      within(invoiced).getByRole("link", { name: /Fatturato, Questo mese: 1\.234\.567,89/ }),
    ).toBeInTheDocument();
    expect(hrefs(invoiced)).toEqual([
      "/invoices?status=issued&from=2026-02-01&to=2026-02-28",
      "/invoices?status=issued&from=2026-01-01&to=2026-12-31",
    ]);
    expect(hrefs(card("Da incassare"))).toEqual([
      "/invoices?payment_status=owed&from=2026-02-01&to=2026-02-28",
      "/invoices?payment_status=owed&from=2026-01-01&to=2026-12-31",
    ]);
    expect(hrefs(card("Incassi senza fattura"))).toEqual([
      "/cash-receipts?status=active&from=2026-02-01&to=2026-02-28",
      "/cash-receipts?status=active&from=2026-01-01&to=2026-12-31",
    ]);
    expect(card("Incassi senza fattura")).toHaveTextContent("40,00");
    expect(card("Incassi senza fattura")).toHaveTextContent("80,00");
    expect(card("Incassato")).toHaveTextContent("20,00");
    expect(card("Incassato")).toHaveTextContent("60,00");
    expect(hrefs(card("Incassato"))).toEqual([]);
  });

  it("links to the dates the server gives", async () => {
    const data = overview();
    answer({ ...data, month: { ...data.month, from: "2026-12-01", to: "2026-12-31" } });
    testRoutes(routes);

    const invoiced = await screen.findByRole("region", { name: "Fatturato" });

    expect(hrefs(invoiced)).toContain("/invoices?status=issued&from=2026-12-01&to=2026-12-31");
  });

  it("draws the chart and shows the numbers as a table on request", async () => {
    const user = userEvent.setup();
    answer(overview());
    testRoutes(routes);
    const toggle = await screen.findByRole("switch", { name: "Mostra i numeri in tabella" });
    const chart = card("Ultimi 12 mesi");

    expect(chart).toHaveTextContent("mar 26");
    expect(within(chart).queryByRole("table")).not.toBeInTheDocument();
    await user.click(toggle);

    const table = within(chart).getByRole("table", { name: "Ultimi 12 mesi" });
    expect(within(table).getAllByRole("row")).toHaveLength(MONTHS.length + 1);
    const march = within(table).getByRole("row", { name: /marzo 2026/ });
    expect(march).toHaveTextContent("1.111,00");
    expect(march).toHaveTextContent("222,00");
    expect(march).toHaveTextContent("33,00");
  });

  it("lists what needs attention with links to the entries and to the whole lists", async () => {
    answer(overview());
    testRoutes(routes);

    const overdue = await screen.findByRole("region", { name: "Fatture scadute" });

    expect(overdue).toHaveTextContent("Totale scaduto: 999,00");
    expect(overdue).toHaveTextContent("Officina Esempio");
    expect(overdue).toHaveTextContent("Fattura 3/2026 · Scadenza 01/02/2026");
    expect(overdue).toHaveTextContent("500,00");
    expect(hrefs(overdue)).toEqual([
      "/invoices/11",
      "/invoices?payment_status=overdue&sort=due_date&direction=asc",
    ]);
    expect(
      within(overdue).getByRole("link", { name: "Vedi tutte le fatture scadute (7)" }),
    ).toBeInTheDocument();
    const orders = card("Ordini da fatturare");
    expect(orders).toHaveTextContent("Ordine 4/2026 del 05/01/2026");
    expect(orders).toHaveTextContent("Fatturato in parte");
    expect(hrefs(orders)).toEqual([
      "/orders/21",
      "/orders?status=to_invoice&sort=date&direction=asc",
    ]);
    const products = card("Prodotti sotto scorta");
    expect(products).toHaveTextContent("Giacenza 2 pz, minima 10 pz");
    expect(hrefs(products)).toEqual(["/products/31", "/stock?below_minimum=true&sort=on_hand"]);
  });

  it("leaves out a due date that the list does not give", async () => {
    const { overdue: listed } = overview();
    answer(
      overview({
        overdue: { ...listed, items: listed.items.map((item) => ({ ...item, due_date: null })) },
      }),
    );

    testRoutes(routes, "/");

    const overdue = await screen.findByRole("region", { name: "Fatture scadute" });
    expect(overdue).toHaveTextContent("Fattura 3/2026");
    expect(overdue).not.toHaveTextContent("Scadenza");
  });

  it("opens the orders still to invoice with the same filter", async () => {
    const user = userEvent.setup();
    answer(overview());
    testRoutes(routes);
    const orders = await screen.findByRole("region", { name: "Ordini da fatturare" });

    await user.click(
      within(orders).getByRole("link", { name: "Vedi tutti gli ordini da fatturare (6)" }),
    );

    expect(await screen.findByRole("combobox", { name: "Stato" })).toHaveValue("to_invoice");
    await waitFor(() => {
      expect(requested().some((url) => url.includes("status=to_invoice"))).toBe(true);
    });
  });

  it("says in one line that nothing needs attention", async () => {
    answer(overview({ overdue: NO_INVOICES, to_invoice: NOTHING, below_minimum: NOTHING }));
    testRoutes(routes);

    const overdue = await screen.findByRole("region", { name: "Fatture scadute" });

    expect(overdue).toHaveTextContent("Niente richiede attenzione.");
    expect(hrefs(overdue)).toEqual([]);
    expect(screen.getAllByText("Niente richiede attenzione.")).toHaveLength(3);
    expect(screen.queryByRole("region", { name: "Primi passi" })).not.toBeInTheDocument();
  });

  it("shows only the first steps on an empty database", async () => {
    answer(empty());
    testRoutes(routes);

    const steps = await screen.findByRole("region", { name: "Primi passi" });

    expect(hrefs(steps)).toEqual([
      "/settings/company",
      "/customers/new",
      "/products/new",
      "/orders/new",
      "/invoices",
      "/cash-receipts",
    ]);
    expect(within(steps).getAllByText("Da fare")).toHaveLength(4);
    expect(within(steps).queryByText("Fatto")).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Fatturato" })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Ultimi 12 mesi" })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Fatture scadute" })).not.toBeInTheDocument();
  });

  it("marks the done steps and shows the lists once there are orders", async () => {
    answer(empty({ company: true, customers: true, orders: true }));
    testRoutes(routes);

    const steps = await screen.findByRole("region", { name: "Primi passi" });

    expect(within(steps).getAllByText("Fatto")).toHaveLength(2);
    expect(within(steps).getAllByText("Da fare")).toHaveLength(2);
    expect(card("Ordini da fatturare")).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Fatturato" })).not.toBeInTheDocument();
  });

  it("shows no figures while the only invoice is a draft", async () => {
    answer(empty({ company: true }));
    testRoutes(routes);

    expect(await screen.findByRole("region", { name: "Primi passi" })).toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Fatturato" })).not.toBeInTheDocument();
  });

  it("leaves the last step open with an order and no invoice", async () => {
    answer(empty({ company: true, customers: true, products: true, orders: true }));
    testRoutes(routes);

    const steps = await screen.findByRole("region", { name: "Primi passi" });

    expect(within(steps).getAllByText("Fatto")).toHaveLength(3);
    expect(within(steps).getAllByRole("listitem")[3]).toHaveTextContent(
      "Emetti la prima fattura o registra un incassoDa fare",
    );
  });

  it("marks the last step done with a cash receipt only", async () => {
    answer(empty({ figures: true }));
    testRoutes(routes);

    const steps = await screen.findByRole("region", { name: "Primi passi" });

    expect(within(steps).getAllByRole("listitem")[3]).toHaveTextContent("Fatto");
    expect(card("Incassi senza fattura")).toBeInTheDocument();
  });

  it("keeps the steps beside the figures until the company profile is filled", async () => {
    answer(
      overview({
        setup: {
          company: false,
          customers: false,
          products: false,
          orders: false,
          figures: true,
        },
      }),
    );
    testRoutes(routes);

    expect(await screen.findByRole("region", { name: "Primi passi" })).toHaveTextContent(
      "Completa il profilo aziendale: serve per emettere fatture.",
    );
    expect(card("Fatturato")).toBeInTheDocument();
  });

  it("shows loading, then the failure, and retries", async () => {
    const user = userEvent.setup();
    let respond: (response: Response) => void = () => undefined;
    vi.mocked(fetch).mockImplementation((input) =>
      input instanceof Request && input.url.endsWith("/api/v1/overview")
        ? new Promise<Response>((resolve) => {
            respond = resolve;
          })
        : Promise.resolve(Response.json({ version: "1.2.3" })),
    );
    testRoutes(routes);
    await screen.findByRole("heading", { name: "Home" });
    expect(screen.getByRole("status", { name: "Caricamento in corso" })).toBeInTheDocument();

    act(() => {
      respond(Response.json({}, { status: FAILED }));
    });

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Si è verificato un errore imprevisto.",
    );
    answer(overview());
    await user.click(screen.getByRole("button", { name: "Riprova" }));

    expect(await screen.findByRole("region", { name: "Fatturato" })).toBeInTheDocument();
  });

  it("reads again when the page is opened again", async () => {
    answer(overview());
    const { router } = testRoutes(routes);
    await screen.findByRole("region", { name: "Fatturato" });
    await act(() => router.navigate("/nope"));
    answer(overview({ overdue: { ...overview().overdue, owed_cents: 100 } }));

    await act(() => router.navigate("/"));

    await waitFor(() => {
      expect(card("Fatture scadute")).toHaveTextContent("Totale scaduto: 1,00");
    });
  });

  it("speaks English with the month names and amounts", async () => {
    const user = userEvent.setup();
    await i18n.changeLanguage("en");
    answer(overview());
    testRoutes(routes);

    expect(await screen.findByRole("region", { name: "Cash receipts" })).toHaveTextContent(
      "€40.00",
    );
    await user.click(await screen.findByRole("switch", { name: "Show the numbers as a table" }));

    expect(screen.getByRole("row", { name: /March 2026/ })).toHaveTextContent("€1,111.00");
    expect(card("Overdue invoices")).toHaveTextContent("Total overdue: €999.00");
    expect(screen.getByRole("link", { name: "See all overdue invoices (7)" })).toBeInTheDocument();
  });
});

describe("page code that cannot be loaded", () => {
  const reload = vi.fn<() => void>();

  const probe = (status: number): void => {
    vi.mocked(fetch).mockImplementation((input) => {
      if (typeof input === "string" && input === "/oauth2/auth") {
        return Promise.resolve(new Response(null, { status }));
      }
      return Promise.resolve(
        input instanceof Request && input.url.endsWith("/api/v1/overview")
          ? Response.json(overview())
          : Response.json({ version: "1.2.3", items: [], total: 0 }),
      );
    });
  };

  beforeEach(() => {
    window.sessionStorage.clear();
    reload.mockReset();
    chart.broken = false;
  });

  afterEach(() => {
    chart.broken = false;
    vi.unstubAllGlobals();
    window.sessionStorage.clear();
  });

  it("keeps the error page for a lazy route while the session is there", async () => {
    probe(ACCEPTED);

    testRoutes([
      {
        path: "/",
        ErrorBoundary: RouteError,
        HydrateFallback: () => null,
        lazy: () => Promise.reject(new TypeError("chunk gone")),
      },
    ]);

    expect(await screen.findByRole("button", { name: "Ricarica" })).toBeInTheDocument();
    await waitFor(() => {
      expect(fetch).toHaveBeenCalledWith("/oauth2/auth", { cache: "no-store" });
    });
  });

  it("goes to the login when the chart fails and the session has ended", async () => {
    probe(UNAUTHORIZED);
    chart.broken = true;
    vi.mocked(console.error).mockImplementation(() => undefined);
    vi.stubGlobal("location", {
      origin: window.location.origin,
      pathname: "/",
      search: "",
      reload,
    });

    testRoutes(routes);

    await waitFor(() => {
      expect(reload).toHaveBeenCalledTimes(1);
    });
    expect(console.error).toHaveBeenCalled();
    vi.mocked(console.error).mockClear();
  });
});
