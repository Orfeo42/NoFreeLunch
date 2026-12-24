import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { CardGrid } from "./CardGrid";
import { testRender } from "./testRender";

describe("CardGrid", () => {
  it("keeps its children in the given order", () => {
    testRender(
      <CardGrid>
        <button type="button">uno</button>
        <button type="button">due</button>
        <button type="button">tre</button>
      </CardGrid>,
    );

    expect(screen.getAllByRole("button").map((button) => button.textContent)).toEqual([
      "uno",
      "due",
      "tre",
    ]);
  });
});
