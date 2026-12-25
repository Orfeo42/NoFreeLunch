import { Button, Group, SegmentedControl, Stack } from "@mantine/core";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconPlus, IconSearchOff } from "@tabler/icons-react";
import type { DataTableColumn } from "mantine-datatable";
import { useEffect, useEffectEvent } from "react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { DataTable } from "./DataTable";
import { EmptyState } from "./EmptyState";
import { PageHeader } from "./PageHeader";
import { QueryState } from "./QueryState";
import { SearchField } from "./SearchField";
import { LIST_PAGE_SIZE, STATUSES } from "./useListParams";
import type { ListState } from "./useListParams";

const ICON_SIZE = 16;
const EMPTY_ICON_SIZE = 28;

type Props<T> = {
  title: string;
  newLabel?: string;
  newPath?: string;
  onNew?: () => void;
  secondaryAction?: ReactNode;
  tabs?: ReactNode;
  summary?: ReactNode;
  filters?: ReactNode;
  emptyAction?: ReactNode;
  searchLabel: string;
  emptyIcon: ReactNode;
  emptyTitle: string;
  emptyText: string;
  list: ListState;
  query: UseQueryResult<{ items: T[]; total: number }>;
  columns: DataTableColumn<T>[];
  rowHref?: (record: T) => string;
  rowActions?: (record: T) => ReactNode;
  onRowClick?: (record: T) => void;
};

export const ListPage = <T extends { id: string | number }>({
  title,
  newLabel,
  newPath,
  onNew,
  secondaryAction,
  tabs,
  summary,
  filters,
  emptyAction,
  searchLabel,
  emptyIcon,
  emptyTitle,
  emptyText,
  list,
  query,
  columns,
  rowHref,
  rowActions,
  onRowClick,
}: Props<T>): JSX.Element => {
  const { t } = useTranslation();
  const lastPage = Math.max(1, Math.ceil((query.data?.total ?? 0) / LIST_PAGE_SIZE));
  const beyond =
    query.data !== undefined &&
    !query.isFetching &&
    !query.isPlaceholderData &&
    list.page > lastPage;
  const showLastPage = useEffectEvent(() => {
    list.replacePage(lastPage);
  });
  useEffect(() => {
    if (beyond) {
      showLastPage();
    }
  }, [beyond]);

  const newIcon = <IconPlus size={ICON_SIZE} aria-hidden />;
  let create: JSX.Element | undefined;
  if (newPath !== undefined) {
    create = (
      <Button component={Link} to={newPath} leftSection={newIcon}>
        {newLabel}
      </Button>
    );
  } else if (onNew !== undefined) {
    create = (
      <Button onClick={onNew} leftSection={newIcon}>
        {newLabel}
      </Button>
    );
  }

  return (
    <>
      <PageHeader
        title={title}
        actions={
          secondaryAction === undefined ? (
            create
          ) : (
            <>
              {secondaryAction}
              {create}
            </>
          )
        }
      />
      {tabs}
      <Stack gap="md">
        <Group align="flex-end" gap="md">
          <SearchField label={searchLabel} value={list.search} onSearch={list.setSearch} />
          {list.archive ? (
            <SegmentedControl
              aria-label={t("list.status")}
              data={STATUSES.map((status) => ({ value: status, label: t(`list.${status}`) }))}
              value={list.filters.status}
              onChange={(value) => {
                list.setFilter("status", value);
              }}
            />
          ) : null}
          {filters}
        </Group>
        <QueryState query={query}>
          {(data) => {
            if (data.total > 0 || query.isPlaceholderData) {
              return (
                <>
                  {summary}
                  <DataTable
                    columns={columns}
                    records={data.items}
                    total={data.total}
                    page={list.page}
                    pageSize={LIST_PAGE_SIZE}
                    sort={{ field: list.sort, direction: list.direction }}
                    onPageChange={list.setPage}
                    onSortChange={list.setSort}
                    loading={query.isFetching}
                    emptyText={t("list.noMatchTitle")}
                    rowHref={rowHref}
                    rowActions={rowActions}
                    onRowClick={onRowClick}
                  />
                </>
              );
            }
            return list.filtered ? (
              <EmptyState
                icon={<IconSearchOff size={EMPTY_ICON_SIZE} />}
                title={t("list.noMatchTitle")}
                text={t("list.noMatchText")}
                action={
                  <Button variant="default" onClick={list.clear}>
                    {t("list.clear")}
                  </Button>
                }
              />
            ) : (
              <EmptyState
                icon={emptyIcon}
                title={emptyTitle}
                text={emptyText}
                action={emptyAction ?? create}
              />
            );
          }}
        </QueryState>
      </Stack>
    </>
  );
};
