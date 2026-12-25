import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";
import { termLength } from "./termLength";

type PaymentTerm = components["schemas"]["PaymentTerm"];
type Problem = components["schemas"]["Problem"];
type Sent = { method: string; path: string; body: unknown };

const CREATED = 201;
const UNPROCESSABLE = 422;
const CONFLICT = 409;
const INTERNAL = 500;

const standard: PaymentTerm = {
  id: 1,
  description: "Trenta giorni",
  days: 30,
  end_of_month: false,
  default: true,
  archived: false,
  version: 1,
};
const immediate: PaymentTerm = {
  id: 2,
  description: "Alla consegna",
  days: 0,
  end_of_month: false,
  default: false,
  archived: false,
  version: 1,
};
const old: PaymentTerm = {
  id: 3,
  description: "Vecchio termine",
  days: 90,
  end_of_month: false,
  default: false,
  archived: true,
  version: 4,
};

let stored: PaymentTerm[] = [];
let sent: Sent[] = [];
let listed: string[] = [];
let refusal: Problem | null = null;
let listFails = false;

const refuse = (status: number, code: Problem["code"], errors: Problem["errors"] = []): void => {
  refusal = { title: "refused", status, code, errors };
};

const answer = async (input: RequestInfo | URL): Promise<Response> => {
  if (!(input instanceof Request)) {
    return Response.json({ version: "1.2.3" });
  }
  const url = new URL(input.url);
  const match = /^\/api\/v1\/payment-terms(?:\/(\d+))?(?:\/(archive|restore|default))?$/.exec(
    url.pathname,
  );
  if (match === null) {
    return Response.json({ version: "1.2.3" });
  }
  const [, id, action] = match;
  const found = stored.find((item) => String(item.id) === id);
  if (input.method === "GET") {
    if (id !== undefined) {
      return Response.json(found);
    }
    listed.push(url.search);
    if (listFails) {
      return Response.json(
        { title: "x", status: INTERNAL, code: "internal_error", errors: null },
        { status: INTERNAL },
      );
    }
    const status = url.searchParams.get("status");
    return Response.json({
      items: stored.filter((item) => status === "all" || item.archived === (status === "archived")),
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
    stored = stored.map((item) => ({ ...item, default: item.id === found.id }));
    return Response.json({ ...found, default: true });
  }
  if (found !== undefined && action !== undefined) {
    const changed = { ...found, archived: action === "archive", version: found.version + 1 };
    stored = stored.map((item) => (item.id === changed.id ? changed : item));
    return Response.json(changed);
  }
  const draft = body as components["schemas"]["PaymentTermInput"];
  const saved: PaymentTerm = {
    ...draft,
    id: found?.id ?? stored.length + 1,
    default: found?.default ?? false,
    archived: found?.archived ?? false,
    version: draft.version + 1,
  };
  stored =
    found === undefined
      ? [...stored, saved]
      : stored.map((item) => (item.id === saved.id ? saved : item));
  return Response.json(saved, { status: found === undefined ? CREATED : 200 });
};

const open = async (): Promise<UserEvent> => {
  const user = userEvent.setup();
  testRoutes(routes, "/settings/payment-terms");
  await screen.findByRole("button", { name: "Modifica: Trenta giorni" });
  return user;
};

const button = (name: string): HTMLElement => screen.getByRole("button", { name });
const field = (name: RegExp): HTMLElement => screen.getByRole("textbox", { name });
const description = (): HTMLElement => field(/^Descrizione/);
const days = (): HTMLElement => field(/^Giorni/);
const row = (name: string): HTMLElement => {
  const found = button(`Modifica: ${name}`).closest("tr");
  if (found === null) {
    throw new Error("row not found");
  }
  return found;
};

const create = async (user: UserEvent): Promise<void> => {
  await user.click(button("Nuovo termine"));
  await screen.findByRole("dialog", { name: "Nuovo termine di pagamento" });
};

const edit = async (user: UserEvent, name: string): Promise<void> => {
  await user.click(button(`Modifica: ${name}`));
  await screen.findByRole("dialog", { name: "Modifica termine di pagamento" });
};

const closed = async (): Promise<void> => {
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
};

describe("PaymentTermsPage", () => {
  beforeEach(() => {
    stored = [standard, immediate, old];
    sent = [];
    listed = [];
    refusal = null;
    listFails = false;
    vi.mocked(fetch).mockImplementation(answer);
  });

  it("lists the active terms in the tab after the VAT rates", async () => {
    await open();

    expect(document.title).toBe("Termini di pagamento · Impostazioni · NoFreeLunch");
    const tabs = within(
      screen.getByRole("navigation", { name: "Schede delle impostazioni" }),
    ).getAllByRole("link");
    expect(tabs.map((tab) => tab.textContent)).toEqual([
      "Generali",
      "Azienda",
      "Aliquote IVA",
      "Termini di pagamento",
      "Numerazioni",
    ]);
    expect(tabs[3]).toHaveAttribute("aria-current", "page");
    expect(within(row("Trenta giorni")).getByText("30 giorni")).toBeInTheDocument();
    expect(within(row("Alla consegna")).getByText("0 giorni")).toBeInTheDocument();
    expect(within(row("Alla consegna")).getAllByText("Attivo")).not.toHaveLength(0);
    expect(
      screen.queryByRole("button", { name: "Modifica: Vecchio termine" }),
    ).not.toBeInTheDocument();
    expect(listed).toEqual(["?status=active"]);
  });

  it("marks the default and offers each row its own actions", async () => {
    const user = await open();

    expect(within(row("Trenta giorni")).getByText("Predefinito")).toBeInTheDocument();
    expect(within(row("Alla consegna")).queryByText("Predefinito")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Archivia: Trenta giorni" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Imposta come predefinito: Trenta giorni" }),
    ).not.toBeInTheDocument();
    expect(button("Archivia: Alla consegna")).toBeInTheDocument();
    expect(button("Imposta come predefinito: Alla consegna")).toBeInTheDocument();

    await user.click(screen.getByRole("radio", { name: "Archiviati" }));

    await screen.findByRole("button", { name: "Ripristina: Vecchio termine" });
    expect(
      screen.queryByRole("button", { name: "Imposta come predefinito: Vecchio termine" }),
    ).not.toBeInTheDocument();
  });

  it("filters all of them and says when there are none", async () => {
    const user = await open();

    await user.click(screen.getByRole("radio", { name: "Tutti" }));
    expect(
      await screen.findByRole("button", { name: "Modifica: Vecchio termine" }),
    ).toBeInTheDocument();

    stored = [standard];
    await user.click(screen.getByRole("radio", { name: "Archiviati" }));
    expect(await screen.findByText("Nessun termine di pagamento")).toBeInTheDocument();
  });

  it("shows the failure of the list", async () => {
    listFails = true;
    testRoutes(routes, "/settings/payment-terms");

    expect(await screen.findByRole("alert")).toHaveTextContent("Errore interno del server.");
  });

  it("creates a term and focuses its row", async () => {
    const user = await open();
    await create(user);
    expect(description()).toHaveFocus();
    expect(description()).toBeRequired();
    expect(days()).toHaveAttribute("aria-required", "true");
    expect(days()).toHaveValue("");
    await user.type(description(), " Sessanta giorni ");
    await user.type(days(), "60");

    await user.click(button("Salva"));

    await closed();
    await waitFor(() => {
      expect(button("Modifica: Sessanta giorni")).toHaveFocus();
    });
    expect(sent).toEqual([
      {
        method: "POST",
        path: "/api/v1/payment-terms",
        body: { description: "Sessanta giorni", days: 60, end_of_month: false, version: 0 },
      },
    ]);
  });

  it("never sends missing values", async () => {
    const user = await open();
    await create(user);
    await user.type(description(), " ");

    await user.click(button("Salva"));

    expect(description()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(description()).toHaveFocus();
    expect(days()).toHaveAccessibleDescription(/Campo obbligatorio\./);
    expect(sent).toEqual([]);
  });

  it.each([
    ["1,5", "Valore non valido."],
    ["366", "Valore fuori dai limiti ammessi."],
    ["-1", "Valore fuori dai limiti ammessi."],
  ])("refuses %s days", async (text, message) => {
    const user = await open();
    await create(user);
    await user.type(description(), "Prova");
    await user.type(days(), text);

    await user.click(button("Salva"));

    expect(days().getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByText(message)).toBeInTheDocument();
    expect(days()).toHaveFocus();
    expect(sent).toEqual([]);
  });

  it("edits a term with its current values", async () => {
    const user = await open();
    await edit(user, "Alla consegna");
    expect(days()).toHaveValue("0");
    await user.clear(days());
    await user.type(days(), "365");

    await user.click(button("Salva"));

    await closed();
    expect(sent).toEqual([
      {
        method: "PUT",
        path: "/api/v1/payment-terms/2",
        body: { description: "Alla consegna", days: 365, end_of_month: false, version: 1 },
      },
    ]);
  });

  it("shows a used description at its field", async () => {
    const user = await open();
    await create(user);
    await user.type(description(), "Trenta giorni");
    await user.type(days(), "30");
    refuse(UNPROCESSABLE, "validation_failed", [
      { location: "body.description", code: "already_used" },
    ]);

    await user.click(button("Salva"));

    await waitFor(() => {
      expect(description()).toHaveAccessibleDescription("Valore già usato.");
    });
    expect(description()).toHaveFocus();
  });

  it("keeps the input on an outdated term and reloads it on request", async () => {
    const user = await open();
    await edit(user, "Alla consegna");
    await user.type(description(), " mia");
    refuse(CONFLICT, "outdated");
    stored = [standard, { ...immediate, description: "Cambiato altrove", version: 2 }, old];

    await user.click(button("Salva"));

    expect(await screen.findByRole("alert")).toHaveTextContent("modificati nel frattempo");
    await user.click(button("Ricarica"));
    const question = await screen.findByRole("dialog", { name: "Ricaricare i dati?" });
    await user.click(within(question).getByRole("button", { name: "Ricarica" }));
    await waitFor(() => {
      expect(description()).toHaveValue("Cambiato altrove");
    });
  });

  it("asks before closing a changed dialog and returns the focus", async () => {
    const user = await open();
    await edit(user, "Alla consegna");
    await user.type(description(), " mia");

    await user.keyboard("{Escape}");
    await user.click(await screen.findByRole("button", { name: "Abbandona modifiche" }));

    await closed();
    expect(sent).toEqual([]);
    await waitFor(() => {
      expect(button("Modifica: Alla consegna")).toHaveFocus();
    });
  });

  it("asks before leaving the page with a changed dialog", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes, "/settings/payment-terms");
    await screen.findByRole("button", { name: "Modifica: Alla consegna" });
    await edit(user, "Alla consegna");
    await user.type(description(), " mia");

    await act(() => router.navigate("/settings"));

    expect(
      await screen.findByRole("dialog", { name: "Modifiche non salvate" }),
    ).toBeInTheDocument();
  });

  it("makes another term the default and keeps the focus on its row", async () => {
    const user = await open();

    await user.click(button("Imposta come predefinito: Alla consegna"));

    await waitFor(() => {
      expect(within(row("Alla consegna")).getByText("Predefinito")).toBeInTheDocument();
    });
    expect(within(row("Trenta giorni")).queryByText("Predefinito")).not.toBeInTheDocument();
    expect(sent).toEqual([{ method: "POST", path: "/api/v1/payment-terms/2/default", body: null }]);
    await waitFor(() => {
      expect(button("Modifica: Alla consegna")).toHaveFocus();
    });
  });

  it("archives after confirmation and moves the focus", async () => {
    const user = await open();

    await user.click(button("Archivia: Alla consegna"));
    const dialog = await screen.findByRole("dialog", {
      name: "Archiviare il termine di pagamento?",
    });
    await user.click(within(dialog).getByRole("button", { name: "Archivia" }));

    await waitFor(() => {
      expect(
        screen.queryByRole("button", { name: "Modifica: Alla consegna" }),
      ).not.toBeInTheDocument();
    });
    expect(sent).toEqual([{ method: "POST", path: "/api/v1/payment-terms/2/archive", body: null }]);
    await waitFor(() => {
      expect(button("Nuovo termine")).toHaveFocus();
    });
  });

  it("restores directly and keeps the focus on the row", async () => {
    const user = await open();
    await user.click(screen.getByRole("radio", { name: "Tutti" }));
    await screen.findByRole("button", { name: "Modifica: Vecchio termine" });

    await user.click(button("Ripristina: Vecchio termine"));

    await screen.findByRole("button", { name: "Archivia: Vecchio termine" });
    expect(sent).toEqual([{ method: "POST", path: "/api/v1/payment-terms/3/restore", body: null }]);
    await waitFor(() => {
      expect(button("Modifica: Vecchio termine")).toHaveFocus();
    });
  });

  it.each([
    ["default_required", "La voce predefinita non può essere archiviata"],
    ["default_archived", "Questa voce è archiviata: ripristinala prima."],
  ] as const)("says why an action was refused: %s", async (code, text) => {
    const user = await open();
    refuse(CONFLICT, code);

    await user.click(button("Imposta come predefinito: Alla consegna"));

    expect(await screen.findByRole("alert")).toHaveTextContent(text);
    expect(screen.getByRole("alert")).toHaveTextContent("Alla consegna");
  });

  it("is translated in English", async () => {
    await i18n.changeLanguage("en");
    const user = userEvent.setup();
    testRoutes(routes, "/settings/payment-terms");

    expect(await screen.findByRole("button", { name: "Edit: Trenta giorni" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Payment terms" })).toBeInTheDocument();
    await user.click(button("Edit: Alla consegna"));
    await screen.findByRole("dialog", { name: "Edit payment term" });
    expect(field(/^Days/)).toHaveValue("0");
  });

  const endOfMonth = (): HTMLElement => screen.getByRole("switch", { name: "Fine mese" });
  const monthly: PaymentTerm = {
    id: 4,
    description: "Sessanta fine mese",
    days: 60,
    end_of_month: true,
    default: false,
    archived: false,
    version: 2,
  };
  const notWholeMonths = "Con fine mese i giorni devono essere multipli di 30.";

  it("creates a term that runs to the end of the month", async () => {
    const user = await open();
    await create(user);
    expect(endOfMonth()).not.toBeChecked();
    expect(endOfMonth()).toHaveAccessibleDescription(
      "Ogni 30 giorni valgono un mese intero e la scadenza è l'ultimo giorno del mese.",
    );
    await user.type(description(), "Fine mese");
    await user.type(days(), "30");
    await user.click(endOfMonth());

    await user.click(button("Salva"));

    await closed();
    expect(sent).toEqual([
      {
        method: "POST",
        path: "/api/v1/payment-terms",
        body: { description: "Fine mese", days: 30, end_of_month: true, version: 0 },
      },
    ]);
  });

  it("shows the stored end of month and keeps it", async () => {
    stored = [standard, monthly];
    const user = await open();
    expect(within(row("Sessanta fine mese")).getByText("60 giorni fine mese")).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: "Scadenza" })).toBeInTheDocument();
    await edit(user, "Sessanta fine mese");
    expect(endOfMonth()).toBeChecked();
    await user.type(description(), " bis");

    await user.click(button("Salva"));

    await closed();
    expect(sent).toEqual([
      {
        method: "PUT",
        path: "/api/v1/payment-terms/4",
        body: { description: "Sessanta fine mese bis", days: 60, end_of_month: true, version: 2 },
      },
    ]);
  });

  it("refuses days that are not whole months with end of month", async () => {
    const user = await open();
    await create(user);
    await user.type(description(), "Prova");
    await user.type(days(), "45");
    await user.click(endOfMonth());

    await user.click(button("Salva"));

    expect(days()).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByText(notWholeMonths)).toBeInTheDocument();
    expect(days()).toHaveFocus();
    expect(sent).toEqual([]);
  });

  it("accepts the same days once end of month is off", async () => {
    const user = await open();
    await create(user);
    await user.type(description(), "Prova");
    await user.type(days(), "45");
    await user.click(endOfMonth());
    await user.click(button("Salva"));
    expect(screen.getByText(notWholeMonths)).toBeInTheDocument();

    await user.click(endOfMonth());

    expect(screen.queryByText(notWholeMonths)).not.toBeInTheDocument();
    expect(days()).not.toHaveAttribute("aria-invalid", "true");
    await user.click(button("Salva"));
    await closed();
    expect(sent).toEqual([
      {
        method: "POST",
        path: "/api/v1/payment-terms",
        body: { description: "Prova", days: 45, end_of_month: false, version: 0 },
      },
    ]);
  });

  it("shows refused days at their field", async () => {
    const user = await open();
    await create(user);
    await user.type(description(), "Prova");
    await user.type(days(), "30");
    refuse(UNPROCESSABLE, "validation_failed", [{ location: "body.days", code: "invalid" }]);

    await user.click(button("Salva"));

    await waitFor(() => {
      expect(days()).toHaveAttribute("aria-invalid", "true");
    });
    expect(screen.getByText("Valore non valido.")).toBeInTheDocument();
    expect(days()).toHaveFocus();
  });

  it("says each length in Italian", () => {
    expect(termLength({ days: 30, end_of_month: false })).toBe("30 giorni");
    expect(termLength({ days: 1, end_of_month: false })).toBe("1 giorno");
    expect(termLength({ days: 0, end_of_month: false })).toBe("0 giorni");
    expect(termLength({ days: 30, end_of_month: true })).toBe("30 giorni fine mese");
    expect(termLength({ days: 0, end_of_month: true })).toBe("fine mese");
  });

  it("says each length in English", async () => {
    await i18n.changeLanguage("en");

    expect(termLength({ days: 30, end_of_month: false })).toBe("30 days");
    expect(termLength({ days: 1, end_of_month: false })).toBe("1 day");
    expect(termLength({ days: 0, end_of_month: false })).toBe("0 days");
    expect(termLength({ days: 30, end_of_month: true })).toBe("30 days end of month");
    expect(termLength({ days: 0, end_of_month: true })).toBe("end of month");
  });
});
