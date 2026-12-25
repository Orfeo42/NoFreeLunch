import { Button, Menu } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, NOT_FOUND } from "../api/client";
import { RowActionsMenu } from "./RowActionsMenu";
import { RowMenuState } from "./RowMenuState";
import { testRender } from "./testRender";
import { useRowDialog } from "./useRowDialog";

const FAILED = 500;

const server = { load: vi.fn<() => Promise<string>>(), list: vi.fn<() => Promise<number>>() };
const clicked = vi.fn();

const Items = ({ id, onAction }: { id: number; onAction: () => void }): JSX.Element => {
  const query = useQuery({
    queryKey: ["record", id],
    queryFn: () => server.load(),
    refetchOnMount: "always",
  });

  return (
    <RowMenuState query={query} goneText="Sparito">
      {(record) => <Menu.Item onClick={onAction}>{record}</Menu.Item>}
    </RowMenuState>
  );
};

const Rows = (): JSX.Element => {
  const [ids, setIds] = useState([1, 2]);
  const { opened, open, close } = useRowDialog<"edit">();
  useQuery({ queryKey: ["list"], queryFn: () => server.list() });

  return (
    <main tabIndex={-1}>
      {ids.map((id) => (
        <div
          key={id}
          onClick={() => {
            clicked();
          }}
        >
          <RowActionsMenu
            id={id}
            label={`Azioni ${String(id)}`}
            listKey={["list"]}
            recordQueryKey={["record", id]}
          >
            <Items
              id={id}
              onAction={() => {
                open(id, "edit");
              }}
            />
          </RowActionsMenu>
        </div>
      ))}
      {opened === null ? null : (
        <>
          <Button onClick={close}>Chiudi finestra</Button>
          <Button
            onClick={() => {
              setIds((left) => left.filter((id) => id !== opened.id));
              close();
            }}
          >
            Togli e chiudi
          </Button>
        </>
      )}
      <Button
        onClick={(event) => {
          event.currentTarget.blur();
          setIds([]);
        }}
      >
        Svuota
      </Button>
    </main>
  );
};

const trigger = (id: number): HTMLElement =>
  screen.getByRole("button", { name: `Azioni ${String(id)}` });

const openMenu = async (user: UserEvent, id: number): Promise<void> => {
  await user.click(trigger(id));
  await screen.findByRole("menu");
};

beforeEach(() => {
  server.load.mockReset().mockResolvedValue("Voce");
  server.list.mockReset().mockResolvedValue(1);
  clicked.mockReset();
});

describe("RowActionsMenu", () => {
  it("reads nothing until it is opened, then shows the items", async () => {
    const user = userEvent.setup();
    testRender(<Rows />);
    expect(server.load).not.toHaveBeenCalled();

    await openMenu(user, 1);

    expect(await screen.findByRole("menuitem", { name: "Voce" })).toBeInTheDocument();
    expect(server.load).toHaveBeenCalledOnce();
  });

  it("shows that it is loading", async () => {
    const user = userEvent.setup();
    server.load.mockReturnValue(new Promise<string>(() => undefined));
    testRender(<Rows />);

    await openMenu(user, 1);

    expect(screen.getByRole("menuitem", { name: "Caricamento in corso" })).toBeDisabled();
  });

  it("shows a failure and retries, keeping the keyboard in the menu", async () => {
    const user = userEvent.setup();
    server.load.mockRejectedValueOnce(new ApiError(FAILED, null));
    testRender(<Rows />);
    await openMenu(user, 1);
    expect(await screen.findByRole("alert")).toHaveTextContent("errore imprevisto");

    await user.click(screen.getByRole("menuitem", { name: "Riprova" }));

    expect(await screen.findByRole("menuitem", { name: "Voce" })).toBeInTheDocument();
    expect(screen.getByRole("menu")).toHaveFocus();
  });

  it("says that the record is gone and reads the list again when closed", async () => {
    const user = userEvent.setup();
    server.load.mockRejectedValue(new ApiError(NOT_FOUND, null));
    testRender(<Rows />);
    await openMenu(user, 1);
    expect(await screen.findByRole("alert")).toHaveTextContent("Sparito");
    expect(screen.queryByRole("menuitem")).not.toBeInTheDocument();
    expect(server.list).toHaveBeenCalledOnce();

    await user.keyboard("{Escape}");

    await waitFor(() => {
      expect(server.list).toHaveBeenCalledTimes(2);
    });
  });

  it("leaves the list alone when closed otherwise", async () => {
    const user = userEvent.setup();
    testRender(<Rows />);
    await openMenu(user, 1);
    await screen.findByRole("menuitem", { name: "Voce" });

    await user.keyboard("{Escape}");

    await waitFor(() => {
      expect(screen.queryByRole("menu")).not.toBeInTheDocument();
    });
    await waitFor(() => {
      expect(trigger(1)).toHaveFocus();
    });
    expect(server.list).toHaveBeenCalledOnce();
  });

  it("keeps its clicks away from the row", async () => {
    const user = userEvent.setup();
    testRender(<Rows />);
    await openMenu(user, 1);

    await user.click(await screen.findByRole("menuitem", { name: "Voce" }));

    expect(clicked).not.toHaveBeenCalled();
  });

  it("gives the focus back to the button of the row when a dialog closes", async () => {
    const user = userEvent.setup();
    testRender(<Rows />);
    await openMenu(user, 2);
    await user.click(await screen.findByRole("menuitem", { name: "Voce" }));

    await user.click(screen.getByRole("button", { name: "Chiudi finestra" }));

    expect(trigger(2)).toHaveFocus();
  });

  it("gives the focus to the content when the row left before the dialog closed", async () => {
    const user = userEvent.setup();
    testRender(<Rows />);
    await openMenu(user, 1);
    await user.click(await screen.findByRole("menuitem", { name: "Voce" }));

    await user.click(screen.getByRole("button", { name: "Togli e chiudi" }));

    expect(document.body).not.toHaveFocus();
  });

  it("gives the focus to the content when the focused row leaves and none is left", async () => {
    testRender(<Rows />);
    trigger(1).focus();

    screen.getByRole("button", { name: "Svuota" }).click();

    await waitFor(() => {
      expect(screen.getByRole("main")).toHaveFocus();
    });
  });
});
