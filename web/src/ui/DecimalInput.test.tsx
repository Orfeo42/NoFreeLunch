import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { describe, expect, it } from "vitest";
import { DecimalInput } from "./DecimalInput";
import { testRender } from "./testRender";

const Held = ({ unit, error }: { unit?: string; error?: string }): JSX.Element => {
  const [value, setValue] = useState("");
  return (
    <DecimalInput label="Prezzo" unit={unit} error={error} value={value} onChange={setValue} />
  );
};

const field = (): HTMLElement => screen.getByRole("textbox", { name: "Prezzo" });

describe("DecimalInput", () => {
  it.each(["12,50", "12.50", "1.234,5", "1e3", "abc", "0,"])("keeps %j as typed", async (text) => {
    const user = userEvent.setup();
    testRender(<Held />);

    await user.type(field(), text);

    expect(field()).toHaveValue(text);
  });

  it("asks for a decimal keyboard and shows the unit", () => {
    testRender(<Held unit="€" />);

    expect(field()).toHaveAttribute("inputmode", "decimal");
    expect(screen.getByText("€")).toBeInTheDocument();
  });

  it("marks a number that must be filled", () => {
    testRender(<DecimalInput label="Prezzo" value="" onChange={() => undefined} required />);

    expect(field()).toHaveAttribute("aria-required", "true");
    expect(screen.getByText("*", { exact: false })).toHaveAttribute("aria-hidden", "true");
  });

  it("shows the error on the field", () => {
    testRender(<Held error="Valore non valido." />);

    expect(field()).toHaveAttribute("aria-invalid", "true");
    expect(field()).toHaveAccessibleDescription("Valore non valido.");
  });
});
