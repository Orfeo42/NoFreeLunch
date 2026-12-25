import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";

const company = {
  name: "Ditta di Prova",
  vat_number: "",
  tax_code: "",
  address: { street: "", postal_code: "", city: "", province: "", country: "IT" },
  email: "",
  certified_email: "",
  phone: "",
  website: "",
  bank_name: "",
  iban: "",
  version: 1,
  logo_version: "",
};

const settings = {
  items: [
    {
      key: "allow_negative_stock",
      section: "stock",
      type: "boolean",
      value: true,
      default_value: true,
    },
  ],
};

const tabs = (): HTMLElement =>
  screen.getByRole("navigation", { name: "Schede delle impostazioni" });
const tab = (name: string): HTMLElement => within(tabs()).getByRole("link", { name });
const sections = (): HTMLElement =>
  within(screen.getByRole("navigation", { name: "Sezioni" })).getByRole("link", {
    name: "Impostazioni",
  });
const name = (): HTMLElement => screen.getByRole("textbox", { name: "Nome o ragione sociale" });

describe("SettingsLayout", () => {
  beforeEach(() => {
    vi.mocked(fetch).mockImplementation((input) => {
      const path = input instanceof Request ? new URL(input.url).pathname : "";
      if (path === "/api/v1/company") {
        return Promise.resolve(Response.json(company));
      }
      if (path === "/api/v1/settings") {
        return Promise.resolve(Response.json(settings));
      }
      if (path === "/api/v1/settings/changes") {
        return Promise.resolve(Response.json({ items: [], total: 0 }));
      }
      return Promise.resolve(Response.json({ version: "1.2.3" }));
    });
  });

  it("links the tabs, marks the current one and follows the back button", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes, "/settings");
    await screen.findByRole("switch", { name: "Consenti giacenza sotto zero" });

    expect(tab("Generali")).toHaveAttribute("href", "/settings");
    expect(tab("Generali")).toHaveAttribute("aria-current", "page");
    expect(tab("Azienda")).toHaveAttribute("href", "/settings/company");
    expect(tab("Azienda")).not.toHaveAttribute("aria-current");
    expect(sections()).toHaveAttribute("aria-current", "page");

    tab("Azienda").focus();
    await user.keyboard("{Enter}");

    await screen.findByRole("textbox", { name: "Nome o ragione sociale" });
    expect(router.state.location.pathname).toBe("/settings/company");
    expect(tab("Azienda")).toHaveAttribute("aria-current", "page");
    expect(tab("Generali")).not.toHaveAttribute("aria-current");
    expect(sections()).toHaveAttribute("aria-current", "true");
    expect(sections()).toHaveAttribute("data-active");
    expect(document.title).toBe("Azienda · Impostazioni · NoFreeLunch");
    expect(screen.getByRole("heading", { level: 2, name: "Impostazioni" })).toBeInTheDocument();

    await act(() => router.navigate(-1));

    expect(
      await screen.findByRole("switch", { name: "Consenti giacenza sotto zero" }),
    ).toBeInTheDocument();
    expect(tab("Generali")).toHaveAttribute("aria-current", "page");
  });

  it("asks before changing tab with unsaved changes", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes, "/settings/company");
    await screen.findByRole("textbox", { name: "Nome o ragione sociale" });
    await user.type(name(), " due");

    await user.click(tab("Generali"));
    await user.click(await screen.findByRole("button", { name: "Resta" }));

    expect(router.state.location.pathname).toBe("/settings/company");
    expect(name()).toHaveValue("Ditta di Prova due");
    expect(tab("Generali")).toHaveFocus();

    await user.click(tab("Generali"));
    await user.click(await screen.findByRole("button", { name: "Abbandona modifiche" }));

    expect(
      await screen.findByRole("switch", { name: "Consenti giacenza sotto zero" }),
    ).toBeInTheDocument();
  });

  it("is translated in English", async () => {
    await i18n.changeLanguage("en");
    testRoutes(routes, "/settings/company");

    expect(await screen.findByRole("link", { name: "Company" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.getByRole("link", { name: "General" })).toBeInTheDocument();
  });
});
