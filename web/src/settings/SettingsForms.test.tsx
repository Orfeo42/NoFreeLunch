import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { Link } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { ApiError } from "../api/client";
import type { components } from "../api/schema";
import { testRoutes } from "../ui/testRender";
import type { FormSetting, Update } from "./formSetting";
import { SettingsForms } from "./SettingsForms";

type Key = "alpha" | "beta" | "gamma" | "flag";
type Section = "first" | "second";
type Invented = FormSetting<Key, Section>;
type FieldError = components["schemas"]["FieldError"];
type Save = (updates: Update<Key>[]) => Promise<void>;

const UNPROCESSABLE = 422;

const number = (key: Key, section: Section, name: string, value: number): Invented => ({
  key,
  section,
  sectionTitle: section === "first" ? "Prima" : "Seconda",
  name,
  description: "Descrizione.",
  type: "integer",
  value,
  defaultValue: 0,
});

const SETTINGS: Invented[] = [
  number("alpha", "first", "Alfa", 1),
  number("beta", "first", "Beta", 2),
  {
    key: "flag",
    section: "first",
    sectionTitle: "Prima",
    name: "Bandiera",
    description: "Descrizione.",
    type: "boolean",
    value: false,
    defaultValue: false,
  },
  number("gamma", "second", "Gamma", 3),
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

const field = (name: string): HTMLElement => screen.getByRole("textbox", { name });
const form = (name: string): HTMLElement => screen.getByRole("form", { name });
const press = async (user: UserEvent, section: string, name: string): Promise<void> => {
  await user.click(within(form(section)).getByRole("button", { name }));
};
const type = async (user: UserEvent, name: string, text: string): Promise<void> => {
  await user.clear(field(name));
  await user.type(field(name), text);
};

describe("SettingsForms", () => {
  it("sends only what the user changed, leaving values changed elsewhere", async () => {
    const user = userEvent.setup();
    const save = vi.fn<Save>(() => Promise.resolve());
    show(save, [{ key: "alpha", value: 100 }]);

    await type(user, "Beta", "20");
    await user.click(screen.getByRole("button", { name: "Altrove" }));
    expect(field("Alfa")).toHaveValue("100");
    await press(user, "Prima", "Salva");

    expect(save.mock.calls[0]?.[0]).toEqual([{ key: "beta", value: 20 }]);
    expect(field("Alfa")).toHaveValue("100");
  });

  it("sends a changed boolean alone", async () => {
    const user = userEvent.setup();
    const save = vi.fn<Save>(() => Promise.resolve());
    show(save);

    await user.click(screen.getByRole("switch", { name: "Bandiera" }));
    await press(user, "Prima", "Salva");

    expect(save.mock.calls[0]?.[0]).toEqual([{ key: "flag", value: true }]);
  });

  it("puts an error on the field that was sent at that place", async () => {
    const user = userEvent.setup();
    show(() =>
      Promise.reject(rejected({ location: "body.values[0].value", code: "out_of_range" })),
    );

    await type(user, "Beta", "20");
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

      await type(user, "Beta", "20");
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
    await type(user, "Alfa", "500");
    await press(user, "Prima", "Salva");
    await type(user, "Beta", "x");
    await press(user, "Prima", "Salva");
    await waitFor(() => {
      expect(field("Beta")).toBeInvalid();
    });
    await type(user, "Alfa", "500x");

    await type(user, "Gamma", "30");
    await press(user, "Seconda", "Salva");

    await waitFor(() => {
      expect(within(form("Seconda")).getByRole("status")).toHaveTextContent("Salvato");
    });
    expect(field("Beta")).toBeInvalid();
    expect(field("Beta")).toHaveValue("x");
  });

  it("keeps the error of an edited field when another value is loaded", async () => {
    const user = userEvent.setup();
    show(
      () => Promise.reject(rejected({ location: "body.values[0].value", code: "out_of_range" })),
      [
        { key: "alpha", value: 100 },
        { key: "beta", value: 200 },
      ],
    );
    await type(user, "Beta", "500");
    await press(user, "Prima", "Salva");
    await waitFor(() => {
      expect(field("Beta")).toBeInvalid();
    });

    await user.click(screen.getByRole("button", { name: "Altrove" }));

    expect(field("Alfa")).toHaveValue("100");
    expect(field("Beta")).toHaveValue("500");
    expect(field("Beta")).toBeInvalid();
    await press(user, "Prima", "Annulla modifiche");
    expect(field("Beta")).toHaveValue("200");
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

    await type(user, "Alfa", "10");
    await type(user, "Gamma", "30");
    await asks();
    await press(user, "Prima", "Annulla modifiche");
    await asks();
    await type(user, "Alfa", "10");
    await press(user, "Seconda", "Salva");
    await asks();
    await press(user, "Prima", "Salva");
    await user.click(leave);

    expect(await screen.findByText("Altra pagina")).toBeInTheDocument();
  });
});
