import { Alert, Button, Group, Stack, Text } from "@mantine/core";
import { useMutation } from "@tanstack/react-query";
import { IconAlertCircle } from "@tabler/icons-react";
import { useEffect, useEffectEvent, useRef } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { errorMessage } from "../api/errorMessage";
import { ConfirmButton } from "./ConfirmButton";
import { StatusBadge } from "./StatusBadge";

export type ArchiveAction = "archive" | "restore";

type Props<T> = {
  archived: boolean;
  unsaved: boolean;
  title: string;
  message: string;
  send: (action: ArchiveAction) => Promise<T>;
  onDone: (answer: T) => Promise<void>;
};

export const ArchiveActions = <T,>({
  archived,
  unsaved,
  title,
  message,
  send,
  onDone,
}: Props<T>): JSX.Element => {
  const { t } = useTranslation();
  const element = useRef<HTMLDivElement>(null);
  const acted = useRef(false);
  const change = useMutation({
    mutationFn: send,
    onSuccess: async (answer) => {
      acted.current = true;
      await onDone(answer);
    },
  });

  const forgetError = useEffectEvent(() => {
    if (change.isError) {
      change.reset();
    }
  });
  useEffect(() => {
    forgetError();
  }, [unsaved]);

  useEffect(() => {
    if (acted.current) {
      acted.current = false;
      element.current?.querySelector("button")?.focus();
    }
  }, [archived]);

  return (
    <Stack gap="sm">
      <Group ref={element} gap="sm">
        {archived ? <StatusBadge tone="warning" label={t("archive.badge")} /> : null}
        {archived ? (
          <Button
            variant="default"
            loading={change.isPending}
            disabled={unsaved}
            onClick={() => {
              change.mutate("restore");
            }}
          >
            {t("archive.restore")}
          </Button>
        ) : (
          <ConfirmButton
            label={t("archive.archive")}
            title={title}
            message={message}
            loading={change.isPending}
            disabled={unsaved}
            onConfirm={() => {
              change.mutate("archive");
            }}
          />
        )}
        {unsaved ? (
          <Text size="sm" c="dimmed">
            {t("archive.blocked")}
          </Text>
        ) : null}
      </Group>
      {change.isError ? (
        <Alert color="red" icon={<IconAlertCircle aria-hidden />}>
          {errorMessage(change.error)}
        </Alert>
      ) : null}
    </Stack>
  );
};
