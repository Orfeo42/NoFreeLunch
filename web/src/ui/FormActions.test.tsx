import { act, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { describe, expect, it, vi } from "vitest";
import { i18n } from "../i18n/i18n";
import { FormActions } from "./FormActions";
import { testRender } from "./testRender";

const BASE = { changed: false, saving: false, saved: false, onDiscard: () => undefined };

const Saving = ({
  succeeds,
  answer,
}: {
  succeeds: boolean;
  answer: Promise<void>;
}): JSX.Element => {
  const [state, setState] = useState({ changed: true, saving: false, saved: false });

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        setState({ changed: true, saving: true, saved: false });
        void answer.then(() => {
          setState({ changed: !succeeds, saving: false, saved: succeeds });
        });
      }}
    >
      <FormActions {...state} onDiscard={() => undefined} />
    </form>
  );
};

const deferred = (): { promise: Promise<void>; resolve: () => void } => {
  let resolve: () => void = () => undefined;
  const promise = new Promise<void>((done) => {
    resolve = done;
  });
  return { promise, resolve };
};

describe("FormActions", () => {
  it("disables saving and hides discard when nothing changed", () => {
    testRender(<FormActions {...BASE} />);

    expect(screen.getByRole("button", { name: "Salva" })).toHaveAttribute("aria-disabled", "true");
    expect(screen.queryByRole("button", { name: "Annulla modifiche" })).not.toBeInTheDocument();
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
  });

  it("submits the form it is in and discards moving the focus to the first field", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    const onDiscard = vi.fn();
    testRender(
      <form
        onSubmit={(event) => {
          event.preventDefault();
          onSubmit();
        }}
      >
        <input aria-label="Campo" />
        <FormActions {...BASE} changed onDiscard={onDiscard} />
      </form>,
    );

    await user.click(screen.getByRole("button", { name: "Salva" }));
    await user.click(screen.getByRole("button", { name: "Annulla modifiche" }));

    expect(onSubmit).toHaveBeenCalledOnce();
    expect(onDiscard).toHaveBeenCalledOnce();
    expect(screen.getByRole("textbox", { name: "Campo" })).toHaveFocus();
  });

  it("blocks both buttons while saving", () => {
    testRender(<FormActions {...BASE} changed saving />);

    expect(screen.getByRole("button", { name: "Salva" })).toHaveAttribute("aria-disabled", "true");
    expect(screen.getByRole("button", { name: "Annulla modifiche" })).toBeDisabled();
  });

  it.each([
    { state: "nothing changed", changed: false, saving: false },
    { state: "saving", changed: true, saving: true },
  ])("does not submit while $state, by click or by Enter", async ({ changed, saving }) => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    testRender(
      <form
        onSubmit={(event) => {
          event.preventDefault();
          onSubmit();
        }}
      >
        <input aria-label="Campo" />
        <FormActions {...BASE} changed={changed} saving={saving} />
      </form>,
    );
    const save = screen.getByRole("button", { name: "Salva" });

    await user.click(save);
    expect(save).toHaveFocus();
    await user.keyboard("{Enter}");
    await user.keyboard(" ");
    await user.type(screen.getByRole("textbox", { name: "Campo" }), "a{Enter}");

    expect(onSubmit).not.toHaveBeenCalled();
  });

  it.each([
    { outcome: "success", succeeds: true },
    { outcome: "an error", succeeds: false },
  ])("keeps the focus on Save during the save and after $outcome", async ({ succeeds }) => {
    const user = userEvent.setup();
    const answer = deferred();
    testRender(<Saving succeeds={succeeds} answer={answer.promise} />);
    const save = screen.getByRole("button", { name: "Salva" });

    await user.click(save);
    expect(save).toHaveFocus();
    expect(save).toHaveAttribute("aria-disabled", "true");
    expect(save).not.toHaveAttribute("disabled");
    await act(() => {
      answer.resolve();
      return answer.promise;
    });

    expect(save).toHaveFocus();
    expect(save).not.toHaveAttribute("disabled");
    expect(save).toHaveAttribute("aria-disabled", String(succeeds));
    expect(screen.getByRole("status")).toHaveTextContent(succeeds ? "Salvato" : "");
  });

  it("announces the saved state in English too", async () => {
    await i18n.changeLanguage("en");
    testRender(<FormActions {...BASE} saved />);

    expect(screen.getByRole("status")).toHaveTextContent("Saved");
  });
});
