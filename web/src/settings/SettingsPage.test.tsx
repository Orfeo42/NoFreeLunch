import { focusManager } from "@tanstack/react-query";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";

type Change = components["schemas"]["SettingChange"];

const OK = 200;
const UNPROCESSABLE = 422;
const SERVER_ERROR = 500;
const PAGE_SIZE = 20;
const CHANGES = 25;

const server = {
  value: 30,
  settingsStatus: OK,
  changes: [] as Change[],
  changesStatus: OK,
  patched: [] as unknown[],
  patch: null as (() => Promise<Response>) | null,
  changesGate: Promise.resolve(),
};

const list = (value: number): components["schemas"]["SettingList"] => ({
  items: [
    {
      key: "payment_terms_days",
      section: "invoices",
      type: "integer",
      value,
      default_value: 30,
      minimum: 0,
      maximum: 365,
    },
  ],
});

const change = (id: number): Change => ({
  id,
  key: "payment_terms_days",
  old_value: id,
  new_value: id + 1,
  changed_at: "2026-03-01T12:30:00Z",
});

const problem = (status: number, code: string, errors: unknown = null): Response =>
  Response.json({ title: "x", status, code, errors }, { status });

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  if (url.pathname === "/api/v1/version") {
    return Response.json({ version: "1.2.3" });
  }
  if (url.pathname === "/api/v1/overview") {
    return new Promise<Response>(() => undefined);
  }
  if (url.pathname === "/api/v1/settings/changes") {
    await server.changesGate;
    if (server.changesStatus !== OK) {
      return problem(server.changesStatus, "internal_error");
    }
    const start = (Number(url.searchParams.get("page")) - 1) * PAGE_SIZE;
    const size = Number(url.searchParams.get("page_size"));
    return Response.json({
      items: server.changes.slice(start, start + size),
      total: server.changes.length,
    });
  }
  if (request.method === "PATCH") {
    const body = (await request.json()) as components["schemas"]["UpdateSettingsBody"];
    server.patched.push(body);
    if (server.patch !== null) {
      return server.patch();
    }
    server.value = Number(body.values[0]?.value);
    server.changes = [change(1), ...server.changes];
    return Response.json(list(server.value));
  }
  return server.settingsStatus === OK
    ? Response.json(list(server.value))
    : problem(server.settingsStatus, "internal_error");
};

const field = (): HTMLElement => screen.getByRole("textbox", { name: "Giorni di pagamento" });
const saveButton = (): HTMLElement => screen.getByRole("button", { name: "Salva" });
const restoreButton = (): HTMLElement | null =>
  screen.queryByRole("button", { name: "Ripristina predefinito: Giorni di pagamento" });
const rows = (): HTMLElement[] => within(screen.getByRole("table")).getAllByRole("row").slice(1);

const open = async (): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, "/settings");
  await screen.findByRole("textbox");
  await screen.findByRole("table");
  return result;
};

const type = async (user: UserEvent, text: string): Promise<void> => {
  await user.clear(field());
  if (text !== "") {
    await user.type(field(), text);
  }
};

const refetch = async (): Promise<void> => {
  const calls = vi.mocked(fetch).mock.calls.length;
  act(() => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });
  await waitFor(() => {
    expect(vi.mocked(fetch).mock.calls.length).toBeGreaterThan(calls);
  });
  await act(() => new Promise((resolve) => setTimeout(resolve)));
};

const deferred = (): { promise: Promise<Response>; resolve: (response: Response) => void } => {
  let resolve: (response: Response) => void = () => undefined;
  const promise = new Promise<Response>((done) => {
    resolve = done;
  });
  return { promise, resolve };
};

describe("SettingsPage", () => {
  beforeEach(() => {
    server.value = 30;
    server.settingsStatus = OK;
    server.changes = [];
    server.changesStatus = OK;
    server.patched = [];
    server.patch = null;
    server.changesGate = Promise.resolve();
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

  it("shows the loaded settings", async () => {
    await open();

    expect(screen.getByRole("heading", { level: 2, name: "Impostazioni" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 3, name: "Fatture" })).toBeInTheDocument();
    expect(field()).toHaveValue("30");
    expect(field()).toHaveAccessibleDescription(
      "Giorni dopo la data della fattura entro cui è atteso il pagamento. Si usa quando il cliente non ha termini propri. Valori ammessi: da 0 a 365.",
    );
    expect(screen.getByText("Predefinito: 30 giorni")).toBeInTheDocument();
    expect(restoreButton()).not.toBeInTheDocument();
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");
    expect(screen.getByText("Nessuna modifica")).toBeInTheDocument();
    expect(document.title).toBe("Generali · Impostazioni · NoFreeLunch");
    expect(
      within(screen.getByRole("navigation", { name: "Sezioni" })).getByRole("link", {
        name: "Impostazioni",
      }),
    ).toHaveAttribute("aria-current", "page");
  });

  it("saves with Enter, announces it and refreshes the history", async () => {
    const user = userEvent.setup();
    await open();

    await type(user, "45");
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(screen.getByRole("status")).toHaveTextContent("Salvato");
    });
    expect(server.patched).toEqual([{ values: [{ key: "payment_terms_days", value: 45 }] }]);
    expect(field()).toHaveValue("45");
    expect(field()).toHaveFocus();
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");
    expect(await screen.findByRole("cell", { name: "2 giorni" })).toBeInTheDocument();

    await type(user, "46");
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
    await type(user, "45");
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });

  it("sends once however often it is submitted, keeping what is typed meanwhile", async () => {
    const user = userEvent.setup();
    const pending = deferred();
    server.patch = () => pending.promise;
    await open();

    await type(user, "45");
    await user.keyboard("{Enter}");
    await user.keyboard("{Enter}");
    await user.click(saveButton());
    await type(user, "50");
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");
    server.value = 45;
    pending.resolve(Response.json(list(45)));

    await waitFor(() => {
      expect(saveButton()).toHaveAttribute("aria-disabled", "false");
    });
    expect(server.patched).toHaveLength(1);
    expect(field()).toHaveValue("50");
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
    await user.click(screen.getByRole("button", { name: "Annulla modifiche" }));
    expect(field()).toHaveValue("45");
  });

  const WRITTEN = [
    { text: "-5", sent: -5 },
    { text: "030", sent: 30 },
    { text: " 30 ", sent: 30 },
    { text: "30,5", sent: null },
    { text: "30.5", sent: null },
    { text: "1e3", sent: null },
    { text: "1.000", sent: null },
    { text: "99999999999999999999", sent: null },
  ];

  it.each(["typed", "pasted"].flatMap((way) => WRITTEN.map((entry) => ({ way, ...entry }))))(
    "sends $sent or refuses for $text $way",
    async ({ way, text, sent }) => {
      const user = userEvent.setup();
      server.value = 45;
      server.patch = () => Promise.resolve(problem(SERVER_ERROR, "internal_error"));
      await open();

      await user.clear(field());
      if (way === "typed") {
        await user.type(field(), text);
      } else {
        await user.paste(text);
      }
      expect(field()).toHaveValue(text);
      await user.keyboard("{Enter}");

      if (sent === null) {
        expect(screen.getByText("Valore non valido.")).toBeInTheDocument();
        expect(field()).toBeInvalid();
        expect(server.patched).toEqual([]);
      } else {
        await screen.findByRole("alert");
        expect(server.patched).toEqual([{ values: [{ key: "payment_terms_days", value: sent }] }]);
      }
      expect(field()).toHaveValue(text);
    },
  );

  it("shows the saved number in place of what was written", async () => {
    const user = userEvent.setup();
    await open();

    await type(user, " 030 ");
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");
    await type(user, "045");
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(field()).toHaveValue("45");
    });
  });

  it("keeps the old value typed back while the new one is being saved", async () => {
    const user = userEvent.setup();
    const pending = deferred();
    server.patch = () => pending.promise;
    await open();

    await type(user, "45");
    await user.keyboard("{Enter}");
    await type(user, "30");
    server.value = 45;
    pending.resolve(Response.json(list(45)));

    await waitFor(() => {
      expect(saveButton()).toHaveAttribute("aria-disabled", "false");
    });
    expect(field()).toHaveValue("30");
  });

  it("sends nothing while nothing changed", async () => {
    const user = userEvent.setup();
    await open();

    await user.click(saveButton());
    await user.keyboard("{Enter}");
    await user.click(field());
    await user.keyboard("{Enter}");

    expect(server.patched).toEqual([]);
  });

  it("discards back to the saved value, not the first loaded one", async () => {
    const user = userEvent.setup();
    await open();
    await type(user, "45");
    await user.click(saveButton());
    await waitFor(() => {
      expect(screen.getByRole("status")).toHaveTextContent("Salvato");
    });
    expect(saveButton()).toHaveFocus();

    await type(user, "90");
    await user.click(screen.getByRole("button", { name: "Annulla modifiche" }));

    expect(field()).toHaveValue("45");
  });

  it("shows a field error from the server next to the field", async () => {
    const user = userEvent.setup();
    server.patch = () =>
      Promise.resolve(
        problem(UNPROCESSABLE, "validation_failed", [
          { location: "body.values[0].value", code: "out_of_range" },
        ]),
      );
    await open();

    await type(user, "999");
    await user.keyboard("{Enter}");

    expect(await screen.findByText("Valore fuori dai limiti ammessi.")).toBeInTheDocument();
    expect(field()).toBeInvalid();
    expect(field()).toHaveValue("999");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await type(user, "99");
    expect(screen.queryByText("Valore fuori dai limiti ammessi.")).not.toBeInTheDocument();
  });

  it.each([
    { errors: null, way: "no field" },
    { errors: [{ location: "body.values", code: "invalid" }], way: "an unknown field" },
    {
      errors: [
        { location: "body.values[0].value", code: "invalid" },
        { location: "body.values[1].value", code: "invalid" },
      ],
      way: "a known and an unknown field",
    },
  ])("shows the general message for an error on $way", async ({ errors }) => {
    const user = userEvent.setup();
    server.patch = () => Promise.resolve(problem(UNPROCESSABLE, "validation_failed", errors));
    await open();

    await type(user, "45");
    await user.keyboard("{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent("Alcuni dati non sono validi.");
    expect(field()).toHaveValue("45");
    expect(saveButton()).toHaveAttribute("aria-disabled", "false");
  });

  it("asks for a value instead of sending an empty field", async () => {
    const user = userEvent.setup();
    await open();

    await type(user, "");
    expect(field()).toHaveValue("");
    await user.keyboard("{Enter}");

    expect(screen.getByText("Campo obbligatorio.")).toBeInTheDocument();
    expect(server.patched).toEqual([]);
  });

  it("sends a number typed with a leading zero", async () => {
    const user = userEvent.setup();
    await open();

    await type(user, "05");
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(server.patched).toEqual([{ values: [{ key: "payment_terms_days", value: 5 }] }]);
    });
  });

  it("puts the default back into the field, saved with Save", async () => {
    const user = userEvent.setup();
    server.value = 60;
    await open();

    await user.click(restoreButton() ?? document.body);
    expect(field()).toHaveValue("30");
    expect(field()).toHaveFocus();
    expect(restoreButton()).not.toBeInTheDocument();
    expect(server.patched).toEqual([]);
    await user.click(saveButton());

    await waitFor(() => {
      expect(screen.getByRole("status")).toHaveTextContent("Salvato");
    });
    expect(server.patched).toEqual([{ values: [{ key: "payment_terms_days", value: 30 }] }]);
  });

  it("discards back to the loaded value and drops the errors", async () => {
    const user = userEvent.setup();
    server.patch = () => Promise.resolve(problem(SERVER_ERROR, "internal_error"));
    await open();
    await type(user, "45");
    await user.keyboard("{Enter}");
    await screen.findByRole("alert");

    await user.click(screen.getByRole("button", { name: "Annulla modifiche" }));

    expect(field()).toHaveValue("30");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("takes refetched values only while the user has not edited", async () => {
    const user = userEvent.setup();
    await open();

    server.value = 10;
    await refetch();
    expect(field()).toHaveValue("10");
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");

    await type(user, "45");
    server.value = 20;
    await refetch();
    expect(field()).toHaveValue("45");
    await user.click(screen.getByRole("button", { name: "Annulla modifiche" }));
    expect(field()).toHaveValue("20");
  });

  it("asks before leaving with unsaved changes", async () => {
    const user = userEvent.setup();
    const { router } = await open();
    await type(user, "45");
    const home = within(screen.getByRole("navigation", { name: "Sezioni" })).getByRole("link", {
      name: "Home",
    });

    await user.click(home);
    await user.click(await screen.findByRole("button", { name: "Resta" }));
    expect(router.state.location.pathname).toBe("/settings");
    expect(field()).toHaveValue("45");
    expect(home).toHaveFocus();

    await user.click(home);
    await user.click(await screen.findByRole("button", { name: "Abbandona modifiche" }));
    expect(await screen.findByRole("heading", { level: 2, name: "Home" })).toBeInTheDocument();
  });

  it("does not ask after saving", async () => {
    const user = userEvent.setup();
    await open();
    await type(user, "45");
    await user.keyboard("{Enter}");
    await waitFor(() => {
      expect(screen.getByRole("status")).toHaveTextContent("Salvato");
    });

    await user.click(
      within(screen.getByRole("navigation", { name: "Sezioni" })).getByRole("link", {
        name: "Home",
      }),
    );

    expect(await screen.findByRole("heading", { level: 2, name: "Home" })).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("pages the history, keeping the old rows while loading", async () => {
    const user = userEvent.setup();
    server.changes = Array.from({ length: CHANGES }, (_, index) => change(index + 1));
    await open();
    expect(rows()).toHaveLength(PAGE_SIZE);
    expect(rows()[0]).toHaveTextContent("01/03/2026, 04:30Giorni di pagamento1 giorno2 giorni");
    expect(screen.queryByRole("img", { name: "Non ordinata" })).not.toBeInTheDocument();
    const gate = deferred();
    server.changesGate = gate.promise.then(() => undefined);

    await user.click(screen.getByRole("button", { name: "Pagina successiva" }));
    expect(rows()).toHaveLength(PAGE_SIZE);
    gate.resolve(new Response());

    await waitFor(() => {
      expect(rows()).toHaveLength(CHANGES - PAGE_SIZE);
    });
    expect(screen.getByText("21 - 25 di 25")).toBeInTheDocument();
  });

  it("shows the settings when the history fails", async () => {
    server.changesStatus = SERVER_ERROR;
    testRoutes(routes, "/settings");

    expect(await screen.findByRole("textbox")).toHaveValue("30");
    expect(await screen.findByRole("alert")).toHaveTextContent("Errore interno del server.");
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("shows the history when the settings fail", async () => {
    server.settingsStatus = SERVER_ERROR;
    server.changes = [change(1)];
    testRoutes(routes, "/settings");

    expect(await screen.findByRole("alert")).toHaveTextContent("Errore interno del server.");
    expect(await screen.findByRole("table")).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });

  it("is translated in English", async () => {
    await i18n.changeLanguage("en");
    server.changes = [{ ...change(1), old_value: true, new_value: false }];
    testRoutes(routes, "/settings");

    expect(await screen.findByRole("textbox", { name: "Payment terms" })).toHaveValue("30");
    expect(screen.getByRole("heading", { level: 2, name: "Settings" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 3, name: "Invoices" })).toBeInTheDocument();
    expect(screen.getByText("Default: 30 days")).toBeInTheDocument();
    expect(await screen.findByRole("cell", { name: "On" })).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "Off" })).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: "Old value" })).toBeInTheDocument();
  });
});

describe("SettingsPage with the stock setting", () => {
  beforeEach(() => {
    let allowed = true;
    let changes: Change[] = [];
    const stock = (): components["schemas"]["SettingList"] => ({
      items: [
        {
          key: "allow_negative_stock",
          section: "stock",
          type: "boolean",
          value: allowed,
          default_value: true,
        },
      ],
    });
    vi.mocked(fetch).mockImplementation(async (input) => {
      if (!(input instanceof Request)) {
        throw new TypeError("unexpected input");
      }
      const { pathname } = new URL(input.url);
      if (pathname === "/api/v1/version") {
        return Response.json({ version: "1.2.3" });
      }
      if (pathname === "/api/v1/settings/changes") {
        return Response.json({ items: changes, total: changes.length });
      }
      if (input.method === "PATCH") {
        const body = (await input.json()) as components["schemas"]["UpdateSettingsBody"];
        server.patched.push(body);
        allowed = body.values[0]?.value === true;
        changes = [
          {
            id: changes.length + 1,
            key: "allow_negative_stock",
            old_value: !allowed,
            new_value: allowed,
            changed_at: "2026-03-01T12:30:00Z",
          },
          ...changes,
        ];
      }
      return Response.json(stock());
    });
    server.patched = [];
  });

  it("turns it off, restores the default and lists the changes as on and off", async () => {
    const user = userEvent.setup();
    testRoutes(routes, "/settings");
    const toggle = await screen.findByRole("switch", { name: "Consenti giacenza sotto zero" });
    expect(screen.getByRole("heading", { level: 3, name: "Magazzino" })).toBeInTheDocument();
    expect(toggle).toBeChecked();
    expect(screen.getByText("Predefinito: Attivo")).toBeInTheDocument();

    await user.click(toggle);
    await user.click(saveButton());

    expect(await screen.findByRole("cell", { name: "Non attivo" })).toBeInTheDocument();
    expect(server.patched).toEqual([{ values: [{ key: "allow_negative_stock", value: false }] }]);
    await user.click(
      screen.getByRole("button", {
        name: "Ripristina predefinito: Consenti giacenza sotto zero",
      }),
    );
    expect(toggle).toBeChecked();
    await user.click(saveButton());
    await waitFor(() => {
      expect(screen.getAllByRole("cell", { name: "Attivo" })).toHaveLength(2);
    });
  });
});
