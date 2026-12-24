import { Button, Group, NumberInput, Stack, Switch, Text } from "@mantine/core";
import { useRef } from "react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { components } from "../api/schema";
import { settingValueText } from "./settingValue";

export type Setting = components["schemas"]["Setting"];

export type FieldValue = number | string | boolean;

type Props = {
  setting: Setting;
  value: FieldValue;
  error: ReactNode;
  onChange: (value: FieldValue) => void;
};

export const SettingField = ({ setting, value, error, onChange }: Props): JSX.Element => {
  const { t } = useTranslation();
  const input = useRef<HTMLInputElement>(null);
  const { key, minimum, maximum } = setting;
  const name = t(`settings.${key}.name`);
  const description = t(`settings.${key}.description`);

  const range = (): string => {
    if (minimum !== undefined && maximum !== undefined) {
      return t("settingsPage.rangeBetween", { minimum, maximum });
    }
    if (minimum !== undefined) {
      return t("settingsPage.rangeFrom", { minimum });
    }
    return maximum === undefined ? "" : t("settingsPage.rangeUpTo", { maximum });
  };

  const control = (): JSX.Element => {
    switch (setting.type) {
      case "integer":
        return (
          <NumberInput
            ref={input}
            label={name}
            description={`${description} ${range()}`.trim()}
            error={error}
            suffix={` ${t(`settings.${key}.unit`, { count: Number(value) })}`}
            min={minimum}
            max={maximum}
            clampBehavior="none"
            allowDecimal={false}
            allowNegative={minimum === undefined || minimum < 0}
            allowLeadingZeros={false}
            value={typeof value === "boolean" ? "" : value}
            onChange={(next) => {
              onChange(typeof next === "bigint" ? String(next) : next);
            }}
          />
        );
      case "boolean":
        return (
          <Switch
            ref={input}
            size="md"
            label={name}
            aria-label={name}
            description={description}
            error={error}
            checked={value === true}
            onChange={(event) => {
              onChange(event.currentTarget.checked);
            }}
          />
        );
    }
  };

  return (
    <Stack gap="xs">
      {control()}
      <Group gap="sm" justify="space-between">
        <Text size="sm" c="dimmed">
          {t("settingsPage.defaultValue", {
            value: settingValueText(key, setting.default_value),
          })}
        </Text>
        {value === setting.default_value ? null : (
          <Button
            variant="subtle"
            size="compact-sm"
            aria-label={t("settingsPage.restoreDefaultOf", { name })}
            onClick={() => {
              input.current?.focus();
              onChange(setting.default_value);
            }}
          >
            {t("settingsPage.restoreDefault")}
          </Button>
        )}
      </Group>
    </Stack>
  );
};
