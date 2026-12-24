import { Alert, Button, Group, Stack, Text } from "@mantine/core";
import { useMutation } from "@tanstack/react-query";
import { IconAlertCircle } from "@tabler/icons-react";
import { useEffect, useEffectEvent, useRef } from "react";
import type { JSX, ReactNode } from "react";
import { Link } from "react-router";
import { errorMessage } from "../api/errorMessage";
import { ConfirmButton } from "./ConfirmButton";

export type RecordAction<A extends string> = {
  name: A;
  label: string;
  confirm?: { title: string; message: string; danger?: boolean };
};

type Props<A extends string, T> = {
  state: string;
  badge?: ReactNode;
  open?: { label: string; onOpen: () => void };
  link?: { label: string; to: string };
  actions: readonly RecordAction<A>[];
  unsaved: boolean;
  blockedText: string;
  send: (action: A) => Promise<T>;
  onDone: (answer: T) => Promise<void>;
};

export const RecordActions = <A extends string, T>({
  state,
  badge,
  open,
  link,
  actions,
  unsaved,
  blockedText,
  send,
  onDone,
}: Props<A, T>): JSX.Element => {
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
      (element.current?.querySelector<HTMLElement>("button, a") ?? element.current)?.focus();
    }
  }, [state]);

  return (
    <Stack gap="sm">
      <Group ref={element} gap="sm" tabIndex={-1}>
        {badge}
        {open === undefined ? null : (
          <Button disabled={unsaved} onClick={open.onOpen}>
            {open.label}
          </Button>
        )}
        {link === undefined ? null : unsaved ? (
          <Button disabled>{link.label}</Button>
        ) : (
          <Button component={Link} to={link.to}>
            {link.label}
          </Button>
        )}
        {actions.map((action) =>
          action.confirm === undefined ? (
            <Button
              key={action.name}
              variant="default"
              loading={change.isPending}
              disabled={unsaved}
              onClick={() => {
                change.mutate(action.name);
              }}
            >
              {action.label}
            </Button>
          ) : (
            <ConfirmButton
              key={action.name}
              label={action.label}
              title={action.confirm.title}
              message={action.confirm.message}
              danger={action.confirm.danger}
              loading={change.isPending}
              disabled={unsaved}
              onConfirm={() => {
                change.mutate(action.name);
              }}
            />
          ),
        )}
        {unsaved && (actions.length > 0 || link !== undefined || open !== undefined) ? (
          <Text size="sm" c="dimmed">
            {blockedText}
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
