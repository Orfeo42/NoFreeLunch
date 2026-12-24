import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ConfirmButton } from "./ConfirmButton";
import { testRender } from "./testRender";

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
});
