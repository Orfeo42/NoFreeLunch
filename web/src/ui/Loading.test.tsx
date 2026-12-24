import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Loading } from "./Loading";
import { testRender } from "./testRender";

describe("Loading", () => {
  it("announces that content is loading", () => {
    testRender(<Loading lines={2} />);

    expect(screen.getByRole("status", { name: "Caricamento in corso" })).toBeInTheDocument();
  });
});
