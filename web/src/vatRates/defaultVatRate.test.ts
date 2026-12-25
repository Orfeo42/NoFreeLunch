import { describe, expect, it } from "vitest";
import { defaultVatRate } from "./defaultVatRate";

const rate = {
  id: 1,
  percentage: "10",
  description: "Ridotta",
  exemption_reason: "",
  archived: false,
  default: true,
  version: 1,
};
const ordinary = { ...rate, id: 2, percentage: "22", default: false };

describe("defaultVatRate", () => {
  it("is the rate marked as default, whatever its percentage", () => {
    expect(defaultVatRate([ordinary, rate])).toBe(rate);
  });

  it("is none when no rate is the default", () => {
    expect(defaultVatRate([ordinary])).toBeUndefined();
  });

  it("is none when the default is archived", () => {
    expect(defaultVatRate([{ ...rate, archived: true }])).toBeUndefined();
  });
});
