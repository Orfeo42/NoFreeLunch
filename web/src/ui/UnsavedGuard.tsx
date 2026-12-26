import { Button, Group, Modal, Stack, Text } from "@mantine/core";
import { useCallback, useEffect, useRef } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { NavigationType, useBlocker } from "react-router";
import type { BlockerFunction } from "react-router";
import { draftsKept } from "../api/session";
import { CREATED_STATE } from "./recordState";

type Props = {
  unsaved: boolean;
};

export const UnsavedGuard = ({ unsaved }: Props): JSX.Element | null => {
  const { t } = useTranslation();
  const origin = useRef<Element | null>(null);
  const blocker = useBlocker(
    useCallback<BlockerFunction>(
      ({ currentLocation, nextLocation, historyAction }) => {
        const created =
          historyAction === NavigationType.Replace && nextLocation.state === CREATED_STATE;
        const leaving = unsaved && !created && currentLocation.pathname !== nextLocation.pathname;
        if (leaving) {
          origin.current = document.activeElement;
        }
        return leaving;
      },
      [unsaved],
    ),
  );

  useEffect(() => {
    if (!unsaved) {
      return undefined;
    }
    const warn = (event: BeforeUnloadEvent): void => {
      if (!draftsKept()) {
        event.preventDefault();
      }
    };
    window.addEventListener("beforeunload", warn);
    return () => {
      window.removeEventListener("beforeunload", warn);
    };
  }, [unsaved]);

  if (blocker.state !== "blocked") {
    return null;
  }

  const stay = (): void => {
    blocker.reset();
    if (origin.current instanceof HTMLElement) {
      origin.current.focus();
    }
    if (document.activeElement !== origin.current) {
      document.querySelector("main")?.focus();
    }
  };

  return (
    <Modal
      opened
      onClose={stay}
      title={t("unsavedGuard.title")}
      closeButtonProps={{ "aria-label": t("common.close") }}
    >
      <Stack>
        <Text>{t("unsavedGuard.message")}</Text>
        <Group justify="flex-end">
          <Button variant="default" onClick={stay}>
            {t("unsavedGuard.stay")}
          </Button>
          <Button color="red.9" onClick={blocker.proceed}>
            {t("unsavedGuard.discard")}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
};
