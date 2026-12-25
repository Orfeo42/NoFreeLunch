import type { components } from "../api/schema";

export type SettingValue = components["schemas"]["SettingValue"];

export type FormSetting<K extends string, S extends string> = {
  key: K;
  section: S;
  sectionTitle: string;
  name: string;
  description: string;
  value: SettingValue;
  defaultValue: SettingValue;
};

export type Update<K extends string> = {
  key: K;
  value: SettingValue;
};
