import { describe, expect, it } from "vitest";
import { i18n } from "../i18n/i18n";
import { decimalText, parseDecimal } from "./decimal";
import { decimalError } from "./decimalError";
import { formatAmount, formatPrice, formatQuantity } from "./format";

const CENTS_DECIMALS = 2;
const PRICE_DECIMALS = 4;
const QUANTITY_DECIMALS = 3;
const AMOUNTS = 100_000;

const cents = (value: number): string =>
  `${String(Math.floor(value / 100))}.${String(value % 100).padStart(CENTS_DECIMALS, "0")}`;

const shortest = (value: string): string => value.replace(/\.?0+$/, "");

const differences = (language: string): string[] => {
  const found: string[] = [];
  for (let value = 0; value < AMOUNTS; value += 1) {
    const api = cents(value);
    if (parseDecimal(decimalText(api, language), CENTS_DECIMALS, language) !== api) {
      found.push(api);
    }
  }
  return found;
};

describe("parseDecimal in Italian", () => {
  it.each([
    ["0", "0"],
    ["0,29", "0.29"],
    ["12,50", "12.50"],
    ["12.50", "12.50"],
    ["12.5", "12.5"],
    ["1.234,56", "1234.56"],
    ["1234,56", "1234.56"],
    ["1234.56", "1234.56"],
    ["1.234.567,1", "1234567.1"],
    [" 7,5 ", "7.5"],
    ["007", "7"],
    ["0,0001", "0.0001"],
  ])("reads %j as %s", (text, value) => {
    expect(parseDecimal(text, PRICE_DECIMALS, "it")).toBe(value);
  });

  it.each([
    "",
    "-1",
    "+1",
    "1e3",
    ",5",
    ".5",
    "5,",
    "5.",
    "1,234.56",
    "12.34,5",
    "1.23.456",
    "1234.567",
    "0.125",
    "1.234",
    "999.999",
    "12.3456",
    "1,23456",
    "1 234",
    "12,5,0",
    "€ 5",
    "abc",
  ])("refuses %j", (text) => {
    expect(parseDecimal(text, PRICE_DECIMALS, "it")).toBeNull();
  });
});

describe("parseDecimal in English", () => {
  it.each([
    ["0.29", "0.29"],
    ["12,50", "12.50"],
    ["12,5", "12.5"],
    ["1,234.56", "1234.56"],
    ["1234.567", "1234.567"],
  ])("reads %j as %s", (text, value) => {
    expect(parseDecimal(text, PRICE_DECIMALS, "en")).toBe(value);
  });

  it.each(["1.234,56", "1,234", "0,125", "12,34.5", ".5", "5."])("refuses %j", (text) => {
    expect(parseDecimal(text, PRICE_DECIMALS, "en")).toBeNull();
  });
});

describe("parseDecimal", () => {
  it("refuses more decimals than allowed instead of rounding", () => {
    expect(parseDecimal("1,234", CENTS_DECIMALS, "en")).toBe("1234");
    expect(parseDecimal("1.234", CENTS_DECIMALS, "en")).toBeNull();
    expect(parseDecimal("1.234", CENTS_DECIMALS, "it")).toBe("1234");
    expect(parseDecimal("1,2345", QUANTITY_DECIMALS, "it")).toBeNull();
    expect(parseDecimal("1,5", 0, "it")).toBeNull();
  });

  it.each(["it", "en"])("reads back every amount from 0 to 999.99 in %s", (language) => {
    expect(differences(language)).toEqual([]);
  });

  it.each(["it", "en"])("reads back the displayed amounts in %s", async (language) => {
    await i18n.changeLanguage(language);
    const found: string[] = [];
    for (let value = 0; value < AMOUNTS; value += 1) {
      const api = cents(value);
      const amount = formatAmount(value).replace(/[€\s]/g, "");
      const price = formatPrice(api).replace(/[€\s]/g, "");
      if (
        parseDecimal(amount, CENTS_DECIMALS, language) !== api ||
        parseDecimal(price, PRICE_DECIMALS, language) !== api ||
        parseDecimal(formatQuantity(api), QUANTITY_DECIMALS, language) !== shortest(api)
      ) {
        found.push(api);
      }
    }

    expect(found).toEqual([]);
  });
});

describe("decimalError", () => {
  it("explains a number that could be thousands or decimals", async () => {
    await i18n.changeLanguage("it");
    expect(decimalError(" 1.879 ", PRICE_DECIMALS, "it")).toBe(
      "Non è chiaro se sono migliaia o decimali: scrivi 1879 oppure 1,879.",
    );
    expect(decimalError("1.879", CENTS_DECIMALS, "it")).toBeNull();
    expect(decimalError("1,879", PRICE_DECIMALS, "it")).toBeNull();
    expect(decimalError("abc", PRICE_DECIMALS, "it")).toBe("Valore non valido.");
    expect(decimalError("-1.879", QUANTITY_DECIMALS, "it")).toBe("Valore non valido.");
    expect(decimalError("-1.879", QUANTITY_DECIMALS, "it", true)).toBe(
      "Non è chiaro se sono migliaia o decimali: scrivi -1879 oppure -1,879.",
    );
    await i18n.changeLanguage("en");
    expect(decimalError("1,879", PRICE_DECIMALS, "en")).toBe(
      "Thousands or decimals? Write 1879 or 1.879.",
    );
  });
});

describe("decimalText", () => {
  it("writes the decimal mark of the language without grouping", () => {
    expect(decimalText("1234567.125", "it")).toBe("1234567,125");
    expect(decimalText("1234567.125", "en")).toBe("1234567.125");
    expect(decimalText("22", "it")).toBe("22");
    expect(decimalText("", "it")).toBe("");
  });
});

describe("parseDecimal with a sign", () => {
  it("accepts both minus signs only when asked for", () => {
    expect(parseDecimal("-1,5", QUANTITY_DECIMALS, "it", true)).toBe("-1.5");
    expect(parseDecimal(" \u22122 ", QUANTITY_DECIMALS, "it", true)).toBe("-2");
    expect(parseDecimal("3", QUANTITY_DECIMALS, "it", true)).toBe("3");
    expect(parseDecimal("-1,5", QUANTITY_DECIMALS, "it")).toBeNull();
    expect(parseDecimal("\u22121", QUANTITY_DECIMALS, "it")).toBeNull();
    expect(parseDecimal("--1", QUANTITY_DECIMALS, "it", true)).toBeNull();
    expect(parseDecimal("-", QUANTITY_DECIMALS, "it", true)).toBeNull();
    expect(parseDecimal("1-", QUANTITY_DECIMALS, "it", true)).toBeNull();
  });

  it("round trips through decimalText", () => {
    expect(decimalText("-12.5", "it")).toBe("-12,5");
    expect(parseDecimal(decimalText("-12.5", "it"), QUANTITY_DECIMALS, "it", true)).toBe("-12.5");
    expect(parseDecimal(decimalText("-12.5", "en"), QUANTITY_DECIMALS, "en", true)).toBe("-12.5");
  });
});
