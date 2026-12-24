const BUSINESS_ZONE = "Europe/Rome";

export const businessDay = (instant: Date): string => {
  const parts = new Intl.DateTimeFormat("en-GB", {
    timeZone: BUSINESS_ZONE,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).formatToParts(instant);
  const part = (type: Intl.DateTimeFormatPartTypes): string =>
    parts.find((item) => item.type === type)?.value ?? "";
  return `${part("year")}-${part("month")}-${part("day")}`;
};

export const today = (): string => businessDay(new Date());
