import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { ErrorState } from "./ErrorState";
import { testRender } from "./testRender";

describe("ErrorState", () => {
  it("shows the message and retries", async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn();
    testRender(<ErrorState message="Guasto" onRetry={onRetry} />);

    await user.click(screen.getByRole("button", { name: "Riprova" }));

    expect(screen.getByRole("alert")).toHaveTextContent("Guasto");
    expect(onRetry).toHaveBeenCalledOnce();
  });
});
