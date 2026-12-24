import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { testRender } from "./testRender";
import { TitledCard } from "./TitledCard";

describe("TitledCard", () => {
  it("names its region after the title", () => {
    testRender(
      <TitledCard title="Banca">
        <span>contenuto</span>
      </TitledCard>,
    );

    expect(screen.getByRole("region", { name: "Banca" })).toHaveTextContent("contenuto");
    expect(screen.getByRole("region", { name: "Banca" })).not.toHaveAttribute("data-wide");
  });

  it("marks a card that takes two columns", () => {
    testRender(
      <TitledCard title="Note" wide>
        <span>contenuto</span>
      </TitledCard>,
    );

    expect(screen.getByRole("region", { name: "Note" })).toHaveAttribute("data-wide");
  });
});
