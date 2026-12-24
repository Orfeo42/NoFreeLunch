import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JSX } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { i18n } from "../i18n/i18n";
import { routes } from "../routes";
import { testRoutes } from "../ui/testRender";

const home = vi.hoisted(() => ({ broken: false }));

vi.mock("../home/HomePage", () => ({
  HomePage: (): JSX.Element => {
    if (home.broken) {
      throw new Error("broken page");
    }
    return <h2>Home</h2>;
  },
}));

const navigation = (): HTMLElement => screen.getByRole("navigation", { name: "Sezioni" });

const homeLink = (): HTMLElement => within(navigation()).getByRole("link", { name: "Home" });

describe("Shell", () => {
  beforeEach(() => {
    home.broken = false;
  });

  it("marks the active section", async () => {
    testRoutes(routes);

    expect(await screen.findByRole("heading", { name: "Home" })).toBeInTheDocument();
    expect(homeLink()).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("link", { name: "Vai al contenuto" })).toHaveAttribute(
      "href",
      "#main-content",
    );
    expect(screen.getByRole("main")).toHaveAttribute("id", "main-content");
    expect(await screen.findByText("Versione 1.2.3")).toBeInTheDocument();
  });

  it("shows a not found page and navigates home, closing the menu", async () => {
    const user = userEvent.setup();
    testRoutes(routes, "/nope");

    expect(await screen.findByRole("heading", { name: "Pagina non trovata" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Torna alla home" })).toHaveAttribute("href", "/");
    expect(homeLink()).not.toHaveAttribute("aria-current");
    expect(document.title).toBe("Pagina non trovata · NoFreeLunch");
    const burger = screen.getByLabelText("Apri o chiudi il menu");
    await user.click(burger);
    expect(burger).toHaveAttribute("aria-expanded", "true");
    await user.click(burger);
    expect(burger).toHaveAttribute("aria-expanded", "false");
    await user.click(burger);

    await user.click(homeLink());

    expect(await screen.findByRole("heading", { name: "Home" })).toBeInTheDocument();
    expect(burger).toHaveAttribute("aria-expanded", "false");
  });

  it("flags what the menu covers so the styles can hide it on a phone", async () => {
    const user = userEvent.setup();
    testRoutes(routes);
    await screen.findByRole("heading", { name: "Home" });
    const skipLink = screen.getByRole("link", { name: "Vai al contenuto" });

    expect(navigation()).toHaveAttribute("data-closed");
    expect(screen.getByRole("main")).not.toHaveAttribute("data-covered");

    await user.click(screen.getByLabelText("Apri o chiudi il menu"));

    expect(navigation()).not.toHaveAttribute("data-closed");
    expect(screen.getByRole("main")).toHaveAttribute("data-covered");
    expect(skipLink).toHaveAttribute("data-covered");
  });

  it("does not reopen the menu through back and forward", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes);
    await screen.findByRole("heading", { name: "Home" });
    await act(() => router.navigate("/nope"));
    const burger = screen.getByLabelText("Apri o chiudi il menu");
    await user.click(burger);

    await act(() => router.navigate(-1));
    expect(burger).toHaveAttribute("aria-expanded", "false");
    await act(() => router.navigate(1));

    expect(burger).toHaveAttribute("aria-expanded", "false");
  });

  it("moves the focus to the content after a navigation, not on the first load", async () => {
    const user = userEvent.setup();
    const { router } = testRoutes(routes, "/nope");
    await screen.findByRole("heading", { name: "Pagina non trovata" });
    expect(document.body).toHaveFocus();

    await user.click(homeLink());
    await waitFor(() => {
      expect(screen.getByRole("main")).toHaveFocus();
    });

    await user.click(screen.getByLabelText("Apri o chiudi il menu"));
    await act(() => router.navigate(-1));

    expect(screen.getByRole("main")).toHaveFocus();
  });

  it("keeps the navigation when a page fails and recovers after navigating", async () => {
    const user = userEvent.setup();
    home.broken = true;
    vi.mocked(console.error).mockImplementation(() => undefined);
    const { router } = testRoutes(routes);

    expect(await screen.findByRole("alert")).toHaveTextContent("Impossibile caricare la pagina");
    expect(screen.getByRole("button", { name: "Ricarica" })).toBeInTheDocument();
    expect(homeLink()).toBeInTheDocument();

    await act(() => router.navigate("/nope"));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    home.broken = false;
    await user.click(homeLink());

    expect(await screen.findByRole("heading", { name: "Home" })).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(console.error).toHaveBeenCalled();
    vi.mocked(console.error).mockClear();
  });

  it("reloads from the failed page", async () => {
    const user = userEvent.setup();
    const reload = vi.fn();
    vi.stubGlobal("location", { origin: window.location.origin, reload });
    home.broken = true;
    vi.mocked(console.error).mockImplementation(() => undefined);
    testRoutes(routes);

    await user.click(await screen.findByRole("button", { name: "Ricarica" }));

    expect(reload).toHaveBeenCalledOnce();
    vi.mocked(console.error).mockClear();
    vi.unstubAllGlobals();
  });

  it("hides the version when it cannot be read", async () => {
    vi.mocked(fetch).mockImplementation(() => Promise.resolve(Response.json({}, { status: 500 })));
    testRoutes(routes);

    await screen.findByRole("heading", { name: "Home" });
    await waitFor(() => {
      expect(fetch).toHaveBeenCalled();
    });

    expect(screen.queryByText(/Versione/)).not.toBeInTheDocument();
  });

  it("changes the colour scheme with translated choices", async () => {
    const user = userEvent.setup();
    await i18n.changeLanguage("en");
    testRoutes(routes);

    await user.click(screen.getByRole("radio", { name: "Dark" }));

    expect(screen.getByRole("radio", { name: "Dark" })).toBeChecked();
    expect(screen.getByRole("radio", { name: "System" })).not.toBeChecked();
  });
});
