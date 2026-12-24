import { Alert, Button, Stack, Text } from "@mantine/core";
import { IconAlertCircle } from "@tabler/icons-react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";

type Props = {
  message: string;
  onRetry: () => void;
};

export const ErrorState = ({ message, onRetry }: Props): JSX.Element => {
  const { t } = useTranslation();

  return (
    <Alert color="red" title={t("errorState.title")} icon={<IconAlertCircle aria-hidden />}>
      <Stack gap="sm" align="flex-start">
        <Text>{message}</Text>
        <Button variant="default" onClick={onRetry}>
          {t("common.retry")}
        </Button>
      </Stack>
    </Alert>
  );
};
