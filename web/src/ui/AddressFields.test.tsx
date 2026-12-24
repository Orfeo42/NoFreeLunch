import { useForm } from "@mantine/form";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JSX } from "react";
import { describe, expect, it } from "vitest";
import { i18n } from "../i18n/i18n";
import { AddressFields } from "./AddressFields";
import { testRender } from "./testRender";

const LONG = 30;

const Harness = (): JSX.Element => {
  const form = useForm({
    initialValues: {
      billing: { street: "Via di Prova 1", postal_code: "", city: "", province: "", country: "IT" },
    },
  });

  return (
    <>
      <AddressFields form={form} path="billing" />
      <output>{JSON.stringify(form.values.billing)}</output>
    </>
  );
};

describe("AddressFields", () => {
  it("edits the address under the path and picks a country by searching its name", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);

    await user.type(screen.getByRole("textbox", { name: "CAP" }), "00000");
    const country = screen.getByRole("combobox", { name: "Paese" });
    expect(country).toHaveValue("Italia");
    await user.clear(country);
    await user.type(country, "Franc");
    await user.click(screen.getByRole("option", { name: "Francia" }));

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
    testRender(<Harness />);

    await user.click(screen.getByRole("textbox", { name: "Provincia" }));
    await user.tab();
    expect(screen.getByRole("combobox", { name: "Paese" })).toHaveFocus();
    await user.tab();

    expect(screen.getByRole("status")).toHaveTextContent('"country":"IT"');
  });

  it("takes the matching country when the name is typed and the field is left", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);

    const country = screen.getByRole("combobox", { name: "Paese" });
    await user.clear(country);
    await user.type(country, "Francia");
    await user.tab();

    expect(screen.getByRole("status")).toHaveTextContent('"country":"FR"');
    expect(country).toHaveValue("Francia");
  });

  it("is translated in English", async () => {
    await i18n.changeLanguage("en");
    testRender(<Harness />);

    expect(screen.getByRole("textbox", { name: "Postal code" })).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: "Country" })).toHaveValue("Italy");
  });
});
