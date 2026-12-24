import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { describe, expect, it } from "vitest";
import { testRender } from "./testRender";
import { WholeNumberInput } from "./WholeNumberInput";

const Held = ({ unit }: { unit?: string }): JSX.Element => {
  const [value, setValue] = useState("");
  return <WholeNumberInput label="Numero" unit={unit} value={value} onChange={setValue} />;
};

const field = (): HTMLElement => screen.getByRole("textbox", { name: "Numero" });

const VALUES = ["-5", "30,5", "30.5", "1e3", "1.000", "030", " 30 ", "99999999999999999999", "abc"];

describe("WholeNumberInput", () => {
  it.each(VALUES)("keeps %j as typed", async (text) => {
    const user = userEvent.setup();
    testRender(<Held />);

    await user.type(field(), text);

    expect(field()).toHaveValue(text);
  });

  it.each(VALUES)("keeps %j as pasted", async (text) => {
    const user = userEvent.setup();
    testRender(<Held />);

    await user.click(field());
    await user.paste(text);

    expect(field()).toHaveValue(text);
  });

  it("keeps pasted lines apart instead of joining their digits", async () => {
    const user = userEvent.setup();
    testRender(<Held />);
    await user.type(field(), "59");
    field().focus();
    await user.keyboard("{ArrowLeft}");

    await user.paste("1\r\n000");

    expect(field()).toHaveValue("51 0009");
  });

  it("asks for a numeric keyboard and shows the unit", () => {
    testRender(<Held unit="giorni" />);

    expect(field()).toHaveAttribute("inputmode", "numeric");
    expect(screen.getByText("giorni")).toBeInTheDocument();
  });
});
