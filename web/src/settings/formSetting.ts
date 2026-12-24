import type { components } from "../api/schema";
import { parseWholeNumber } from "../ui/wholeNumber";

type Setting = components["schemas"]["Setting"];

export type SettingValue = components["schemas"]["SettingValue"];

export type FieldInput = string | boolean;

export type Unit = {
  one: string;
  other: string;
};

export type FormSetting<K extends string, S extends string> = {
  key: K;
  section: S;
  sectionTitle: string;
  name: string;
  description: string;
  unit?: Unit;
  type: Setting["type"];
  value: SettingValue;
  defaultValue: SettingValue;
  minimum?: number;
  maximum?: number;
};

export type Update<K extends string> = {
  key: K;
  value: SettingValue;
};

export const toInput = (value: SettingValue): FieldInput =>
  typeof value === "boolean" ? value : String(value);

export const toValue = (input: FieldInput): SettingValue | null =>
  typeof input === "boolean" ? input : parseWholeNumber(input);
