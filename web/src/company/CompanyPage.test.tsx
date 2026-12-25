import { focusManager } from "@tanstack/react-query";
import { fireEvent, act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";

type Company = components["schemas"]["Company"];
type CompanyInput = components["schemas"]["CompanyInput"];

const OK = 200;
const CONFLICT = 409;
const TOO_LARGE = 413;
const UNPROCESSABLE = 422;
const SERVER_ERROR = 500;
const UNAVAILABLE = 503;
const MAX_LOGO_BYTES = 1_048_576;
const WEBSITE_LENGTH = 200;

const stored: Company = {
  name: "Ditta di Prova",
  vat_number: "00000000000",
  tax_code: "00000000000",
  address: {
    street: "Via di Prova 1",
    postal_code: "00000",
    city: "Città Esempio",
    province: "EE",
    country: "IT",
  },
  email: "info@example.com",
  certified_email: "pec@example.com",
  phone: "000 000000",
  website: "https://example.com",
  bank_name: "Banca Esempio",
  iban: "IT60X0542811101000000123456",
  version: 3,
  logo_version: "",
};

const empty: Company = {
  name: "",
  vat_number: "",
  tax_code: "",
  address: { street: "", postal_code: "", city: "", province: "", country: "IT" },
  email: "",
  certified_email: "",
  phone: "",
  website: "",
  bank_name: "",
  iban: "",
  version: 0,
  logo_version: "",
};

const server = {
  company: stored,
  sent: [] as CompanyInput[],
  put: null as (() => Promise<Response>) | null,
  logo: null as (() => Response) | null,
  uploads: [] as (string | null)[],
  removals: 0,
  logos: 0,
};

const problem = (status: number, code: string, errors: unknown = null): Response =>
  Response.json({ title: "x", status, code, errors }, { status });

const respondToLogo = (request: Request): Response => {
  if (server.logo !== null) {
    return server.logo();
  }
  if (request.method === "PUT") {
    server.uploads.push(request.headers.get("Content-Type"));
    server.logos += 1;
    server.company = { ...server.company, logo_version: `logo-${String(server.logos)}` };
  } else {
    server.removals += 1;
    server.company = { ...server.company, logo_version: "" };
  }
  return Response.json(server.company);
};

const respond = async (request: Request): Promise<Response> => {
  const { pathname } = new URL(request.url);
  if (pathname === "/api/v1/company/logo") {
    return respondToLogo(request);
  }
  if (pathname !== "/api/v1/company") {
    return Response.json({ version: "1.2.3" });
  }
  if (request.method !== "PUT") {
    return Response.json(server.company);
  }
  const body = (await request.json()) as CompanyInput;
  server.sent.push(body);
  if (server.put !== null) {
    return server.put();
  }
  if (body.version !== server.company.version) {
    return problem(CONFLICT, "outdated");
  }
  server.company = {
    ...server.company,
    ...body,
    iban: body.iban.replaceAll(" ", "").toUpperCase(),
    version: body.version + 1,
  };
  return Response.json(server.company);
};

const changedElsewhere = (change: Partial<Company>): void => {
  server.company = { ...server.company, ...change, version: server.company.version + 1 };
};

const field = (name: string): HTMLElement => screen.getByRole("textbox", { name });
const nameField = (): HTMLElement =>
  screen.getByRole("textbox", { name: "Nome o ragione sociale" });
const saveButton = (): HTMLElement => screen.getByRole("button", { name: "Salva" });
const logoCard = (): HTMLElement => screen.getByRole("region", { name: "Logo" });
const preview = (): HTMLElement | null => screen.queryByRole("img", { name: "Logo aziendale" });
const picker = (): HTMLInputElement => {
  const input = logoCard().parentElement?.querySelector<HTMLInputElement>('input[type="file"]');
  if (input === null || input === undefined) {
    throw new Error("file input not found");
  }
  return input;
};
const file = (type: string, size = 4): File => new File([new Uint8Array(size)], "logo", { type });

const open = async (): Promise<ReturnType<typeof testRoutes>> => {
  const result = testRoutes(routes, "/settings/company");
  await screen.findByRole("textbox", { name: "Nome o ragione sociale" });
  return result;
};

const replace = async (user: UserEvent, name: string, text: string): Promise<void> => {
  await user.clear(field(name));
  await user.type(field(name), text);
};

const saved = async (): Promise<void> => {
  await waitFor(() => {
    expect(screen.getByText("Salvato")).toBeInTheDocument();
  });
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

describe("CompanyPage", () => {
  beforeEach(() => {
    server.company = stored;
    server.sent = [];
    server.put = null;
    server.logo = null;
    server.uploads = [];
    server.removals = 0;
    server.logos = 0;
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

  it("shows the loaded profile in its cards", async () => {
    await open();

    for (const card of ["Dati aziendali", "Indirizzo", "Contatti", "Banca", "Logo"]) {
      expect(screen.getByRole("heading", { level: 3, name: card })).toBeInTheDocument();
    }
    expect(nameField()).toHaveValue("Ditta di Prova");
    expect(nameField()).toBeRequired();
    expect(field("Partita IVA")).toHaveValue("00000000000");
    expect(field("CAP")).toHaveValue("00000");
    expect(screen.getByRole("combobox", { name: "Paese" })).toHaveDisplayValue("Italia");
    expect(field("PEC")).toHaveAttribute("type", "email");
    expect(field("Telefono")).toHaveAttribute("type", "tel");
    expect(field("Sito web")).toHaveAttribute("type", "url");
    expect(field("IBAN")).toHaveValue("IT60X0542811101000000123456");
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");
    expect(preview()).not.toBeInTheDocument();
    expect(within(logoCard()).getByText("Nessun logo")).toBeInTheDocument();
  });

  it("keeps the logo card after the company form and outside it", async () => {
    await open();
    const form = screen.getByRole("form");

    expect(screen.getAllByRole("heading", { level: 3 }).map((card) => card.textContent)).toEqual([
      "Dati aziendali",
      "Indirizzo",
      "Contatti",
      "Banca",
      "Logo",
    ]);
    expect(form).not.toContainElement(logoCard());
    expect(form.compareDocumentPosition(logoCard())).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  });

  it("saves a new profile once what an invoice needs is filled in", async () => {
    const user = userEvent.setup();
    server.company = empty;
    await open();
    expect(nameField()).toHaveValue("");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    await user.type(field("CAP"), "00000{Enter}");
    expect(screen.getAllByText("Campo obbligatorio.")).toHaveLength(4);
    expect(server.sent).toEqual([]);

    await user.type(nameField(), "Ditta di Prova");
    await user.type(field("Partita IVA"), "00000000000");
    await user.type(field("Via e numero civico"), "Via di Prova 1");
    await user.type(field("Città"), "Città Esempio");
    await user.click(saveButton());

    await saved();
    expect(server.sent).toHaveLength(1);
    expect(server.sent[0]).toMatchObject({
      name: "Ditta di Prova",
      address: { postal_code: "00000", country: "IT" },
      version: 0,
    });
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("marks what an invoice needs, also abroad, and explains the mark", async () => {
    const user = userEvent.setup();
    await open();
    const marked = ["Nome o ragione sociale", "Partita IVA", "Via e numero civico", "CAP", "Città"];

    await user.selectOptions(screen.getByRole("combobox", { name: "Paese" }), "Francia");

    for (const name of marked) {
      expect(field(name)).toBeRequired();
    }
    expect(screen.getByRole("combobox", { name: "Paese" })).toBeRequired();
    expect(field("Codice fiscale")).not.toBeRequired();
    expect(
      screen.getByText("I campi contrassegnati con * servono per emettere le fatture."),
    ).toBeInTheDocument();
  });

  it("sends nothing with empty fields and focuses the first one", async () => {
    const user = userEvent.setup();
    server.company = empty;
    await open();

    await user.type(field("Telefono"), "1{Enter}");

    expect(screen.getAllByText("Campo obbligatorio.")).toHaveLength(5);
    expect(nameField()).toHaveFocus();
    expect(server.sent).toEqual([]);
  });

  it("shows a server refusal of a missing field at that field", async () => {
    const user = userEvent.setup();
    server.put = () =>
      Promise.resolve(
        problem(UNPROCESSABLE, "validation_failed", [
          { location: "body.vat_number", code: "required" },
        ]),
      );
    await open();

    await replace(user, "Telefono", "1{Enter}");

    await waitFor(() => {
      expect(field("Partita IVA")).toHaveAccessibleDescription("Campo obbligatorio.");
    });
    expect(field("Partita IVA")).toHaveFocus();
  });

  it("sends the text as typed, shows what the server stored and saves again", async () => {
    const user = userEvent.setup();
    await open();

    await replace(user, "IBAN", "it60 x054 2811{Enter}");
    await saved();

    expect(server.sent[0]).toMatchObject({ iban: "it60 x054 2811", version: 3 });
    expect(field("IBAN")).toHaveValue("IT60X0542811");

    await replace(user, "Città", "Altro Luogo{Enter}");
    await saved();

    expect(server.sent[1]).toMatchObject({
      address: { city: "Altro Luogo", street: "Via di Prova 1" },
      version: 4,
    });
  });

  it("keeps what is typed while saving and sends the new version next", async () => {
    const user = userEvent.setup();
    let answer: (response: Response) => void = () => undefined;
    server.put = () =>
      new Promise<Response>((resolve) => {
        answer = resolve;
      });
    await open();

    await replace(user, "Telefono", "111{Enter}");
    await user.type(field("Sito web"), "/it");
    server.put = null;
    server.company = { ...stored, phone: "111", version: 4 };
    answer(Response.json(server.company, { status: OK }));
    await waitFor(() => {
      expect(saveButton()).toHaveAttribute("aria-disabled", "false");
    });
    expect(field("Sito web")).toHaveValue("https://example.com/it");

    await user.click(saveButton());
    await saved();

    expect(server.sent[1]).toMatchObject({ website: "https://example.com/it", version: 4 });
  });

  it("shows server errors next to nested fields and focuses the first", async () => {
    const user = userEvent.setup();
    server.put = () =>
      Promise.resolve(
        problem(UNPROCESSABLE, "validation_failed", [
          { location: "body.address.postal_code", code: "too_long" },
          { location: "body.iban", code: "wrong_check_digit" },
        ]),
      );
    await open();

    await replace(user, "CAP", "1{Enter}");

    expect(await screen.findByText("Il testo è troppo lungo.")).toBeInTheDocument();
    expect(field("CAP")).toBeInvalid();
    expect(field("CAP")).toHaveFocus();
    expect(field("IBAN")).toHaveAccessibleDescription(/Il codice di controllo non corrisponde/);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("refuses a too long value without cutting it or sending", async () => {
    const user = userEvent.setup();
    const website = `https://example.com/${"a".repeat(WEBSITE_LENGTH)}`;
    await open();

    await user.clear(field("Sito web"));
    await user.paste(website);
    await user.click(saveButton());

    expect(field("Sito web")).toHaveValue(website);
    expect(field("Sito web")).toHaveAccessibleDescription("Il testo è troppo lungo.");
    expect(field("Sito web")).toHaveFocus();
    expect(server.sent).toEqual([]);
  });

  it("keeps field errors across refetches, dropping only those of replaced values", async () => {
    const user = userEvent.setup();
    server.put = () =>
      Promise.resolve(
        problem(UNPROCESSABLE, "validation_failed", [
          { location: "body.iban", code: "wrong_check_digit" },
          { location: "body.phone", code: "invalid" },
        ]),
      );
    await open();
    await replace(user, "IBAN", "IT00{Enter}");
    await screen.findByText("Valore non valido.");

    await refetch();
    expect(screen.getByText("Valore non valido.")).toBeInTheDocument();
    changedElsewhere({ logo_version: "other" });
    await refetch();
    expect(screen.getByText("Valore non valido.")).toBeInTheDocument();
    changedElsewhere({ phone: "222" });
    await refetch();

    expect(screen.queryByText("Valore non valido.")).not.toBeInTheDocument();
    expect(field("IBAN")).toBeInvalid();
    expect(field("IBAN")).toHaveValue("IT00");
  });

  it("shows the general message for an error on no field", async () => {
    const user = userEvent.setup();
    server.put = () => Promise.resolve(problem(SERVER_ERROR, "internal_error"));
    await open();

    await replace(user, "Telefono", "1{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent("Errore interno del server.");
  });

  it("keeps the input on an outdated profile until a confirmed reload", async () => {
    const user = userEvent.setup();
    await open();
    await replace(user, "Telefono", "111");
    changedElsewhere({ phone: "222" });

    await user.click(saveButton());

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "I dati sono stati modificati nel frattempo da un'altra finestra o persona. Ricarica per vedere la versione attuale.",
    );
    expect(field("Telefono")).toHaveValue("111");

    await user.click(screen.getByRole("button", { name: "Ricarica" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Annulla" }));
    expect(field("Telefono")).toHaveValue("111");

    await user.click(screen.getByRole("button", { name: "Ricarica" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Ricarica" }));

    await waitFor(() => {
      expect(field("Telefono")).toHaveValue("222");
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(saveButton()).toHaveAttribute("aria-disabled", "true");
    expect(nameField()).toHaveFocus();

    await replace(user, "Telefono", "333{Enter}");
    await saved();
    expect(server.sent[1]).toMatchObject({ phone: "333", version: 4 });
  });

  it("does not overwrite a change that was refetched while editing", async () => {
    const user = userEvent.setup();
    await open();
    await replace(user, "Telefono", "111");
    changedElsewhere({ phone: "222", website: "https://example.org" });

    await refetch();

    expect(field("Telefono")).toHaveValue("111");
    expect(field("Sito web")).toHaveValue("https://example.org");
    await user.click(saveButton());
    expect(await screen.findByRole("alert")).toHaveTextContent("modificati nel frattempo");
    expect(server.sent[0]).toMatchObject({ version: 3 });
    expect(server.company.phone).toBe("222");
  });

  it("takes refetched values and version while nothing is edited", async () => {
    const user = userEvent.setup();
    await open();
    changedElsewhere({ address: { ...stored.address, city: "Nuova" } });

    await refetch();

    expect(field("Città")).toHaveValue("Nuova");
    await replace(user, "Telefono", "111{Enter}");
    await saved();
    expect(server.sent[0]).toMatchObject({ version: 4, address: { city: "Nuova" } });
  });

  it("says when the stored logo cannot be shown", async () => {
    server.company = { ...stored, logo_version: "logo-1" };
    await open();

    const image = preview();
    expect(image).not.toBeNull();
    fireEvent.error(image ?? document.body);

    expect(within(logoCard()).getByRole("alert")).toHaveTextContent("potrebbe essere danneggiato");
    expect(preview()).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sostituisci logo" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Rimuovi logo" })).toBeEnabled();
    expect(within(logoCard()).queryByText("Nessun logo")).not.toBeInTheDocument();
  });

  it("shows the logo again after a successful upload of the same content", async () => {
    const user = userEvent.setup();
    server.company = { ...stored, logo_version: "logo-1" };
    await open();
    fireEvent.error(preview() ?? document.body);

    await user.upload(picker(), file("image/png"));

    await waitFor(() => {
      expect(preview()).toBeInTheDocument();
    });
    expect(within(logoCard()).queryByRole("alert")).not.toBeInTheDocument();
  });

  it("keeps the shown logo when the storage refuses an upload", async () => {
    const user = userEvent.setup();
    server.company = { ...stored, logo_version: "first" };
    server.logo = () => problem(UNAVAILABLE, "storage_unavailable");
    await open();

    await user.upload(picker(), file("image/png"));

    expect(await within(logoCard()).findByRole("alert")).toHaveTextContent(
      "Archivio immagini non raggiungibile. Riprova più tardi.",
    );
    expect(preview()).toHaveAttribute("src", "/api/v1/company/logo?v=first");
  });

  it("uploads and replaces the logo without touching the unsaved input", async () => {
    const user = userEvent.setup();
    await open();
    await replace(user, "Telefono", "111");

    await user.upload(picker(), file("image/png"));

    await waitFor(() => {
      expect(preview()).toHaveAttribute("src", "/api/v1/company/logo?v=logo-1");
    });
    expect(server.uploads).toEqual(["image/png"]);
    expect(field("Telefono")).toHaveValue("111");

    await user.upload(picker(), file("image/jpeg", MAX_LOGO_BYTES));

    await waitFor(() => {
      expect(preview()).toHaveAttribute("src", "/api/v1/company/logo?v=logo-2");
    });
    expect(server.uploads).toEqual(["image/png", "image/jpeg"]);
    expect(screen.getByRole("button", { name: "Sostituisci logo" })).toBeInTheDocument();

    await user.click(saveButton());
    await saved();
    expect(server.sent[0]).toMatchObject({ phone: "111", version: 3 });
  });

  it("refuses a file that is too large or of another type before sending", async () => {
    const user = userEvent.setup({ applyAccept: false });
    await open();
    expect(picker()).toHaveAttribute("accept", "image/png,image/jpeg");

    await user.upload(picker(), file("image/png", MAX_LOGO_BYTES + 1));
    expect(within(logoCard()).getByRole("alert")).toHaveTextContent("Il file supera 1 MB.");

    await user.upload(picker(), file("image/gif"));
    expect(within(logoCard()).getByRole("alert")).toHaveTextContent("Scegli un file PNG o JPEG.");
    expect(server.uploads).toEqual([]);
  });

  it("shows a server error in the logo card and accepts the same file again", async () => {
    const user = userEvent.setup();
    const chosen = file("image/png");
    server.logo = () => problem(TOO_LARGE, "payload_too_large");
    await open();

    await user.upload(picker(), chosen);
    expect(await within(logoCard()).findByRole("alert")).toHaveTextContent(
      "I dati inviati sono troppo grandi.",
    );
    expect(picker().value).toBe("");
    server.logo = () =>
      problem(UNPROCESSABLE, "validation_failed", [{ location: "body", code: "out_of_range" }]);
    await user.upload(picker(), chosen);
    await waitFor(() => {
      expect(within(logoCard()).getByRole("alert")).toHaveTextContent(
        "Valore fuori dai limiti ammessi.",
      );
    });
    server.logo = null;
    await user.upload(picker(), chosen);

    await waitFor(() => {
      expect(preview()).toBeInTheDocument();
    });
    expect(within(logoCard()).queryByRole("alert")).not.toBeInTheDocument();
  });

  it("removes the logo after a confirmation", async () => {
    const user = userEvent.setup();
    server.company = { ...stored, logo_version: "first" };
    await open();

    await user.click(screen.getByRole("button", { name: "Rimuovi logo" }));
    expect(server.removals).toBe(0);
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", { name: "Rimuovi logo" }),
    );

    await waitFor(() => {
      expect(preview()).not.toBeInTheDocument();
    });
    expect(server.removals).toBe(1);
    expect(screen.getByRole("button", { name: "Carica logo" })).toHaveFocus();
  });

  it("is translated in English", async () => {
    await i18n.changeLanguage("en");
    testRoutes(routes, "/settings/company");

    expect(
      await screen.findByRole("textbox", { name: "Name or business name" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("heading", { level: 3, name: "Company details" })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Country" })).toHaveDisplayValue("Italy");
    expect(screen.getByRole("button", { name: "Upload logo" })).toBeInTheDocument();
    expect(document.title).toBe("Company · Settings · NoFreeLunch");
  });
});
