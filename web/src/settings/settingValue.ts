import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { formatQuantity } from "../ui/format";

export const settingValueText = (
  key: components["schemas"]["SettingKey"],
  value: components["schemas"]["SettingValue"],
): string => {
  if (typeof value === "boolean") {
    return i18n.t(value ? "settingsPage.enabled" : "settingsPage.disabled");
  }
  return `${formatQuantity(value)} ${i18n.t(`settings.${key}.unit`, { count: value })}`;
};
