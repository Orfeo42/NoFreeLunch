import { describe, expect, it } from "vitest";
import { parseWholeNumber } from "./wholeNumber";

describe("parseWholeNumber", () => {
  it.each([
    ["0", 0],
    ["030", 30],
    [" 30 ", 30],
    ["-5", -5],
    ["", null],
    ["-", null],
    ["+5", null],
    ["30,5", null],
    ["30.5", null],
    ["1e3", null],
    ["1.000", null],
    ["1 000", null],
    ["0x10", null],
    ["99999999999999999999", null],
  ])("reads %j as %s", (text, expected) => {
    expect(parseWholeNumber(text)).toBe(expected);
  });
});
