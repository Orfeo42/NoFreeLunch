import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";

type Numbering = components["schemas"]["Numbering"];
type Problem = components["schemas"]["Problem"];
type Sent = { method: string; path: string; body: unknown };

const CREATED = 201;
const UNPROCESSABLE = 422;
const CONFLICT = 409;
const INTERNAL = 500;
const YEAR = 2026;

const normal: Numbering = {
  id: 1,
  mark: "",
  description: "Fatture ordinarie",
  default: true,
  archived: false,
  used: true,
  next_number: 12,
  version: 1,
};
const electronic: Numbering = {
  id: 2,
  mark: "E",
  description: "Elettronica",
  default: false,
  archived: false,
  used: true,
  next_number: 5,
  version: 1,
};
const spare: Numbering = {
  id: 3,
  mark: "bis",
  description: "",
  default: false,
  archived: false,
  used: false,
  next_number: 1,
  version: 1,
};
const old: Numbering = {
  id: 4,
  mark: "vecchia",
  description: "Non più usata",
  default: false,
  archived: true,
  used: true,
  next_number: 1,
  version: 4,
};

let stored: Numbering[] = [];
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
  const match = /^\/api\/v1\/numberings(?:\/(\d+))?(?:\/(archive|restore|default))?$/.exec(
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
      year: YEAR,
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
  const draft = body as components["schemas"]["NumberingInput"];
  const saved: Numbering = {
    ...draft,
    id: found?.id ?? stored.length + 1,
    default: found?.default ?? false,
    archived: found?.archived ?? false,
    used: found?.used ?? false,
    next_number: found?.next_number ?? 1,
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
  testRoutes(routes, "/settings/numberings");
  await screen.findByRole("button", { name: "Modifica: E" });
  return user;
};

const button = (name: string): HTMLElement => screen.getByRole("button", { name });
const field = (name: RegExp): HTMLElement => screen.getByRole("textbox", { name });
const mark = (): HTMLElement => field(/^Prefisso/);
const description = (): HTMLElement => field(/^Descrizione/);
const row = (name: string): HTMLElement => {
  const found = button(`Modifica: ${name}`).closest("tr");
  if (found === null) {
    throw new Error("row not found");
  }
  return found;
};

const create = async (user: UserEvent): Promise<void> => {
  await user.click(button("Nuova numerazione"));
  await screen.findByRole("dialog", { name: "Nuova numerazione" });
};

const edit = async (user: UserEvent, name: string): Promise<void> => {
  await user.click(button(`Modifica: ${name}`));
  await screen.findByRole("dialog", { name: "Modifica numerazione" });
};

const closed = async (): Promise<void> => {
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
};

describe("NumberingsPage", () => {
  beforeEach(() => {
    stored = [normal, electronic, spare, old];
    sent = [];
    listed = [];
    refusal = null;
    listFails = false;
    vi.mocked(fetch).mockImplementation(answer);
  });

  it("lists the active numberings with the next number as it will look", async () => {
    await open();

    expect(document.title).toBe("Numerazioni · Impostazioni · NoFreeLunch");
    expect(screen.getByRole("link", { name: "Numerazioni" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.getByRole("columnheader", { name: "Prossimo numero 2026" })).toBeInTheDocument();
    expect(within(row("Normale")).getByText("12/2026")).toBeInTheDocument();
    expect(within(row("E")).getByText("5/E/2026")).toBeInTheDocument();
    expect(within(row("bis")).getByText("1/bis/2026")).toBeInTheDocument();
    expect(within(row("E")).getAllByText("Attiva")).not.toHaveLength(0);
    expect(screen.queryByRole("button", { name: "Modifica: vecchia" })).not.toBeInTheDocument();
    expect(listed).toEqual(["?status=active"]);
  });

  it("marks the default and offers each row its own actions", async () => {
    stored = [{ ...normal, default: false }, { ...electronic, default: true }, spare, old];
    const user = await open();

    expect(within(row("E")).getByText("Predefinita")).toBeInTheDocument();
    expect(within(row("Normale")).queryByText("Predefinita")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Archivia: E" })).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Imposta come predefinita: E" }),
    ).not.toBeInTheDocument();
    expect(button("Archivia: Normale")).toBeInTheDocument();
    expect(button("Imposta come predefinita: Normale")).toBeInTheDocument();
    expect(button("Imposta come predefinita: bis")).toBeInTheDocument();

    await user.click(screen.getByRole("radio", { name: "Archiviate" }));

    await screen.findByRole("button", { name: "Ripristina: vecchia" });
    expect(
      screen.queryByRole("button", { name: "Imposta come predefinita: vecchia" }),
    ).not.toBeInTheDocument();
  });

  it("makes another numbering the default and shows it at once", async () => {
    const user = await open();

    await user.click(button("Imposta come predefinita: E"));

    await waitFor(() => {
      expect(within(row("E")).getByText("Predefinita")).toBeInTheDocument();
    });
    expect(within(row("Normale")).queryByText("Predefinita")).not.toBeInTheDocument();
    expect(button("Archivia: Normale")).toBeInTheDocument();
    expect(sent).toEqual([{ method: "POST", path: "/api/v1/numberings/2/default", body: null }]);
    await waitFor(() => {
      expect(button("Modifica: E")).toHaveFocus();
    });
  });

  it("says that an archived numbering cannot be the default", async () => {
    const user = await open();
    refuse(CONFLICT, "numbering_archived");

    await user.click(button("Imposta come predefinita: E"));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Questa numerazione è archiviata: ripristinala prima.",
    );
  });

  it("filters the archived numberings and all of them", async () => {
    const user = await open();

    await user.click(screen.getByRole("radio", { name: "Archiviate" }));

    expect(await screen.findByRole("button", { name: "Modifica: vecchia" })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: "Modifica: E" })).not.toBeInTheDocument();
    });

    await user.click(screen.getByRole("radio", { name: "Tutte" }));

    expect(await screen.findByRole("button", { name: "Modifica: E" })).toBeInTheDocument();
    expect(button("Modifica: vecchia")).toBeInTheDocument();
  });

  it("says when there are no archived numberings", async () => {
    const user = await open();
    stored = [normal, electronic];

    await user.click(screen.getByRole("radio", { name: "Archiviate" }));

    expect(await screen.findByText("Nessuna numerazione")).toBeInTheDocument();
  });

  it("shows the failure of the list", async () => {
    listFails = true;
    testRoutes(routes, "/settings/numberings");

    expect(await screen.findByRole("alert")).toHaveTextContent("Errore interno del server.");
  });

  it("creates a numbering, reads the next numbers again and focuses its row", async () => {
    const user = await open();
    await create(user);
    await user.type(mark(), "ter");
    listed = [];

    await user.click(button("Salva"));

    await closed();
    await waitFor(() => {
      expect(button("Modifica: ter")).toHaveFocus();
    });
    expect(listed).toEqual(["?status=active"]);
    expect(sent).toEqual([
      {
        method: "POST",
        path: "/api/v1/numberings",
        body: { mark: "ter", description: "", version: 0 },
      },
    ]);
  });

  it("never sends a missing prefix", async () => {
    const user = await open();
    await create(user);
    await user.type(description(), "Senza prefisso");

    await user.click(button("Salva"));

    expect(mark()).toHaveAccessibleDescription("Campo obbligatorio.");
    expect(mark()).toHaveFocus();
    expect(sent).toEqual([]);
  });

  it.each([
    ["required", "Campo obbligatorio."],
    ["invalid", "Valore non valido."],
    ["already_used", "Valore già usato."],
    ["in_use", "Valore in uso: non si può modificare."],
  ] as const)("shows %s at the prefix", async (code, text) => {
    const user = await open();
    await create(user);
    await user.type(mark(), "ter");
    refuse(UNPROCESSABLE, "validation_failed", [{ location: "body.mark", code }]);

    await user.click(button("Salva"));

    await waitFor(() => {
      expect(mark()).toHaveAccessibleDescription(text);
    });
    expect(mark()).toHaveValue("ter");
    expect(mark()).toHaveFocus();
  });

  it("locks the prefix of a used numbering and saves its description", async () => {
    const user = await open();
    await edit(user, "E");

    expect(mark()).toBeDisabled();
    expect(mark()).toHaveValue("E");
    expect(mark()).toHaveAccessibleDescription(
      "Non modificabile: ci sono documenti emessi con questo prefisso.",
    );
    await user.type(description(), " due");
    await user.click(button("Salva"));

    await closed();
    expect(sent).toEqual([
      {
        method: "PUT",
        path: "/api/v1/numberings/2",
        body: { mark: "E", description: "Elettronica due", version: 1 },
      },
    ]);
  });

  it("locks the prefix of the normal numbering", async () => {
    const user = await open();
    await edit(user, "Normale");

    expect(mark()).toBeDisabled();
    expect(mark()).toHaveAccessibleDescription("La numerazione normale non ha prefisso.");
    await user.type(description(), "!");
    await user.click(button("Salva"));

    await closed();
    expect(sent[0]?.body).toEqual({ mark: "", description: "Fatture ordinarie!", version: 1 });
  });

  it("lets the prefix of an unused numbering change", async () => {
    const user = await open();
    await edit(user, "bis");

    expect(mark()).toBeEnabled();
    expect(mark()).not.toHaveAccessibleDescription();
  });

  it("keeps the input on an outdated numbering and reloads it on request", async () => {
    const user = await open();
    await edit(user, "E");
    await user.type(description(), " mia");
    refuse(CONFLICT, "outdated");
    stored = [normal, { ...electronic, description: "Cambiata altrove", version: 2 }, spare, old];

    await user.click(button("Salva"));

    expect(await screen.findByRole("alert")).toHaveTextContent("modificati nel frattempo");
    expect(description()).toHaveValue("Elettronica mia");
    await user.click(button("Ricarica"));
    const question = await screen.findByRole("dialog", { name: "Ricaricare i dati?" });
    await user.click(within(question).getByRole("button", { name: "Ricarica" }));

    await waitFor(() => {
      expect(description()).toHaveValue("Cambiata altrove");
    });
    refusal = null;
    await user.type(description(), "!");
    await user.click(button("Salva"));
    await closed();
    expect(sent.at(-1)?.body).toMatchObject({ version: 2 });
  });

  it("asks before closing a changed dialog", async () => {
    const user = await open();
    await edit(user, "E");
    await user.type(description(), " mia");

    await user.keyboard("{Escape}");
    await user.click(await screen.findByRole("button", { name: "Abbandona modifiche" }));

    await closed();
    expect(sent).toEqual([]);
    await waitFor(() => {
      expect(button("Modifica: E")).toHaveFocus();
    });
  });

  it("asks before leaving the page with a changed dialog", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes, "/settings/numberings");
    await screen.findByRole("button", { name: "Modifica: E" });
    await edit(user, "E");
    await user.type(description(), " mia");

    await act(() => router.navigate("/settings"));

    expect(
      await screen.findByRole("dialog", { name: "Modifiche non salvate" }),
    ).toBeInTheDocument();
  });

  it("archives after confirmation, updates the list and moves the focus", async () => {
    const user = await open();

    await user.click(button("Archivia: bis"));
    const dialog = await screen.findByRole("dialog", { name: "Archiviare la numerazione?" });
    await user.click(within(dialog).getByRole("button", { name: "Archivia" }));

    await waitFor(() => {
      expect(screen.queryByRole("button", { name: "Modifica: bis" })).not.toBeInTheDocument();
    });
    expect(sent).toEqual([{ method: "POST", path: "/api/v1/numberings/3/archive", body: null }]);
    await waitFor(() => {
      expect(button("Nuova numerazione")).toHaveFocus();
    });
  });

  it("restores directly and keeps the focus on the row", async () => {
    const user = await open();
    await user.click(screen.getByRole("radio", { name: "Tutte" }));
    await screen.findByRole("button", { name: "Modifica: vecchia" });

    await user.click(button("Ripristina: vecchia"));

    await screen.findByRole("button", { name: "Archivia: vecchia" });
    expect(sent).toEqual([{ method: "POST", path: "/api/v1/numberings/4/restore", body: null }]);
    await waitFor(() => {
      expect(button("Modifica: vecchia")).toHaveFocus();
    });
  });

  it("says why the default numbering cannot be archived", async () => {
    const user = await open();
    refuse(CONFLICT, "numbering_required");

    await user.click(button("Archivia: bis"));
    const dialog = await screen.findByRole("dialog", { name: "Archiviare la numerazione?" });
    await user.click(within(dialog).getByRole("button", { name: "Archivia" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "La numerazione predefinita non può essere archiviata: prima impostane un'altra.",
    );
  });

  it("is translated in English", async () => {
    await i18n.changeLanguage("en");
    const user = userEvent.setup();
    testRoutes(routes, "/settings/numberings");

    expect(await screen.findByRole("button", { name: "Edit: Standard" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Numberings" })).toBeInTheDocument();
    await user.click(button("Edit: E"));
    await screen.findByRole("dialog", { name: "Edit numbering" });
    expect(field(/^Prefix/)).toHaveAccessibleDescription(
      "Cannot be changed: documents have been issued with this prefix.",
    );
  });
});
