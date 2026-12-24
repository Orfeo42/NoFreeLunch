import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { describe, expect, it, vi } from "vitest";
import { ConfirmButton } from "./ConfirmButton";
import { testRender } from "./testRender";

const Disabling = (): JSX.Element => {
  const [done, setDone] = useState(false);

  return (
    <ConfirmButton
      label="Apri"
      title="Titolo"
      message="Sicuro?"
      disabled={done}
      onConfirm={() => {
        setDone(true);
      }}
    />
  );
};

describe("ConfirmButton", () => {
  it("confirms only from the dialog", async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    testRender(
      <ConfirmButton
        danger
        label="Elimina"
        title="Elimina voce"
        message="Sicuro?"
        onConfirm={onConfirm}
      />,
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Elimina" }));
    await user.click(await screen.findByRole("button", { name: "Annulla" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(onConfirm).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Elimina" }));
    const dialog = await screen.findByRole("dialog", { name: "Elimina voce" });
    expect(within(dialog).getByRole("button", { name: "Chiudi" })).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Elimina" }));

    expect(onConfirm).toHaveBeenCalledOnce();
  });

  it.each([
    { way: "cancel", confirmed: 0 },
    { way: "escape", confirmed: 0 },
    { way: "confirm", confirmed: 1 },
  ])("returns the focus to its button after $way", async ({ way, confirmed }) => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    testRender(
      <ConfirmButton label="Apri" title="Titolo" message="Sicuro?" onConfirm={onConfirm} />,
    );
    const trigger = screen.getByRole("button", { name: "Apri" });
    await user.click(trigger);
    const dialog = await screen.findByRole("dialog", { name: "Titolo" });

    if (way === "escape") {
      await user.keyboard("{Escape}");
    } else {
      const name = way === "cancel" ? "Annulla" : "Apri";
      await user.click(within(dialog).getByRole("button", { name }));
    }

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    expect(trigger).toHaveFocus();
    expect(onConfirm).toHaveBeenCalledTimes(confirmed);
  });

  it("copes with a button that is disabled by the confirmation", async () => {
    const user = userEvent.setup();
    testRender(<Disabling />);
    await user.click(screen.getByRole("button", { name: "Apri" }));
    const dialog = await screen.findByRole("dialog", { name: "Titolo" });

    await user.click(within(dialog).getByRole("button", { name: "Apri" }));

    expect(screen.getByRole("button", { name: "Apri" })).toBeDisabled();
  });

  it("takes an accessible name apart from its text", async () => {
    const user = userEvent.setup();
    testRender(
      <ConfirmButton
        label="Apri"
        aria-label="Apri: voce"
        title="Titolo"
        message="Sicuro?"
        onConfirm={() => undefined}
      />,
    );

    const trigger = screen.getByRole("button", { name: "Apri: voce" });
    expect(trigger).toHaveTextContent("Apri");
    await user.click(trigger);

    const dialog = await screen.findByRole("dialog", { name: "Titolo" });
    expect(within(dialog).getByRole("button", { name: "Apri" })).toBeInTheDocument();
  });
});
