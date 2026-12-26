import { Alert, Card, Stack, Title } from "@mantine/core";
import { useForm } from "@mantine/form";
import { useMutation } from "@tanstack/react-query";
import { IconAlertCircle } from "@tabler/icons-react";
import { useEffect, useEffectEvent, useId, useRef } from "react";
import type { JSX } from "react";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import { useSessionDraft } from "../api/session";
import { FormActions } from "../ui/FormActions";
import type { FormSetting, SettingValue, Update } from "./formSetting";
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

const valuesOf = (settings: FormSetting<string, string>[]): Record<string, SettingValue> =>
  Object.fromEntries(settings.map(({ key, value }) => [key, value]));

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
  const titleId = useId();
  const loaded = useRef(valuesOf(settings));
  const form = useForm<Record<string, SettingValue>>({ initialValues: valuesOf(settings) });
  const inputOf = (setting: FormSetting<K, S>): SettingValue =>
    form.values[setting.key] ?? setting.value;
  const changed = settings.filter((setting) => inputOf(setting) !== setting.value);

  const save = useMutation({
    mutationFn: onSave,
    onSuccess: (_, sent) => {
      for (const { key, value } of sent) {
        const path: string = key;
        loaded.current[path] = value;
      }
    },
    onError: (error, sent) => {
      form.setErrors(rejection(error, sent).fields);
    },
  });

  const takeLoadedValues = useEffectEvent((next: Record<string, SettingValue>) => {
    for (const [key, value] of Object.entries(next)) {
      const before = loaded.current[key];
      if (before === value) {
        continue;
      }
      const input = form.getValues()[key];
      if (input === undefined || before === undefined || input === before) {
        form.setFieldValue(key, value);
      }
      loaded.current[key] = value;
    }
  });

  useEffect(() => {
    takeLoadedValues(valuesOf(settings));
  }, [settings]);

  useSessionDraft(
    `settings:${section}`,
    () => {
      const inputs = form.getValues();
      const edited = settings.flatMap(({ key, value }) => {
        const input = inputs[key];
        return input === undefined || input === value ? [] : [[key, input] as const];
      });
      return edited.length === 0 ? undefined : Object.fromEntries(edited);
    },
    (stored) => {
      if (typeof stored !== "object" || stored === null) {
        return;
      }
      for (const { key } of settings) {
        const path: string = key;
        const input: unknown = Reflect.get(stored, path);
        if (typeof input === "boolean") {
          form.setFieldValue(path, input);
        }
      }
    },
  );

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
          save.mutate(changed.map((setting) => ({ key: setting.key, value: inputOf(setting) })));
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
              loaded.current = valuesOf(settings);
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
