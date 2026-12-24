import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { StatusBadge } from "./StatusBadge";
import type { StatusTone } from "./StatusBadge";
import { testRender } from "./testRender";

const TONES: StatusTone[] = ["neutral", "info", "success", "warning", "danger"];

describe("StatusBadge", () => {
  it.each(TONES)("shows a label and an icon for %s", (tone) => {
    const { container } = testRender(<StatusBadge tone={tone} label="Stato" />);

    expect(screen.getByText("Stato")).toBeInTheDocument();
    expect(container.querySelector("svg")).not.toBeNull();
  });
});
