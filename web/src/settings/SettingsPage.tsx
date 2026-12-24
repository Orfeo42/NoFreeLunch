import { useDocumentTitle } from "@mantine/hooks";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { APP_NAME } from "../appName";
import { QueryState } from "../ui/QueryState";
import { EditableSettings } from "./EditableSettings";
import { SettingsHistory } from "./SettingsHistory";
import { useSettings } from "./useSettings";

export const SettingsPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("settingsPage.tabs.general")} · ${t("settingsPage.title")} · ${APP_NAME}`);
  const settings = useSettings();

  return (
    <>
      <QueryState query={settings}>
        {(data) => <EditableSettings settings={data.items} />}
      </QueryState>
      <SettingsHistory />
    </>
  );
};
