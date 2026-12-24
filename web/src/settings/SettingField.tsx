import { Button, Group, Stack, Switch, Text } from "@mantine/core";
import { useRef } from "react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { parseWholeNumber } from "../ui/wholeNumber";
import { WholeNumberInput } from "../ui/WholeNumberInput";
import { toInput, toValue } from "./formSetting";
import type { FieldInput, FormSetting } from "./formSetting";
import { settingValueText, unitFor } from "./settingValue";

type Props = {
  setting: FormSetting<string, string>;
  value: FieldInput;
  error: ReactNode;
  onChange: (value: FieldInput) => void;
};

export const SettingField = ({ setting, value, error, onChange }: Props): JSX.Element => {
  const { t } = useTranslation();
  const input = useRef<HTMLInputElement>(null);
  const { name, description, unit, minimum, maximum, defaultValue } = setting;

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
      case "integer": {
        const text = String(value);
        return (
          <WholeNumberInput
            ref={input}
            label={name}
            description={`${description} ${range()}`.trim()}
            error={error}
            unit={unit === undefined ? undefined : unitFor(unit, parseWholeNumber(text))}
            value={text}
            onChange={onChange}
            required
          />
        );
      }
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
          {t("settingsPage.defaultValue", { value: settingValueText(defaultValue, unit) })}
        </Text>
        {toValue(value) === defaultValue ? null : (
          <Button
            variant="subtle"
            size="compact-sm"
            aria-label={t("settingsPage.restoreDefaultOf", { name })}
            onClick={() => {
              input.current?.focus();
              onChange(toInput(defaultValue));
            }}
          >
            {t("settingsPage.restoreDefault")}
          </Button>
        )}
      </Group>
    </Stack>
  );
};
