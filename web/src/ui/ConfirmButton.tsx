import { Button, Group, Modal, Stack, Text } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { useRef } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";

type Props = {
  label: string;
  title: string;
  message: string;
  confirmLabel?: string;
  "aria-label"?: string;
  danger?: boolean;
  disabled?: boolean;
  loading?: boolean;
  onConfirm: () => void;
};

export const ConfirmButton = ({
  label,
  title,
  message,
  confirmLabel = label,
  "aria-label": accessibleLabel,
  danger = false,
  disabled = false,
  loading = false,
  onConfirm,
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const [opened, { open, close }] = useDisclosure(false);
  const color = danger ? "red.9" : "indigo";

  const trigger = useRef<HTMLButtonElement>(null);

  const dismiss = (): void => {
    close();
    trigger.current?.focus();
  };

  const confirm = (): void => {
    dismiss();
    onConfirm();
  };

  return (
    <>
      <Button
        ref={trigger}
        variant="default"
        aria-label={accessibleLabel}
        disabled={disabled}
        loading={loading}
        onClick={open}
      >
        {label}
      </Button>
      {opened ? (
        <Modal
          opened
          onClose={dismiss}
          title={title}
          closeButtonProps={{ "aria-label": t("common.close") }}
        >
          <Stack>
            <Text>{message}</Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={dismiss}>
                {t("common.cancel")}
              </Button>
              <Button color={color} onClick={confirm}>
                {confirmLabel}
              </Button>
            </Group>
          </Stack>
        </Modal>
      ) : null}
    </>
  );
};
