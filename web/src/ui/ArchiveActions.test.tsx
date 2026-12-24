import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { describe, expect, it, vi } from "vitest";
import { ApiError } from "../api/client";
import { ArchiveActions } from "./ArchiveActions";
import type { ArchiveAction } from "./ArchiveActions";
import { testRender } from "./testRender";

const CONFLICT = 409;

const Harness = ({
  unsaved,
  send,
}: {
  unsaved: boolean;
  send: (action: ArchiveAction) => Promise<boolean>;
}): JSX.Element => {
  const [archived, setArchived] = useState(false);
  return (
    <ArchiveActions
      archived={archived}
      unsaved={unsaved}
      title="Archiviare?"
      message="Sicuro?"
      send={send}
      onDone={(answer) => {
        setArchived(answer);
        return Promise.resolve();
      }}
    />
  );
};

describe("ArchiveActions", () => {
  it("archives after a confirmation and restores directly, moving the focus along", async () => {
    const user = userEvent.setup();
    const send = vi.fn((action: ArchiveAction) => Promise.resolve(action === "archive"));
    testRender(<Harness unsaved={false} send={send} />);

    await user.click(screen.getByRole("button", { name: "Archivia" }));
    expect(send).not.toHaveBeenCalled();
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Archivia" }));

    expect(await screen.findByRole("button", { name: "Ripristina" })).toHaveFocus();
    expect(screen.getByText("Archiviato")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Ripristina" }));

    expect(await screen.findByRole("button", { name: "Archivia" })).toHaveFocus();
    expect(screen.queryByText("Archiviato")).not.toBeInTheDocument();
    expect(send.mock.calls.map(([action]) => action)).toEqual(["archive", "restore"]);
  });

  it("is not offered with unsaved changes", () => {
    testRender(<Harness unsaved send={vi.fn()} />);

    expect(screen.getByRole("button", { name: "Archivia" })).toBeDisabled();
    expect(screen.getByText("Prima salva o annulla le modifiche.")).toBeInTheDocument();
  });

  it("shows why it failed", async () => {
    const user = userEvent.setup();
    const send = vi.fn(() =>
      Promise.reject(
        new ApiError(CONFLICT, { title: "x", status: CONFLICT, code: "vat_number_in_use" }),
      ),
    );
    testRender(<Harness unsaved={false} send={send} />);

    await user.click(screen.getByRole("button", { name: "Archivia" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Archivia" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Un altro cliente attivo ha la stessa partita IVA.",
    );
  });
});
