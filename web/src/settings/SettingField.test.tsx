import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { testRender } from "../ui/testRender";
import type { FormSetting } from "./formSetting";
import { SettingField } from "./SettingField";

const SWITCH: FormSetting<string, string> = {
  key: "invented_switch",
  section: "invented",
  sectionTitle: "Sezione di prova",
  name: "Interruttore di prova",
  description: "Descrizione di prova.",
  type: "boolean",
  value: false,
  defaultValue: true,
};

const NUMBER: FormSetting<string, string> = {
  ...SWITCH,
  key: "invented_number",
  name: "Numero di prova",
  type: "integer",
  unit: { one: "pezzo", other: "pezzi" },
  value: 1,
  defaultValue: 1,
};

describe("SettingField", () => {
  it("shows a switch for a boolean, with its default", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    testRender(<SettingField setting={SWITCH} value={false} error={null} onChange={onChange} />);
    const control = screen.getByRole("switch", { name: "Interruttore di prova" });
    expect(control).not.toBeChecked();
    expect(screen.getByText("Predefinito: Attivo")).toBeInTheDocument();

    await user.click(control);
    await user.click(
      screen.getByRole("button", { name: "Ripristina predefinito: Interruttore di prova" }),
    );

    expect(onChange.mock.calls).toEqual([[true], [true]]);
    expect(control).toHaveFocus();
  });

  it.each([
    { minimum: 1, maximum: undefined, range: "Valore minimo: 1." },
    { minimum: undefined, maximum: 9, range: "Valore massimo: 9." },
    { minimum: undefined, maximum: undefined, range: "" },
  ])("describes the limits $minimum to $maximum", ({ minimum, maximum, range }) => {
    testRender(
      <SettingField
        setting={{ ...NUMBER, minimum, maximum }}
        value="1"
        error={null}
        onChange={() => undefined}
      />,
    );

    const field = screen.getByRole("textbox", { name: "Numero di prova" });
    expect(field).toHaveValue("1");
    expect(screen.getByText("pezzo")).toBeInTheDocument();
    expect(field).toHaveAccessibleDescription(`Descrizione di prova. ${range}`.trim());
    expect(screen.queryByRole("button", { name: /Ripristina/ })).not.toBeInTheDocument();
  });

  it.each([
    { value: "2", unit: "pezzi" },
    { value: "-1", unit: "pezzo" },
    { value: "due", unit: "pezzi" },
  ])("follows what is typed with the unit: $value", ({ value, unit }) => {
    testRender(
      <SettingField setting={NUMBER} value={value} error={null} onChange={() => undefined} />,
    );

    expect(screen.getByText(unit)).toBeInTheDocument();
  });
});
