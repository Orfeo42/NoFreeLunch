const PATTERNS = {
  it: {
    mark: ",",
    group: ".",
    grouped: /^(\d+|[1-9]\d{0,2}(?:\.\d{3})+)(?:,(\d+))?$/,
    keypad: /^(\d+)\.(\d{1,2})$/,
  },
  en: {
    mark: ".",
    group: ",",
    grouped: /^(\d+|[1-9]\d{0,2}(?:,\d{3})+)(?:\.(\d+))?$/,
    keypad: /^(\d+),(\d{1,2})$/,
  },
} as const;

export const parseDecimal = (text: string, decimals: number, language: string): string | null => {
  const { group, grouped, keypad } = PATTERNS[language === "en" ? "en" : "it"];
  const trimmed = text.trim();
  const match = grouped.exec(trimmed) ?? keypad.exec(trimmed);
  const [, digits, fraction = ""] = match ?? [];
  if (digits === undefined || fraction.length > decimals) {
    return null;
  }
  const whole = digits.replaceAll(group, "").replace(/^0+(?=\d)/, "");
  return fraction === "" ? whole : `${whole}.${fraction}`;
};

export const decimalText = (value: string, language: string): string =>
  value.replace(".", PATTERNS[language === "en" ? "en" : "it"].mark);
