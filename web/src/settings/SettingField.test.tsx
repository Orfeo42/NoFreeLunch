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
  value: false,
  defaultValue: true,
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
});
