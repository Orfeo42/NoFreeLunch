import { Alert, Card, Stack, Title } from "@mantine/core";
import { useForm } from "@mantine/form";
import { useMutation } from "@tanstack/react-query";
import { IconAlertCircle } from "@tabler/icons-react";
import { useEffect, useEffectEvent, useId, useRef } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import { FormActions } from "../ui/FormActions";
import { toInput, toValue } from "./formSetting";
import type { FieldInput, FormSetting, Update } from "./formSetting";
import { SettingField } from "./SettingField";

type Props<K extends string, S extends string> = {
  section: S;
  title: string;
  settings: FormSetting<K, S>[];
  onSave: (updates: Update<K>[]) => Promise<void>;
  onUnsavedChange: (section: S, unsaved: boolean) => void;
};

type Rejection = {
  fields: Record<string, string>;
  unmatched: boolean;
};

const toInputs = (settings: FormSetting<string, string>[]): Record<string, FieldInput> =>
  Object.fromEntries(settings.map(({ key, value }) => [key, toInput(value)]));

const rejection = (error: unknown, sent: Update<string>[]): Rejection => {
  const errors = Object.entries(fieldErrors(error));
  const matched = errors.flatMap(([path, text]) => {
    const index = /^values\.(\d+)\.value$/.exec(path)?.[1];
    const update = index === undefined ? undefined : sent[Number(index)];
    return update === undefined ? [] : [[update.key, text] as const];
  });
  return {
    fields: Object.fromEntries(matched),
    unmatched: errors.length === 0 || matched.length < errors.length,
  };
};

export const SettingsSection = <K extends string, S extends string>({
  section,
  title,
  settings,
  onSave,
  onUnsavedChange,
}: Props<K, S>): JSX.Element => {
  const { t } = useTranslation();
  const titleId = useId();
  const loaded = useRef(toInputs(settings));
  const form = useForm<Record<string, FieldInput>>({
    initialValues: toInputs(settings),
    validate: (values) =>
      Object.fromEntries(
        Object.entries(values)
          .filter(([, input]) => toValue(input) === null)
          .map(([key, input]) => [
            key,
            String(input).trim() === "" ? t("fieldErrors.required") : t("fieldErrors.invalid"),
          ]),
      ),
  });
  const inputOf = (setting: FormSetting<K, S>): FieldInput =>
    form.values[setting.key] ?? toInput(setting.value);
  const changed = settings.filter((setting) => toValue(inputOf(setting)) !== setting.value);

  const save = useMutation({
    mutationFn: onSave,
    onSuccess: (_, sent) => {
      for (const { key, value } of sent) {
        const path: string = key;
        loaded.current[path] = toInput(value);
        const input = form.getValues()[path];
        if (input !== undefined && toValue(input) === value) {
          form.setFieldValue(path, toInput(value));
        }
      }
    },
    onError: (error, sent) => {
      form.setErrors(rejection(error, sent).fields);
    },
  });

  const takeLoadedValues = useEffectEvent((next: Record<string, FieldInput>) => {
    for (const [key, value] of Object.entries(next)) {
      const before = loaded.current[key];
      if (before === value) {
        continue;
      }
      const input = form.getValues()[key];
      if (input === undefined || before === undefined || toValue(input) === toValue(before)) {
        form.setFieldValue(key, value);
      }
      loaded.current[key] = value;
    }
  });

  useEffect(() => {
    takeLoadedValues(toInputs(settings));
  }, [settings]);

  const unsaved = changed.length > 0;
  useEffect(() => {
    onUnsavedChange(section, unsaved);
    return () => {
      onUnsavedChange(section, false);
    };
  }, [section, unsaved, onUnsavedChange]);

  return (
    <Card withBorder radius="md" padding="lg">
      <form
        noValidate
        aria-labelledby={titleId}
        onSubmit={form.onSubmit(() => {
          save.mutate(
            changed.flatMap((setting) => {
              const value = toValue(inputOf(setting));
              return value === null ? [] : [{ key: setting.key, value }];
            }),
          );
        })}
      >
        <Stack gap="lg">
          <Title order={3} id={titleId}>
            {title}
          </Title>
          {settings.map((setting) => {
            const path: string = setting.key;
            return (
              <SettingField
                key={path}
                setting={setting}
                value={inputOf(setting)}
                error={form.errors[path]}
                onChange={(value) => {
                  if (save.isSuccess) {
                    save.reset();
                  }
                  form.setFieldValue(path, value);
                }}
              />
            );
          })}
          {save.isError && rejection(save.error, save.variables).unmatched ? (
            <Alert color="red" icon={<IconAlertCircle aria-hidden />}>
              {errorMessage(save.error)}
            </Alert>
          ) : null}
          <FormActions
            changed={unsaved}
            saving={save.isPending}
            saved={save.isSuccess && !unsaved}
            onDiscard={() => {
              loaded.current = toInputs(settings);
              form.setValues(loaded.current);
              form.clearErrors();
              save.reset();
            }}
          />
        </Stack>
      </form>
    </Card>
  );
};
