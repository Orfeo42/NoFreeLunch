import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { DateText } from "./DateText";
import { testRender } from "./testRender";

describe("DateText", () => {
  it("shows a machine readable date", () => {
    testRender(<DateText value="2026-12-31" />);

    expect(screen.getByText("31/12/2026")).toHaveAttribute("datetime", "2026-12-31");
  });

  it("shows nothing for a missing date", () => {
    const { container } = testRender(<DateText value="" />);

    expect(container.querySelector("time")).toBeNull();
  });

  it("can show the time", () => {
    testRender(<DateText value="2026-12-31T23:05:00Z" withTime />);

    expect(screen.getByText("31/12/2026, 15:05")).toBeInTheDocument();
  });
});
