import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Amount } from "./Amount";
import classes from "./Amount.module.css";
import { testRender } from "./testRender";

describe("Amount", () => {
  it("shows the sign of a negative amount in the text", () => {
    testRender(<Amount cents={-500} />);

    expect(screen.getByText("-5,00 €")).toHaveClass(classes.amount ?? "", classes.negative ?? "");
  });

  it("does not mark a positive amount", () => {
    testRender(<Amount cents={500} />);

    expect(screen.getByText("5,00 €")).not.toHaveClass(classes.negative ?? "");
  });
});
