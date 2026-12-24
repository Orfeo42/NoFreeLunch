import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useMemo } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import type { Update } from "./formSetting";
import { SETTING_CHANGES_KEY, SETTINGS_KEY } from "./queryKeys";
import { SettingsForms } from "./SettingsForms";
import { settingUnit } from "./settingValue";

type Props = {
  settings: components["schemas"]["Setting"][];
};

export const EditableSettings = ({ settings }: Props): JSX.Element => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const described = useMemo(
    () =>
      settings.map(({ default_value, ...setting }) => ({
        ...setting,
        defaultValue: default_value,
        sectionTitle: t(`settingSections.${setting.section}`),
        name: t(`settings.${setting.key}.name`),
        description: t(`settings.${setting.key}.description`),
        unit: settingUnit(setting.key),
      })),
    [settings, t],
  );

  const save = useCallback(
    async (values: Update<components["schemas"]["SettingKey"]>[]) => {
      const { data, response } = await api.PATCH("/api/v1/settings", { body: { values } });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      await queryClient.cancelQueries({ queryKey: SETTINGS_KEY });
      queryClient.setQueryData(SETTINGS_KEY, data);
      void queryClient.invalidateQueries({ queryKey: SETTING_CHANGES_KEY });
    },
    [queryClient],
  );

  return <SettingsForms settings={described} onSave={save} />;
};
