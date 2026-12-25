import { Alert, Button, Group, Modal, Stack, Text } from "@mantine/core";
import { IconAlertCircle } from "@tabler/icons-react";
import { useEffect, useRef } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";

type Props = {
  title: string;
  message?: string;
  confirmLabel: string;
  danger?: boolean;
  busy?: boolean;
  failure?: string | null;
  onClose: () => void;
  onConfirm: () => void;
};

export const ConfirmDialog = ({
  title,
  message,
  confirmLabel,
  danger = false,
  busy = false,
  failure = null,
  onClose,
  onConfirm,
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const cancel = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (failure !== null) {
      cancel.current?.focus();
    }
  }, [failure]);

  return (
    <Modal
      opened
      onClose={() => {
        if (!busy) {
          onClose();
        }
      }}
      title={title}
      closeButtonProps={{ "aria-label": t("common.close") }}
    >
      <Stack>
        {message === undefined ? null : <Text>{message}</Text>}
        {failure === null ? null : (
          <Alert color="red" role="alert" icon={<IconAlertCircle aria-hidden />}>
            {failure}
          </Alert>
        )}
        <Group justify="flex-end">
          <Button ref={cancel} variant="default" disabled={busy} onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button color={danger ? "red.9" : "indigo"} loading={busy} onClick={onConfirm}>
            {confirmLabel}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
};
