import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { EmptyState } from "./EmptyState";
import { testRender } from "./testRender";

describe("EmptyState", () => {
  it("shows title, text and action", () => {
    testRender(
      <EmptyState icon="i" title="Vuoto" text="Niente qui" action={<button>Crea</button>} />,
    );

    expect(screen.getByRole("heading", { name: "Vuoto" })).toBeInTheDocument();
    expect(screen.getByText("Niente qui")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Crea" })).toBeInTheDocument();
  });
});
