import { describe, expect, it } from "vitest";
import { i18n } from "../i18n/i18n";
import {
  formatAmount,
  formatCompactAmount,
  formatDate,
  formatDateTime,
  formatMonth,
  formatPercentage,
  formatPrice,
  formatQuantity,
} from "./format";

describe.each([
  {
    language: "it",
    largest: "90.071.992.547.409,91\u00a0€",
    price: "1.234,50\u00a0€",
    smallPrice: "0,0029\u00a0€",
    percentage: "8,25%",
    amount: "1.234,56\u00a0€",
    negative: "-1.234,56\u00a0€",
    zero: "0,00\u00a0€",
    quantity: "1.234,568",
    negativeQuantity: "-2,5",
    compact: "1,05\u00a0Mln\u00a0€",
    shortMonth: "mar 26",
    longMonth: "marzo 2026",
  },
  {
    language: "en",
    largest: "€90,071,992,547,409.91",
    price: "€1,234.50",
    smallPrice: "€0.0029",
    percentage: "8.25%",
    amount: "€1,234.56",
    negative: "-€1,234.56",
    zero: "€0.00",
    quantity: "1,234.568",
    negativeQuantity: "-2.5",
    compact: "€1.05m",
    shortMonth: "Mar 26",
    longMonth: "March 2026",
  },
])("formatters in $language", (expected) => {
  const use = async (): Promise<void> => {
    await i18n.changeLanguage(expected.language);
  };

  it("formats a month and a compact amount for the chart", async () => {
    await use();

    expect(formatMonth("2026-03", "short")).toBe(expected.shortMonth);
    expect(formatMonth("2026-03", "long")).toBe(expected.longMonth);
    expect(formatCompactAmount(105000000)).toBe(expected.compact);
  });

  it("formats a date without a time zone shift", async () => {
    await use();

    expect(formatDate("2026-12-31")).toBe("31/12/2026");
    expect(formatDate("2026-01-01")).toBe("01/01/2026");
  });

  it("formats an instant in the device time zone", async () => {
    await use();

    expect(formatDateTime("2026-12-31T23:05:00Z")).toBe("31/12/2026, 15:05");
  });

  it("formats amounts from cents", async () => {
    await use();

    expect(formatAmount(123456)).toBe(expected.amount);
    expect(formatAmount(-123456)).toBe(expected.negative);
    expect(formatAmount(0)).toBe(expected.zero);
  });

  it("formats quantities with up to three decimals", async () => {
    await use();

    expect(formatQuantity("1234.5678")).toBe(expected.quantity);
    expect(formatQuantity("-2.5")).toBe(expected.negativeQuantity);
    expect(formatQuantity("0")).toBe("0");
  });

  it("formats the largest safe number of cents exactly", async () => {
    await use();

    expect(formatAmount(Number.MAX_SAFE_INTEGER)).toBe(expected.largest);
  });

  it("formats prices with two to four decimals", async () => {
    await use();

    expect(formatPrice("1234.5")).toBe(expected.price);
    expect(formatPrice("0.0029")).toBe(expected.smallPrice);
  });

  it("formats percentages", async () => {
    await use();

    expect(formatPercentage("8.25")).toBe(expected.percentage);
    expect(formatPercentage("22")).toBe("22%");
  });

  it("does not pass digits through a floating point number", async () => {
    await use();

    expect(formatQuantity("9007199254740993.001").replace(/[.,]/g, "")).toBe("9007199254740993001");
  });
});
