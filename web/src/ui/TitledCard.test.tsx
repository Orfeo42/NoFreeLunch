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
  });
});
