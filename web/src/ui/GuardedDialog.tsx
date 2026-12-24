import { Button, Group, Modal, Stack, Text } from "@mantine/core";
import { useWindowEvent } from "@mantine/hooks";
import { useEffect, useRef, useState } from "react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";

type Props = {
  title: string;
  changed: boolean;
  busy?: boolean;
  onClose: () => void;
  children: ReactNode;
};

export const GuardedDialog = ({
  title,
  changed,
  busy = false,
  onClose,
  children,
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const [confirming, setConfirming] = useState(false);
  const content = useRef<HTMLDivElement>(null);
  const origin = useRef<Element | null>(null);
  const wasBusy = useRef(busy);

  useEffect(() => {
    const finished = wasBusy.current && !busy;
    wasBusy.current = busy;
    const form = content.current;
    if (!finished || form === null) {
      return;
    }
    if (form.closest('[role="dialog"]')?.contains(document.activeElement) !== true) {
      const target =
        form.querySelector<HTMLElement>('[aria-invalid="true"]') ??
        form.querySelector<HTMLElement>('[type="submit"]');
      target?.focus();
    }
  }, [busy]);

  const requestClose = (): void => {
    if (busy) {
      return;
    }
    if (changed) {
      origin.current = document.activeElement;
      setConfirming(true);
    } else {
      onClose();
    }
  };

  const stay = (): void => {
    setConfirming(false);
    if (origin.current instanceof HTMLElement) {
      origin.current.focus();
    }
  };

  useWindowEvent(
    "keydown",
    (event) => {
      if (event.key !== "Escape" || !(event.target instanceof Element)) {
        return;
      }
      const dialog = event.target.closest('[role="dialog"]');
      if (dialog === null || dialog.contains(content.current)) {
        requestClose();
      }
    },
    { capture: true },
  );

  return (
    <>
      <Modal
        opened
        onClose={requestClose}
        closeOnEscape={false}
        title={title}
        closeButtonProps={{ "aria-label": t("common.close") }}
      >
        <div ref={content}>{children}</div>
      </Modal>
      {confirming ? (
        <Modal
          opened
          onClose={stay}
          title={t("unsavedGuard.title")}
          closeButtonProps={{ "aria-label": t("common.close") }}
        >
          <Stack>
            <Text>{t("unsavedGuard.closeMessage")}</Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={stay}>
                {t("unsavedGuard.stay")}
              </Button>
              <Button color="red.9" onClick={onClose}>
                {t("unsavedGuard.discard")}
              </Button>
            </Group>
          </Stack>
        </Modal>
      ) : null}
    </>
  );
};
