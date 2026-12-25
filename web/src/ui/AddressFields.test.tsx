import { useForm } from "@mantine/form";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JSX } from "react";
import { describe, expect, it } from "vitest";
import { i18n } from "../i18n/i18n";
import { AddressFields } from "./AddressFields";
import { testRender } from "./testRender";

const LONG = 30;

type Props = {
  country?: string;
};

const Harness = ({ country = "IT" }: Props): JSX.Element => {
  const form = useForm({
    initialValues: {
      billing: { street: "Via di Prova 1", postal_code: "", city: "", province: "", country },
    },
  });

  return (
    <>
      <AddressFields form={form} path="billing" postalCodeRequired={country === "IT"} />
      <output>{JSON.stringify(form.values.billing)}</output>
    </>
  );
};

describe("AddressFields", () => {
  it("edits the address under the path and picks a country", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);

    await user.type(screen.getByRole("textbox", { name: "CAP" }), "00000");
    const country = screen.getByRole("combobox", { name: "Paese" });
    expect(country).toHaveDisplayValue("Italia");
    await user.selectOptions(country, "Francia");

    expect(screen.getByRole("status")).toHaveTextContent(
      '{"street":"Via di Prova 1","postal_code":"00000","city":"","province":"","country":"FR"}',
    );
  });

  it("never cuts what is typed and sets no autocomplete for the text fields", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);

    const postalCode = screen.getByRole("textbox", { name: "CAP" });
    await user.click(postalCode);
    await user.paste("0".repeat(LONG));

    expect(postalCode).toHaveValue("0".repeat(LONG));
    expect(postalCode).not.toHaveAttribute("autocomplete");
  });

  it("keeps the country while tabbing through it", async () => {
    const user = userEvent.setup();
    testRender(<Harness country="DE" />);

    await user.click(screen.getByRole("textbox", { name: "Provincia" }));
    await user.tab();
    const country = screen.getByRole("combobox", { name: "Paese" });
    expect(country).toHaveFocus();
    await user.tab();

    expect(screen.getByRole("status")).toHaveTextContent('"country":"DE"');
    expect(country).toHaveDisplayValue("Germania");
  });

  it.each(["", "XX"])("shows the country %j as it is when the list does not have it", (code) => {
    testRender(<Harness country={code} />);

    expect(screen.getByRole("combobox", { name: "Paese" })).toHaveValue(code);
  });

  it("marks street, city and country, and the postal code when asked", () => {
    testRender(<Harness />);

    expect(screen.getByRole("textbox", { name: "Via e numero civico" })).toBeRequired();
    expect(screen.getByRole("textbox", { name: "CAP" })).toBeRequired();
    expect(screen.getByRole("textbox", { name: "Città" })).toBeRequired();
    expect(screen.getByRole("combobox", { name: "Paese" })).toBeRequired();
    expect(screen.getByRole("textbox", { name: "Provincia" })).not.toBeRequired();
  });

  it("leaves the postal code unmarked when not asked", () => {
    testRender(<Harness country="DE" />);

    expect(screen.getByRole("textbox", { name: "CAP" })).not.toBeRequired();
  });

  it("is translated in English", async () => {
    await i18n.changeLanguage("en");
    testRender(<Harness />);

    expect(screen.getByRole("textbox", { name: "Postal code" })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Country" })).toHaveDisplayValue("Italy");
  });
});
