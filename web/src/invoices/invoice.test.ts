import { describe, expect, it } from "vitest";
import { invoiceNumber } from "./invoice";

describe("invoiceNumber", () => {
  it("joins number and year", () => {
    expect(invoiceNumber({ number: 12, number_mark: "", year: 2026 })).toBe("12/2026");
  });

  it("puts the mark between number and year", () => {
    expect(invoiceNumber({ number: 5, number_mark: "E", year: 2026 })).toBe("5/E/2026");
  });

  it("is missing for a draft", () => {
    expect(invoiceNumber({ number: null, number_mark: "", year: null })).toBeNull();
  });
});
