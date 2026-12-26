import { Alert, Button, Stack, Text } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { IconAlertCircle } from "@tabler/icons-react";
import { useEffect } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { sessionEnded } from "../api/session";
import { APP_NAME } from "../appName";

export const RouteError = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("pageError.title")} · ${APP_NAME}`);
  useEffect(() => {
    void sessionEnded();
  }, []);

  return (
    <Alert color="red" title={t("pageError.title")} icon={<IconAlertCircle aria-hidden />}>
      <Stack gap="sm" align="flex-start">
        <Text>{t("pageError.text")}</Text>
        <Button
          variant="default"
          onClick={() => {
            window.location.reload();
          }}
        >
          {t("common.reload")}
        </Button>
      </Stack>
    </Alert>
  );
};
