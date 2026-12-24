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
const MINUS_SIGNS = /^[-\u2212]/;

const withoutSign = (text: string, signed: boolean): string =>
  signed ? text.trim().replace(MINUS_SIGNS, "") : text.trim();

export const isAmbiguousDecimal = (
  text: string,
  decimals: number,
  language: string,
  signed = false,
): boolean =>
  decimals >= GROUP_LENGTH &&
  PATTERNS[language === "en" ? "en" : "it"].ambiguous.test(withoutSign(text, signed));

export const parseDecimal = (
  text: string,
  decimals: number,
  language: string,
  signed = false,
): string | null => {
  const { group, grouped, keypad } = PATTERNS[language === "en" ? "en" : "it"];
  const negative = signed && MINUS_SIGNS.test(text.trim());
  const trimmed = withoutSign(text, signed);
  const match = grouped.exec(trimmed) ?? keypad.exec(trimmed);
  const [, digits, fraction = ""] = match ?? [];
  if (
    digits === undefined ||
    fraction.length > decimals ||
    isAmbiguousDecimal(text, decimals, language, signed)
  ) {
    return null;
  }
  const whole = digits.replaceAll(group, "").replace(/^0+(?=\d)/, "");
  const unsigned = fraction === "" ? whole : `${whole}.${fraction}`;
  return negative ? `-${unsigned}` : unsigned;
};

export const decimalText = (value: string, language: string): string =>
  value.replace(".", PATTERNS[language === "en" ? "en" : "it"].mark);
