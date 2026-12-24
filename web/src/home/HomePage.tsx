import { Text } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { APP_NAME } from "../appName";
import { PageHeader } from "../ui/PageHeader";

export const HomePage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("home.title")} · ${APP_NAME}`);

  return (
    <>
      <PageHeader title={t("home.title")} />
      <Text>{t("home.text")}</Text>
    </>
  );
};
