import { ActionIcon, Loader, Menu } from "@mantine/core";
import { useQueryClient } from "@tanstack/react-query";
import type { QueryKey } from "@tanstack/react-query";
import { IconDots } from "@tabler/icons-react";
import { useLayoutEffect, useRef } from "react";
import type { JSX, ReactNode } from "react";
import { ApiError, NOT_FOUND } from "../api/client";
import { ROW_ACTIONS_ATTRIBUTE, rowActionButtons } from "./rowActions";
import classes from "./RowActionsMenu.module.css";

const ICON_SIZE = 20;
const MENU_WIDTH = 280;

type ShownState = {
  status: string;
  payment_status?: string | null;
};

type Props = {
  id: number;
  label: string;
  listKey: QueryKey;
  recordQueryKey: QueryKey;
  shown: ShownState;
  busy?: boolean;
  children: ReactNode;
};

export const RowActionsMenu = ({
  id,
  label,
  listKey,
  recordQueryKey,
  shown,
  busy = false,
  children,
}: Props): JSX.Element => {
  const queryClient = useQueryClient();
  const button = useRef<HTMLButtonElement>(null);

  useLayoutEffect(() => {
    const node = button.current;
    return () => {
      if (node === null || document.activeElement !== node) {
        return;
      }
      const position = rowActionButtons().indexOf(node);
      setTimeout(() => {
        if (document.activeElement === document.body) {
          const left = rowActionButtons();
          (left[position] ?? left.at(-1) ?? document.querySelector("main"))?.focus();
        }
      });
    };
  }, []);

  const refreshIfOutdated = (): void => {
    const error = queryClient.getQueryState(recordQueryKey)?.error;
    const record = queryClient.getQueryData<ShownState>(recordQueryKey);
    const gone = error instanceof ApiError && error.status === NOT_FOUND;
    const changed =
      record !== undefined &&
      (record.status !== shown.status || record.payment_status !== shown.payment_status);
    if (gone || changed) {
      void queryClient.invalidateQueries({ queryKey: listKey });
    }
  };

  return (
    <Menu
      position="bottom-end"
      width={MENU_WIDTH}
      preventPositionChangeWhenVisible={false}
      withOverlay
      overlayProps={{ backgroundOpacity: 0 }}
      clickOutsideEvents={["click", "keydown"]}
      clickOutsideCapture
      onClose={refreshIfOutdated}
    >
      <Menu.Target>
        <ActionIcon
          ref={button}
          className={classes.trigger}
          variant="subtle"
          aria-label={label}
          aria-busy={busy || undefined}
          {...{ [ROW_ACTIONS_ATTRIBUTE]: id }}
        >
          {busy ? <Loader size={ICON_SIZE} /> : <IconDots size={ICON_SIZE} aria-hidden />}
        </ActionIcon>
      </Menu.Target>
      <Menu.Dropdown>{children}</Menu.Dropdown>
    </Menu>
  );
};
