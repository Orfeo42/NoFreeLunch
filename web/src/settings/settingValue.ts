import { i18n } from "../i18n/i18n";
import type { SettingValue } from "./formSetting";

export const settingValueText = (value: SettingValue): string =>
  i18n.t(value ? "settingsPage.enabled" : "settingsPage.disabled");
