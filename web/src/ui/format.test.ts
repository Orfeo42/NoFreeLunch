import { describe, expect, it } from "vitest";
import { i18n } from "../i18n/i18n";
import { formatAmount, formatDate, formatDateTime, formatQuantity } from "./format";

describe.each([
  {
    language: "it",
    amount: "1.234,56\u00a0€",
    negative: "-1.234,56\u00a0€",
    zero: "0,00\u00a0€",
    quantity: "1.234,568",
    negativeQuantity: "-2,5",
  },
  {
    language: "en",
    amount: "€1,234.56",
    negative: "-€1,234.56",
    zero: "€0.00",
    quantity: "1,234.568",
    negativeQuantity: "-2.5",
  },
])("formatters in $language", (expected) => {
  const use = async (): Promise<void> => {
    await i18n.changeLanguage(expected.language);
  };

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
    expect(formatQuantity(-2.5)).toBe(expected.negativeQuantity);
    expect(formatQuantity(0)).toBe("0");
  });
});
