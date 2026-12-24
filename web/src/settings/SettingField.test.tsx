import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { testRender } from "../ui/testRender";
import { SettingField } from "./SettingField";
import type { Setting } from "./SettingField";

const SWITCH: Setting = {
  key: "payment_terms_days",
  section: "invoices",
  type: "boolean",
  value: false,
  default_value: true,
};

describe("SettingField", () => {
  it("shows a switch for a boolean, with its default", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    testRender(<SettingField setting={SWITCH} value={false} error={null} onChange={onChange} />);
    const control = screen.getByRole("switch", { name: "Giorni di pagamento" });
    expect(control).not.toBeChecked();
    expect(screen.getByText("Predefinito: Attivo")).toBeInTheDocument();

    await user.click(control);
    await user.click(
      screen.getByRole("button", { name: "Ripristina predefinito: Giorni di pagamento" }),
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
        setting={{ ...SWITCH, type: "integer", value: 1, default_value: 1, minimum, maximum }}
        value={1}
        error={null}
        onChange={() => undefined}
      />,
    );

    const field = screen.getByRole("textbox", { name: "Giorni di pagamento" });
    expect(field).toHaveValue("1 giorno");
    expect(field).toHaveAccessibleDescription(new RegExp(`propri\\.\\s*${range}$`));
    expect(screen.queryByRole("button", { name: /Ripristina/ })).not.toBeInTheDocument();
  });
});
