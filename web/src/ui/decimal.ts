const PATTERNS = {
  it: {
    mark: ",",
    group: ".",
    grouped: /^(\d+|[1-9]\d{0,2}(?:\.\d{3})+)(?:,(\d+))?$/,
    keypad: /^(\d+)\.(\d{1,2})$/,
    ambiguous: /^[1-9]\d{0,2}\.\d{3}$/,
  },
  en: {
    mark: ".",
    group: ",",
    grouped: /^(\d+|[1-9]\d{0,2}(?:,\d{3})+)(?:\.(\d+))?$/,
    keypad: /^(\d+),(\d{1,2})$/,
    ambiguous: /^[1-9]\d{0,2},\d{3}$/,
  },
} as const;

const GROUP_LENGTH = 3;

export const isAmbiguousDecimal = (text: string, decimals: number, language: string): boolean =>
  decimals >= GROUP_LENGTH && PATTERNS[language === "en" ? "en" : "it"].ambiguous.test(text.trim());

export const parseDecimal = (text: string, decimals: number, language: string): string | null => {
  const { group, grouped, keypad } = PATTERNS[language === "en" ? "en" : "it"];
  const trimmed = text.trim();
  const match = grouped.exec(trimmed) ?? keypad.exec(trimmed);
  const [, digits, fraction = ""] = match ?? [];
  if (
    digits === undefined ||
    fraction.length > decimals ||
    isAmbiguousDecimal(text, decimals, language)
  ) {
    return null;
  }
  const whole = digits.replaceAll(group, "").replace(/^0+(?=\d)/, "");
  return fraction === "" ? whole : `${whole}.${fraction}`;
};

export const decimalText = (value: string, language: string): string =>
  value.replace(".", PATTERNS[language === "en" ? "en" : "it"].mark);
