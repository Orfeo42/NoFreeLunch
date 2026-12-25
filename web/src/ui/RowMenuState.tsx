import { Loader, Menu } from "@mantine/core";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconRefresh } from "@tabler/icons-react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { ApiError, NOT_FOUND } from "../api/client";
import { errorMessage } from "../api/errorMessage";

const ICON_SIZE = 16;

type Props<T> = {
  query: UseQueryResult<T>;
  goneText: string;
  children: (record: T) => ReactNode;
};

export const RowMenuState = <T,>({ query, goneText, children }: Props<T>): JSX.Element => {
  const { t } = useTranslation();

  if (query.isFetchedAfterMount && query.isError && !query.isFetching) {
    if (query.error instanceof ApiError && query.error.status === NOT_FOUND) {
      return <Menu.Label role="alert">{goneText}</Menu.Label>;
    }
    return (
      <>
        <Menu.Label role="alert">{errorMessage(query.error)}</Menu.Label>
        <Menu.Item
          leftSection={<IconRefresh size={ICON_SIZE} aria-hidden />}
          closeMenuOnClick={false}
          onClick={(event) => {
            event.currentTarget.closest<HTMLElement>('[role="menu"]')?.focus();
            void query.refetch();
          }}
        >
          {t("common.retry")}
        </Menu.Item>
      </>
    );
  }
  if (!query.isFetchedAfterMount || query.data === undefined) {
    return (
      <Menu.Item disabled leftSection={<Loader size={ICON_SIZE} />}>
        {t("common.loading")}
      </Menu.Item>
    );
  }
  return <>{children(query.data)}</>;
};
