import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Link } from "react-router";
import { describe, expect, it } from "vitest";
import { testRoutes } from "./testRender";
import { UnsavedGuard } from "./UnsavedGuard";

const page = (unsaved: boolean): ReturnType<typeof testRoutes> =>
  testRoutes([
    {
      path: "/",
      element: (
        <main tabIndex={-1}>
          <Link to="/other">Altrove</Link>
          <Link to="/?tab=2">Stessa pagina</Link>
          <UnsavedGuard unsaved={unsaved} />
        </main>
      ),
    },
    { path: "/other", element: <p>Altra pagina</p> },
  ]);

const closed = async (): Promise<void> => {
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
};

const unload = (): boolean => {
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
};

describe("UnsavedGuard", () => {
  it("lets everything through when nothing is unsaved", async () => {
    const user = userEvent.setup();
    page(false);
    expect(unload()).toBe(false);

    await user.click(screen.getByRole("link", { name: "Altrove" }));

    expect(await screen.findByText("Altra pagina")).toBeInTheDocument();
  });

  it.each(["button", "escape"])("stays with the %s and returns the focus", async (way) => {
    const user = userEvent.setup();
    const { router } = page(true);
    const link = screen.getByRole("link", { name: "Altrove" });

    await user.click(link);
    const dialog = await screen.findByRole("dialog", { name: "Modifiche non salvate" });
    if (way === "escape") {
      await user.keyboard("{Escape}");
    } else {
      await user.click(within(dialog).getByRole("button", { name: "Resta" }));
    }

    await closed();
    expect(router.state.location.pathname).toBe("/");
    expect(link).toHaveFocus();
  });

  it("focuses the content when the element that was left cannot take the focus", async () => {
    const user = userEvent.setup();
    const { router } = page(true);

    await act(() => router.navigate("/other"));
    await user.click(await screen.findByRole("button", { name: "Resta" }));

    await closed();
    expect(screen.getByRole("main")).toHaveFocus();
  });

  it("leaves after discarding", async () => {
    const user = userEvent.setup();
    page(true);

    await user.click(screen.getByRole("link", { name: "Altrove" }));
    await user.click(await screen.findByRole("button", { name: "Abbandona modifiche" }));

    expect(await screen.findByText("Altra pagina")).toBeInTheDocument();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("does not ask when the path stays the same", async () => {
    const user = userEvent.setup();
    const { router } = page(true);

    await user.click(screen.getByRole("link", { name: "Stessa pagina" }));

    expect(router.state.location.search).toBe("?tab=2");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("warns before the page is closed", () => {
    page(true);

    expect(unload()).toBe(true);
  });
});
