import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { describe, expect, it, vi } from "vitest";
import { SearchField } from "./SearchField";
import { testRender } from "./testRender";

const Harness = ({ onSearch }: { onSearch: (value: string) => void }): JSX.Element => {
  const [value, setValue] = useState("");
  return (
    <>
      <button
        type="button"
        onClick={() => {
          setValue("zeta");
        }}
      >
        fuori
      </button>
      <SearchField
        label="Cerca"
        value={value}
        onSearch={(next) => {
          onSearch(next);
          setValue(next);
        }}
      />
    </>
  );
};

const field = (): HTMLElement => screen.getByRole("searchbox", { name: "Cerca" });

describe("SearchField", () => {
  it("searches once after a pause and keeps the focus", async () => {
    const user = userEvent.setup();
    const onSearch = vi.fn();
    testRender(<Harness onSearch={onSearch} />);

    await user.type(field(), "abc");
    expect(onSearch).not.toHaveBeenCalled();
    await waitFor(() => {
      expect(onSearch).toHaveBeenCalledWith("abc");
    });

    expect(onSearch).toHaveBeenCalledOnce();
    expect(field()).toHaveFocus();
  });

  it("follows a value changed from outside", async () => {
    const user = userEvent.setup();
    testRender(<Harness onSearch={vi.fn()} />);

    await user.click(screen.getByRole("button", { name: "fuori" }));

    expect(field()).toHaveValue("zeta");
  });

  it("keeps a too long text, says so and does not search it", async () => {
    const user = userEvent.setup();
    const onSearch = vi.fn();
    testRender(<Harness onSearch={onSearch} />);

    await user.click(field());
    await user.paste("a".repeat(101));
    await new Promise((resolve) => setTimeout(resolve, 500));

    expect(field()).toHaveValue("a".repeat(101));
    expect(field()).toHaveAccessibleDescription("Il testo è troppo lungo.");
    expect(onSearch).not.toHaveBeenCalled();
  });
});
