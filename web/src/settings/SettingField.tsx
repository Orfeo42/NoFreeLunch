import { Button, Group, Stack, Switch, Text } from "@mantine/core";
import { useRef } from "react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { FormSetting, SettingValue } from "./formSetting";
import { settingValueText } from "./settingValue";

type Props = {
  setting: FormSetting<string, string>;
  value: SettingValue;
  error: ReactNode;
  onChange: (value: SettingValue) => void;
};

export const SettingField = ({ setting, value, error, onChange }: Props): JSX.Element => {
  const { t } = useTranslation();
  const input = useRef<HTMLInputElement>(null);
  const { name, description, defaultValue } = setting;

  return (
    <Stack gap="xs">
      <Switch
        ref={input}
        size="md"
        label={name}
        aria-label={name}
        description={description}
        error={error}
        aria-invalid={Boolean(error)}
        checked={value}
        onChange={(event) => {
          onChange(event.currentTarget.checked);
        }}
      />
      <Group gap="sm" justify="space-between">
        <Text size="sm" c="dimmed">
          {t("settingsPage.defaultValue", { value: settingValueText(defaultValue) })}
        </Text>
        {value === defaultValue ? null : (
          <Button
            variant="subtle"
            size="compact-sm"
            aria-label={t("settingsPage.restoreDefaultOf", { name })}
            onClick={() => {
              input.current?.focus();
              onChange(defaultValue);
            }}
          >
            {t("settingsPage.restoreDefault")}
          </Button>
        )}
      </Group>
    </Stack>
  );
};
