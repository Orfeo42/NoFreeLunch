import { describe, expect, it } from "vitest";
import { defaultVatRate } from "./defaultVatRate";

const rate = {
  id: 1,
  percentage: "22",
  description: "Ordinaria",
  exemption_reason: "",
  archived: false,
  version: 1,
};

describe("defaultVatRate", () => {
  it("is the active ordinary rate", () => {
    const rates = [{ ...rate, id: 2, percentage: "10" }, { ...rate, id: 3, archived: true }, rate];

    expect(defaultVatRate(rates)).toBe(rate);
  });

  it("is none when the ordinary rate is archived", () => {
    expect(defaultVatRate([{ ...rate, archived: true }])).toBeUndefined();
  });
});
