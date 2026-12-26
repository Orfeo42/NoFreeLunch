import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { Link } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api, ApiError } from "../api/client";
import { UNAUTHORIZED } from "../api/session";
import type { components } from "../api/schema";
import { testRoutes } from "../ui/testRender";
import type { FormSetting, Update } from "./formSetting";
import { SettingsForms } from "./SettingsForms";

type Key = "alpha" | "beta" | "gamma";
type Section = "first" | "second";
type Invented = FormSetting<Key, Section>;
type FieldError = components["schemas"]["FieldError"];
type Save = (updates: Update<Key>[]) => Promise<void>;

const UNPROCESSABLE = 422;

const flag = (key: Key, section: Section, name: string): Invented => ({
  key,
  section,
  sectionTitle: section === "first" ? "Prima" : "Seconda",
  name,
  description: "Descrizione.",
  value: false,
  defaultValue: false,
});

const SETTINGS: Invented[] = [
  flag("alpha", "first", "Alfa"),
  flag("beta", "first", "Beta"),
  flag("gamma", "second", "Gamma"),
];

const rejected = (...errors: FieldError[]): ApiError =>
  new ApiError(UNPROCESSABLE, {
    title: "x",
    status: UNPROCESSABLE,
    code: "validation_failed",
    errors,
  });

const Stored = ({ save, elsewhere }: { save: Save; elsewhere: Update<Key>[] }): JSX.Element => {
  const [settings, setSettings] = useState(SETTINGS);
  const store = (updates: Update<Key>[]): void => {
    setSettings((current) =>
      current.map((setting) => ({
        ...setting,
        value: updates.find((update) => update.key === setting.key)?.value ?? setting.value,
      })),
    );
  };

  return (
    <>
      <button
        type="button"
        onClick={() => {
          store(elsewhere);
        }}
      >
        Altrove
      </button>
      <Link to="/other">Esci</Link>
      <SettingsForms
        settings={settings}
        onSave={async (updates) => {
          await save(updates);
          store(updates);
        }}
      />
    </>
  );
};

const show = (save: Save, elsewhere: Update<Key>[] = []): ReturnType<typeof testRoutes> =>
  testRoutes([
    { path: "/", element: <Stored save={save} elsewhere={elsewhere} /> },
    { path: "/other", element: <p>Altra pagina</p> },
  ]);

const field = (name: string): HTMLElement => screen.getByRole("switch", { name });
const form = (name: string): HTMLElement => screen.getByRole("form", { name });
const press = async (user: UserEvent, section: string, name: string): Promise<void> => {
  await user.click(within(form(section)).getByRole("button", { name }));
};
const toggle = async (user: UserEvent, name: string): Promise<void> => {
  await user.click(field(name));
};

describe("SettingsForms", () => {
  it("sends only what the user changed, leaving values changed elsewhere", async () => {
    const user = userEvent.setup();
    const save = vi.fn<Save>(() => Promise.resolve());
    show(save, [{ key: "alpha", value: true }]);

    await toggle(user, "Beta");
    await user.click(screen.getByRole("button", { name: "Altrove" }));
    expect(field("Alfa")).toBeChecked();
    await press(user, "Prima", "Salva");

    expect(save.mock.calls[0]?.[0]).toEqual([{ key: "beta", value: true }]);
    expect(field("Alfa")).toBeChecked();
  });

  it("puts an error on the field that was sent at that place", async () => {
    const user = userEvent.setup();
    show(() =>
      Promise.reject(rejected({ location: "body.values[0].value", code: "out_of_range" })),
    );

    await toggle(user, "Beta");
    await press(user, "Prima", "Salva");

    await waitFor(() => {
      expect(field("Beta")).toBeInvalid();
    });
    expect(field("Alfa")).toBeValid();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it.each(["body.values[1].value", "body.values[0].key"])(
    "shows the general message for an error at %s",
    async (location) => {
      const user = userEvent.setup();
      show(() => Promise.reject(rejected({ location, code: "invalid" })));

      await toggle(user, "Beta");
      await press(user, "Prima", "Salva");

      expect(await screen.findByRole("alert")).toHaveTextContent("Alcuni dati non sono validi.");
      expect(field("Beta")).toBeValid();
    },
  );

  it("keeps the errors of a section while another one is saved", async () => {
    const user = userEvent.setup();
    const save = vi.fn<Save>((updates) =>
      updates[0]?.key === "gamma"
        ? Promise.resolve()
        : Promise.reject(rejected({ location: "body.values[0].value", code: "out_of_range" })),
    );
    show(save);
    await toggle(user, "Beta");
    await press(user, "Prima", "Salva");
    await waitFor(() => {
      expect(field("Beta")).toBeInvalid();
    });

    await toggle(user, "Gamma");
    await press(user, "Seconda", "Salva");

    await waitFor(() => {
      expect(within(form("Seconda")).getByRole("status")).toHaveTextContent("Salvato");
    });
    expect(field("Beta")).toBeInvalid();
    expect(field("Beta")).toBeChecked();
  });

  it("keeps the error of an edited field when another value is loaded", async () => {
    const user = userEvent.setup();
    show(
      () => Promise.reject(rejected({ location: "body.values[0].value", code: "out_of_range" })),
      [{ key: "alpha", value: true }],
    );
    await toggle(user, "Beta");
    await press(user, "Prima", "Salva");
    await waitFor(() => {
      expect(field("Beta")).toBeInvalid();
    });

    await user.click(screen.getByRole("button", { name: "Altrove" }));

    expect(field("Alfa")).toBeChecked();
    expect(field("Beta")).toBeChecked();
    expect(field("Beta")).toBeInvalid();
    await press(user, "Prima", "Annulla modifiche");
    expect(field("Beta")).not.toBeChecked();
    expect(field("Beta")).toBeValid();
  });

  it("asks while either section has changes and stops when both are clean", async () => {
    const user = userEvent.setup();
    const { router } = show(() => Promise.resolve());
    const leave = screen.getByRole("link", { name: "Esci" });
    const asks = async (): Promise<void> => {
      await user.click(leave);
      await user.click(await screen.findByRole("button", { name: "Resta" }));
      expect(router.state.location.pathname).toBe("/");
    };

    await toggle(user, "Alfa");
    await toggle(user, "Gamma");
    await asks();
    await press(user, "Prima", "Annulla modifiche");
    await asks();
    await toggle(user, "Alfa");
    await press(user, "Seconda", "Salva");
    await asks();
    await press(user, "Prima", "Salva");
    await user.click(leave);

    expect(await screen.findByText("Altra pagina")).toBeInTheDocument();
  });
});

describe("SettingsForms drafts", () => {
  const DRAFT = "nofreelunch:draft:/:settings:first";

  it("shows the stored inputs as unsaved changes and saves nothing", () => {
    window.sessionStorage.setItem(DRAFT, JSON.stringify({ beta: true }));
    const save = vi.fn<Save>(() => Promise.resolve());

    show(save);

    expect(field("Beta")).toBeChecked();
    expect(field("Alfa")).not.toBeChecked();
    expect(within(form("Prima")).getByRole("button", { name: "Annulla modifiche" })).toBeEnabled();
    expect(window.sessionStorage.getItem(DRAFT)).toBeNull();
    expect(save).not.toHaveBeenCalled();
  });

  it.each(["null", JSON.stringify({ beta: "yes", other: true })])(
    "drops the stored data %s",
    (text) => {
      window.sessionStorage.setItem(DRAFT, text);

      show(() => Promise.resolve());

      expect(field("Beta")).not.toBeChecked();
      expect(window.sessionStorage.getItem(DRAFT)).toBeNull();
    },
  );
});

describe("SettingsForms while the page is being reloaded", () => {
  const DRAFT = "nofreelunch:draft:/:settings:first";

  afterEach(() => {
    vi.unstubAllGlobals();
    window.sessionStorage.clear();
  });

  it("stores again what was changed after the reload started", async () => {
    window.sessionStorage.clear();
    const user = userEvent.setup();
    const reload = vi.fn<() => void>();
    show(() => Promise.resolve());
    await toggle(user, "Alfa");
    vi.stubGlobal("location", {
      origin: window.location.origin,
      pathname: "/",
      search: "",
      reload,
    });
    vi.mocked(fetch).mockImplementation(() =>
      Promise.resolve(new Response(null, { status: UNAUTHORIZED })),
    );
    void api.GET("/api/v1/version");
    await waitFor(() => {
      expect(reload).toHaveBeenCalledTimes(1);
    });
    expect(window.sessionStorage.getItem(DRAFT)).toBe(JSON.stringify({ alpha: true }));

    await toggle(user, "Beta");
    fireEvent(window, new Event("pagehide"));

    expect(window.sessionStorage.getItem(DRAFT)).toBe(JSON.stringify({ alpha: true, beta: true }));
  });
});
