import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";

type ManagedVatRate = components["schemas"]["ManagedVatRate"];
type Problem = components["schemas"]["Problem"];
type Sent = { method: string; path: string; body: unknown };

const CREATED = 201;
const UNPROCESSABLE = 422;
const CONFLICT = 409;
const INTERNAL = 500;

const ordinary: ManagedVatRate = {
  id: 1,
  percentage: "22",
  description: "Aliquota ordinaria",
  exemption_reason: "",
  archived: false,
  default: true,
  version: 1,
};
const exempt: ManagedVatRate = {
  id: 2,
  percentage: "0",
  description: "Esente",
  exemption_reason: "Operazione di prova",
  archived: false,
  default: false,
  version: 1,
};
const old: ManagedVatRate = {
  id: 3,
  percentage: "8.25",
  description: "Vecchia aliquota",
  exemption_reason: "",
  archived: true,
  default: false,
  version: 4,
};

let stored: ManagedVatRate[] = [];
let sent: Sent[] = [];
let refusal: Problem | null = null;

const refuse = (status: number, code: Problem["code"], errors: Problem["errors"] = []): void => {
  refusal = { title: "refused", status, code, errors };
};

const answer = async (input: RequestInfo | URL): Promise<Response> => {
  if (!(input instanceof Request)) {
    return Response.json({ version: "1.2.3" });
  }
  const url = new URL(input.url);
  const match = /^\/api\/v1\/vat-rates(?:\/(\d+))?(?:\/(archive|restore|default))?$/.exec(
    url.pathname,
  );
  if (match === null) {
    return Response.json({ version: "1.2.3" });
  }
  const [, id, action] = match;
  const found = stored.find((rate) => String(rate.id) === id);
  if (input.method === "GET") {
    if (id !== undefined) {
      return Response.json(found);
    }
    const status = url.searchParams.get("status");
    return Response.json({
      items: stored.filter((rate) => status === "all" || rate.archived === (status === "archived")),
    });
  }
  const text = await input.text();
  const body: unknown = text === "" ? null : JSON.parse(text);
  sent.push({ method: input.method, path: url.pathname, body });
  if (refusal !== null) {
    return Response.json(refusal, {
      status: refusal.status,
      headers: { "Content-Type": "application/problem+json" },
    });
  }
  if (found !== undefined && action === "default") {
    const chosen = { ...found, default: true, version: found.version + 1 };
    stored = stored.map((rate) =>
      rate.id === chosen.id ? chosen : { ...rate, default: false, version: rate.version + 1 },
    );
    return Response.json(chosen);
  }
  if (found !== undefined && action !== undefined) {
    const changed = { ...found, archived: action === "archive", version: found.version + 1 };
    stored = stored.map((rate) => (rate.id === changed.id ? changed : rate));
    return Response.json(changed);
  }
  const draft = body as components["schemas"]["VatRateInput"];
  const saved: ManagedVatRate = {
    ...draft,
    id: found?.id ?? stored.length + 1,
    default: found?.default ?? false,
    archived: found?.archived ?? false,
    version: draft.version + 1,
  };
  stored =
    found === undefined
      ? [...stored, saved]
      : stored.map((rate) => (rate.id === saved.id ? saved : rate));
  return Response.json(saved, { status: found === undefined ? CREATED : 200 });
};

const open = async (): Promise<UserEvent> => {
  const user = userEvent.setup();
  testRoutes(routes, "/settings/vat-rates");
  await screen.findByText("Aliquota ordinaria");
  return user;
};

const button = (name: string): HTMLElement => screen.getByRole("button", { name });
const field = (name: RegExp): HTMLElement => screen.getByRole("textbox", { name });
const percentage = (): HTMLElement => field(/^Percentuale/);
const description = (): HTMLElement => field(/^Descrizione/);
const reason = (): HTMLElement | null =>
  screen.queryByRole("textbox", { name: /^Motivo dell'esenzione/ });
const row = (text: string): HTMLElement => {
  const found = screen.getByText(text).closest("tr");
  if (found === null) {
    throw new Error("row not found");
  }
  return found;
};

const create = async (user: UserEvent): Promise<void> => {
  await user.click(button("Nuova aliquota"));
  await screen.findByRole("dialog", { name: "Nuova aliquota" });
};

const edit = async (user: UserEvent, name: string): Promise<void> => {
  await user.click(button(`Modifica: ${name}`));
  await screen.findByRole("dialog", { name: "Modifica aliquota" });
};

const closed = async (): Promise<void> => {
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
};

describe("VatRatesPage", () => {
  beforeEach(() => {
    stored = [ordinary, exempt, old];
    sent = [];
    refusal = null;
    vi.mocked(fetch).mockImplementation(answer);
  });

  it("lists the active rates with percentage, reason and status", async () => {
    await open();

    expect(document.title).toBe("Aliquote IVA · Impostazioni · NoFreeLunch");
    expect(screen.getByRole("link", { name: "Aliquote IVA" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(within(row("Aliquota ordinaria")).getByText("22%")).toBeInTheDocument();
    expect(within(row("Esente")).getAllByText("Operazione di prova")).not.toHaveLength(0);
    expect(within(row("Esente")).getAllByText("Attiva")).not.toHaveLength(0);
    expect(screen.queryByText("Vecchia aliquota")).not.toBeInTheDocument();
  });

  it("filters the archived rates and all of them", async () => {
    const user = await open();

    await user.click(screen.getByRole("radio", { name: "Archiviate" }));

    expect(await screen.findByText("Vecchia aliquota")).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByText("Aliquota ordinaria")).not.toBeInTheDocument();
    });
    expect(within(row("Vecchia aliquota")).getByText("8,25%")).toBeInTheDocument();

    await user.click(screen.getByRole("radio", { name: "Tutte" }));

    expect(await screen.findByText("Aliquota ordinaria")).toBeInTheDocument();
    expect(screen.getByText("Vecchia aliquota")).toBeInTheDocument();
  });

  it("creates a rate without a reason and focuses its row", async () => {
    const user = await open();
    await create(user);
    await user.type(percentage(), "4,5");
    await user.type(description(), "Ridotta di prova");

    await user.click(button("Salva"));

    await closed();
    expect(await screen.findByText("Ridotta di prova")).toBeInTheDocument();
    expect(sent).toEqual([
      {
        method: "POST",
        path: "/api/v1/vat-rates",
        body: {
          percentage: "4.5",
          description: "Ridotta di prova",
          exemption_reason: "",
          version: 0,
        },
      },
    ]);
    await waitFor(() => {
      expect(button("Modifica: Ridotta di prova")).toHaveFocus();
    });
  });

  it("asks for the reason only when the percentage is zero and sends it empty otherwise", async () => {
    const user = await open();
    await create(user);
    expect(reason()).not.toBeInTheDocument();
    await user.type(percentage(), "0");
    await user.type(description(), "Fuori campo");

    await user.click(button("Salva"));

    expect(reason()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(reason()).toHaveFocus();
    expect(sent).toEqual([]);

    await user.type(field(/^Motivo/), "Motivo di prova");
    await user.clear(percentage());
    await user.type(percentage(), "10");
    expect(reason()).not.toBeInTheDocument();
    await user.click(button("Salva"));

    await closed();
    expect(sent[0]?.body).toMatchObject({ percentage: "10", exemption_reason: "" });
  });

  it("never sends invalid or missing values", async () => {
    const user = await open();
    await create(user);
    await user.type(percentage(), "22%");

    await user.click(button("Salva"));

    expect(percentage()).toHaveAccessibleDescription("Valore non valido.");
    expect(percentage()).toHaveValue("22%");
    expect(percentage()).toHaveFocus();
    expect(description()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(sent).toEqual([]);
  });

  it("shows the server field errors next to the fields", async () => {
    const user = await open();
    await edit(user, "Aliquota ordinaria");
    await user.clear(percentage());
    await user.type(percentage(), "21");
    refuse(UNPROCESSABLE, "validation_failed", [
      { location: "body.percentage", code: "in_use" },
      { location: "body.description", code: "already_used" },
    ]);

    await user.click(button("Salva"));

    await waitFor(() => {
      expect(percentage()).toHaveAccessibleDescription(
        "Aliquota già usata: la percentuale non si può cambiare. Archiviala e creane una nuova.",
      );
    });
    expect(description()).toHaveAccessibleDescription("Valore già usato.");
    expect(percentage()).toHaveValue("21");
    expect(percentage()).toHaveFocus();
  });

  it("keeps the input on an outdated rate and reloads it on request", async () => {
    const user = await open();
    await edit(user, "Aliquota ordinaria");
    await user.type(description(), " mia");
    refuse(CONFLICT, "outdated");
    stored = [{ ...ordinary, description: "Cambiata altrove", version: 2 }, exempt, old];

    await user.click(button("Salva"));

    expect(await screen.findByRole("alert")).toHaveTextContent("modificati nel frattempo");
    expect(description()).toHaveValue("Aliquota ordinaria mia");

    await user.click(button("Ricarica"));
    const confirm = await screen.findByRole("dialog", { name: "Ricaricare i dati?" });
    await user.click(within(confirm).getByRole("button", { name: "Ricarica" }));

    await waitFor(() => {
      expect(description()).toHaveValue("Cambiata altrove");
    });
    refusal = null;
    await user.type(description(), "!");
    await user.click(button("Salva"));
    await closed();
    expect(sent.at(-1)?.body).toMatchObject({ version: 2 });
  });

  it("closes only the reload question with Escape", async () => {
    const user = await open();
    await edit(user, "Aliquota ordinaria");
    await user.type(description(), " mia");
    refuse(CONFLICT, "outdated");
    await user.click(button("Salva"));
    await user.click(await screen.findByRole("button", { name: "Ricarica" }));
    await screen.findByRole("dialog", { name: "Ricaricare i dati?" });

    await user.keyboard("{Escape}");

    await waitFor(() => {
      expect(screen.queryByRole("dialog", { name: "Ricaricare i dati?" })).not.toBeInTheDocument();
    });
    expect(screen.queryByRole("dialog", { name: "Modifiche non salvate" })).not.toBeInTheDocument();
    expect(description()).toHaveValue("Aliquota ordinaria mia");
  });

  it("shows a general error above the buttons with the input kept", async () => {
    const user = await open();
    await edit(user, "Aliquota ordinaria");
    await user.type(description(), " mia");
    refuse(INTERNAL, "internal_error");

    await user.click(button("Salva"));

    expect(await screen.findByRole("alert")).toHaveTextContent("Errore interno del server.");
    expect(description()).toHaveValue("Aliquota ordinaria mia");
  });

  it("closes an unchanged dialog at once and returns the focus", async () => {
    const user = await open();
    await edit(user, "Esente");

    await user.keyboard("{Escape}");

    await closed();
    await waitFor(() => {
      expect(button("Modifica: Esente")).toHaveFocus();
    });

    await create(user);
    await user.click(button("Chiudi"));

    await closed();
    await waitFor(() => {
      expect(button("Nuova aliquota")).toHaveFocus();
    });
  });

  it("asks before closing a changed dialog", async () => {
    const user = await open();
    await edit(user, "Aliquota ordinaria");
    await user.type(description(), " mia");

    await user.keyboard("{Escape}");
    const question = await screen.findByRole("dialog", { name: "Modifiche non salvate" });
    await user.click(within(question).getByRole("button", { name: "Resta" }));

    expect(description()).toHaveValue("Aliquota ordinaria mia");
    expect(description()).toHaveFocus();

    await user.keyboard("{Escape}");
    await screen.findByRole("dialog", { name: "Modifiche non salvate" });
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: "Modifiche non salvate" }),
      ).not.toBeInTheDocument();
    });
    expect(screen.getByRole("dialog", { name: "Modifica aliquota" })).toBeInTheDocument();

    await user.click(button("Chiudi"));
    await user.click(await screen.findByRole("button", { name: "Abbandona modifiche" }));

    await closed();
    expect(sent).toEqual([]);
    await waitFor(() => {
      expect(button("Modifica: Aliquota ordinaria")).toHaveFocus();
    });
  });

  it("stays open while saving and shows the saved rate", async () => {
    const user = await open();
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    vi.mocked(fetch).mockImplementation(async (input) => {
      if (input instanceof Request && input.method === "PUT") {
        await held;
      }
      return await answer(input);
    });
    await edit(user, "Aliquota ordinaria");
    await user.type(description(), " nuova");
    await user.click(button("Salva"));

    await user.keyboard("{Escape}");
    expect(screen.getAllByRole("dialog", { hidden: true })).toHaveLength(1);
    release();

    await closed();
    expect(await screen.findByText("Aliquota ordinaria nuova")).toBeInTheDocument();
  });

  it("does not take the focus from a dialog opened in the meantime", async () => {
    const user = await open();
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await edit(user, "Esente");
    vi.mocked(fetch).mockImplementation(async (input) => {
      await held;
      return await answer(input);
    });
    await user.keyboard("{Escape}");
    await closed();
    await create(user);
    await user.type(percentage(), "1");
    release();
    await waitFor(() => {
      expect(vi.mocked(fetch).mock.settledResults.at(-1)?.type).toBe("fulfilled");
    });
    await user.keyboard("0");

    expect(percentage()).toHaveValue("10");
  });

  it("asks before leaving the page with a changed dialog", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes, "/settings/vat-rates");
    await screen.findByText("Aliquota ordinaria");
    await edit(user, "Aliquota ordinaria");
    await user.type(description(), " mia");

    await act(() => router.navigate("/settings"));

    expect(
      await screen.findByRole("dialog", { name: "Modifiche non salvate" }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/settings/vat-rates");
  });

  it("archives after confirmation, updates the list and moves the focus", async () => {
    const user = await open();

    await user.click(within(row("Esente")).getByRole("button", { name: "Archivia: Esente" }));
    const dialog = await screen.findByRole("dialog", { name: "Archiviare l'aliquota?" });
    await user.click(within(dialog).getByRole("button", { name: "Archivia" }));

    await waitFor(() => {
      expect(screen.queryByText("Esente")).not.toBeInTheDocument();
    });
    expect(sent).toEqual([{ method: "POST", path: "/api/v1/vat-rates/2/archive", body: null }]);
    await waitFor(() => {
      expect(button("Nuova aliquota")).toHaveFocus();
    });
  });

  it("restores directly and keeps the focus on the row", async () => {
    const user = await open();
    await user.click(screen.getByRole("radio", { name: "Tutte" }));
    await screen.findByText("Vecchia aliquota");

    await user.click(button("Ripristina: Vecchia aliquota"));

    await waitFor(() => {
      expect(
        within(row("Vecchia aliquota")).getByRole("button", {
          name: "Archivia: Vecchia aliquota",
        }),
      ).toBeInTheDocument();
    });
    expect(sent).toEqual([{ method: "POST", path: "/api/v1/vat-rates/3/restore", body: null }]);
    await waitFor(() => {
      expect(button("Modifica: Vecchia aliquota")).toHaveFocus();
    });
  });

  it("sends the current version after a restore", async () => {
    const user = await open();
    await user.click(screen.getByRole("radio", { name: "Tutte" }));
    await screen.findByText("Vecchia aliquota");
    const change = async (name: string): Promise<void> => {
      await edit(user, name);
      await user.type(description(), "!");
      await user.click(button("Salva"));
      await closed();
    };

    await change("Vecchia aliquota");
    await user.click(await screen.findByRole("button", { name: "Ripristina: Vecchia aliquota!" }));
    await screen.findByRole("button", { name: /^Archivia: Vecchia/ });
    await change("Vecchia aliquota!");

    expect(sent.map(({ body }) => body)).toEqual([
      expect.objectContaining({ version: old.version }),
      null,
      expect.objectContaining({ version: old.version + 2 }),
    ]);
  });

  it("says why a rate could not be restored", async () => {
    const user = await open();
    await user.click(screen.getByRole("radio", { name: "Archiviate" }));
    await screen.findByText("Vecchia aliquota");
    refuse(UNPROCESSABLE, "validation_failed", [
      { location: "body.description", code: "already_used" },
    ]);

    await user.click(button("Ripristina: Vecchia aliquota"));

    expect(await screen.findByRole("alert")).toHaveTextContent("Valore già usato.");
    await waitFor(() => {
      expect(button("Modifica: Vecchia aliquota")).toHaveFocus();
    });
  });

  it("marks the default, which cannot be archived or chosen again", async () => {
    await open();

    expect(within(row("Aliquota ordinaria")).getByText("Predefinita")).toBeInTheDocument();
    expect(within(row("Esente")).queryByText("Predefinita")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /(Archivia|predefinita): Aliquota ordinaria/ }),
    ).not.toBeInTheDocument();
    expect(button("Imposta come predefinita: Esente")).toBeInTheDocument();
  });

  it("offers no default for an archived rate", async () => {
    const user = await open();

    await user.click(screen.getByRole("radio", { name: "Archiviate" }));
    await screen.findByText("Vecchia aliquota");

    expect(
      screen.queryByRole("button", { name: "Imposta come predefinita: Vecchia aliquota" }),
    ).not.toBeInTheDocument();
  });

  it("makes a rate the default and keeps the focus on its row", async () => {
    const user = await open();

    await user.click(button("Imposta come predefinita: Esente"));

    await waitFor(() => {
      expect(within(row("Esente")).getByText("Predefinita")).toBeInTheDocument();
    });
    expect(within(row("Aliquota ordinaria")).queryByText("Predefinita")).not.toBeInTheDocument();
    expect(sent).toEqual([{ method: "POST", path: "/api/v1/vat-rates/2/default", body: null }]);
    await waitFor(() => {
      expect(button("Modifica: Esente")).toHaveFocus();
    });
  });

  it("says why a rate could not be made the default", async () => {
    const user = await open();
    refuse(CONFLICT, "default_archived");

    await user.click(button("Imposta come predefinita: Esente"));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Questa voce è archiviata: ripristinala prima.",
    );
  });

  it("says why the default could not be archived", async () => {
    const user = await open();
    refuse(CONFLICT, "default_required");

    await user.click(button("Archivia: Esente"));
    const dialog = await screen.findByRole("dialog", { name: "Archiviare l'aliquota?" });
    await user.click(within(dialog).getByRole("button", { name: "Archivia" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "La voce predefinita non può essere archiviata",
    );
  });

  it("starts a product opened afterwards with the new default", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes, "/products/new");
    const offered = (): HTMLElement => screen.getByRole("combobox", { name: "Aliquota IVA" });
    await screen.findByRole("form", { name: "Scheda prodotto" });
    expect(offered()).toHaveValue("22% - Aliquota ordinaria");

    await act(() => router.navigate("/settings/vat-rates"));
    await user.click(
      await screen.findByRole("button", { name: "Imposta come predefinita: Esente" }),
    );
    await screen.findByRole("button", { name: "Imposta come predefinita: Aliquota ordinaria" });
    await act(() => router.navigate("/products/new"));

    await screen.findByRole("form", { name: "Scheda prodotto" });
    expect(offered()).toHaveValue("0% - Esente");
  });

  it("is translated in English and writes percentages with a point", async () => {
    await i18n.changeLanguage("en");
    const user = userEvent.setup();
    stored = [{ ...ordinary, percentage: "8.25" }];
    testRoutes(routes, "/settings/vat-rates");

    expect(await screen.findByText("8.25%")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "VAT rates" })).toBeInTheDocument();
    await user.click(button("Edit: Aliquota ordinaria"));
    await screen.findByRole("dialog", { name: "Edit VAT rate" });
    expect(field(/^Percentage/)).toHaveValue("8.25");
  });

  it("names the rate in each archive button and has no paging footer", async () => {
    await open();

    expect(
      screen.queryByRole("button", { name: "Archivia: Aliquota ordinaria" }),
    ).not.toBeInTheDocument();
    expect(button("Archivia: Esente")).toHaveTextContent("Archivia");
    expect(screen.queryByRole("button", { name: "Pagina successiva" })).not.toBeInTheDocument();
  });
});
