import { useDocumentTitle } from "@mantine/hooks";
import { useQuery } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import { PageHeader } from "../ui/PageHeader";
import { QueryState } from "../ui/QueryState";
import { EditableSettings } from "./EditableSettings";
import { SETTINGS_KEY } from "./queryKeys";
import { SettingsHistory } from "./SettingsHistory";

export const SettingsPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("settingsPage.title")} · ${APP_NAME}`);
  const settings = useQuery({
    queryKey: SETTINGS_KEY,
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/settings", { signal });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
  });

  return (
    <>
      <PageHeader title={t("settingsPage.title")} />
      <QueryState query={settings}>
        {(data) => <EditableSettings settings={data.items} />}
      </QueryState>
      <SettingsHistory />
    </>
  );
};
