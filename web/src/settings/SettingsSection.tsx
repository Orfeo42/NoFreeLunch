import { Alert, Card, Stack, Title } from "@mantine/core";
import { useForm } from "@mantine/form";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { IconAlertCircle } from "@tabler/icons-react";
import { useEffect, useEffectEvent, useId } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import type { components } from "../api/schema";
import { FormActions } from "../ui/FormActions";
import { SETTING_CHANGES_KEY, SETTINGS_KEY } from "./queryKeys";
import { SettingField } from "./SettingField";
import type { FieldValue, Setting } from "./SettingField";

type UpdateBody = components["schemas"]["UpdateSettingsBody"];

type FormValues = {
  values: { key: Setting["key"]; value: FieldValue }[];
};

type Props = {
  section: Setting["section"];
  settings: Setting[];
  onUnsavedChange: (section: Setting["section"], unsaved: boolean) => void;
};

const toFormValues = (settings: Setting[]): FormValues => ({
  values: settings.map(({ key, value }) => ({ key, value })),
});

export const SettingsSection = ({ section, settings, onUnsavedChange }: Props): JSX.Element => {
  const { t } = useTranslation();
  const titleId = useId();
  const queryClient = useQueryClient();
  const form = useForm<FormValues>({
    initialValues: toFormValues(settings),
    validate: {
      values: {
        value: (value) => {
          if (value === "") {
            return t("fieldErrors.required");
          }
          return Number.isSafeInteger(Number(value)) ? null : t("fieldErrors.invalid");
        },
      },
    },
  });
  const changed = form.isDirty();

  const save = useMutation({
    mutationFn: async (body: UpdateBody) => {
      const { data, response } = await api.PATCH("/api/v1/settings", { body });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: async (answer, body) => {
      await queryClient.cancelQueries({ queryKey: SETTINGS_KEY });
      form.resetDirty(body);
      queryClient.setQueryData(SETTINGS_KEY, answer);
      void queryClient.invalidateQueries({ queryKey: SETTING_CHANGES_KEY });
    },
    onError: (error) => {
      form.setErrors(fieldErrors(error));
    },
  });

  const takeLoadedValues = useEffectEvent((loaded: Setting[]) => {
    const next = toFormValues(loaded);
    const merged = next.values.map((item, index) =>
      form.isDirty(`values.${String(index)}.value`)
        ? (form.getValues().values[index] ?? item)
        : item,
    );
    form.resetDirty(next);
    form.setValues({ values: merged });
  });

  useEffect(() => {
    takeLoadedValues(settings);
  }, [settings]);

  useEffect(() => {
    onUnsavedChange(section, changed);
    return () => {
      onUnsavedChange(section, false);
    };
  }, [section, changed, onUnsavedChange]);

  const forgetSaved = (): void => {
    if (save.isSuccess) {
      save.reset();
    }
  };

  const rejected = Object.keys(fieldErrors(save.error));
  const fields = settings.map((_, index) => `values.${String(index)}.value`);
  const general =
    save.isError && (rejected.length === 0 || rejected.some((path) => !fields.includes(path)));

  return (
    <Card withBorder radius="md" padding="lg">
      <form
        noValidate
        aria-labelledby={titleId}
        onSubmit={form.onSubmit(({ values }) => {
          save.mutate({
            values: values.map(({ key, value }) => ({
              key,
              value: typeof value === "boolean" ? value : Number(value),
            })),
          });
        })}
      >
        <Stack gap="lg">
          <Title order={3} id={titleId}>
            {t(`settingSections.${section}`)}
          </Title>
          {settings.map((setting, index) => {
            const path = `values.${String(index)}.value`;
            return (
              <SettingField
                key={setting.key}
                setting={setting}
                value={form.values.values[index]?.value ?? setting.value}
                error={form.errors[path]}
                onChange={(value) => {
                  forgetSaved();
                  form.setFieldValue(path, value);
                }}
              />
            );
          })}
          {general ? (
            <Alert color="red" icon={<IconAlertCircle aria-hidden />}>
              {errorMessage(save.error)}
            </Alert>
          ) : null}
          <FormActions
            changed={changed}
            saving={save.isPending}
            saved={save.isSuccess && !changed}
            onDiscard={() => {
              form.reset();
              save.reset();
            }}
          />
        </Stack>
      </form>
    </Card>
  );
};
