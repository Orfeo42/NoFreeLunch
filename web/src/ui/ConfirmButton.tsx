import { Button } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { useRef } from "react";
import type { JSX } from "react";
import { ConfirmDialog } from "./ConfirmDialog";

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
  const [opened, { open, close }] = useDisclosure(false);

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
        <ConfirmDialog
          title={title}
          message={message}
          confirmLabel={confirmLabel}
          danger={danger}
          onClose={dismiss}
          onConfirm={confirm}
        />
      ) : null}
    </>
  );
};
