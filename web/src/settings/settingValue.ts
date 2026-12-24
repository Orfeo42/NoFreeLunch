import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { formatQuantity } from "../ui/format";
import type { SettingValue, Unit } from "./formSetting";

export const settingUnit = (key: components["schemas"]["SettingKey"]): Unit | undefined => {
  const texts = i18n.t(`settings.${key}`, { returnObjects: true });
  return "unit" in texts ? texts.unit : undefined;
};

export const unitFor = (unit: Unit, count: number | null): string =>
  count !== null && Math.abs(count) === 1 ? unit.one : unit.other;

export const settingValueText = (value: SettingValue, unit: Unit | undefined): string => {
  if (typeof value === "boolean") {
    return i18n.t(value ? "settingsPage.enabled" : "settingsPage.disabled");
  }
  const number = formatQuantity(String(value));
  return unit === undefined ? number : `${number} ${unitFor(unit, value)}`;
};
