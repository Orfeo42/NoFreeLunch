import { Anchor, Text } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { APP_NAME } from "../appName";
import { PageHeader } from "../ui/PageHeader";

export const NotFoundPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("notFound.title")} · ${APP_NAME}`);

  return (
    <>
      <PageHeader title={t("notFound.title")} />
      <Text mb="md">{t("notFound.text")}</Text>
      <Anchor component={Link} to="/">
        {t("notFound.link")}
      </Anchor>
    </>
  );
};
