import { ActionIcon, VisuallyHidden } from "@mantine/core";
import { IconChevronRight } from "@tabler/icons-react";
import { DataTable as MantineDataTable } from "mantine-datatable";
import type {
  DataTableColumn,
  DataTablePaginationProps,
  DataTableSortProps,
} from "mantine-datatable";
import type { JSX, KeyboardEvent, MouseEvent, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router";
import classes from "./DataTable.module.css";

const EMPTY_HEIGHT = 180;
const ICON_SIZE = 20;

export type Sort = {
  field: string;
  direction: "asc" | "desc";
};

type Paging =
  | { total: number; page: number; pageSize: number; onPageChange: (page: number) => void }
  | { total?: never; page?: never; pageSize?: never; onPageChange?: never };

type Props<T> = Paging & {
  columns: DataTableColumn<T>[];
  records: T[];
  sort?: Sort | null;
  onSortChange?: (sort: Sort) => void;
  loading: boolean;
  emptyText: string;
  onRowClick?: (record: T) => void;
  rowHref?: (record: T) => string;
  rowActions?: (record: T) => ReactNode;
};

export const DataTable = <T extends { id: string | number }>({
  columns,
  records,
  sort,
  onSortChange,
  loading,
  emptyText,
  onRowClick,
  rowHref,
  rowActions,
  ...paging
}: Props<T>): JSX.Element => {
  const { t } = useTranslation();
  const navigate = useNavigate();

  const activate =
    onRowClick ??
    (rowHref === undefined
      ? undefined
      : (record: T): void => {
          void navigate(rowHref(record));
        });

  const linkColumn: DataTableColumn<T>[] =
    rowHref === undefined
      ? []
      : [
          {
            accessor: "rowLink",
            title: <VisuallyHidden>{t("table.actions")}</VisuallyHidden>,
            textAlign: "right",
            cellsClassName: rowActions === undefined ? undefined : classes.actions,
            customCellAttributes:
              rowActions === undefined
                ? undefined
                : () => ({
                    onClick: (event: MouseEvent) => {
                      event.stopPropagation();
                    },
                  }),
            render: (record, index) =>
              rowActions === undefined ? (
                <ActionIcon
                  component={Link}
                  to={rowHref(record)}
                  variant="subtle"
                  aria-label={t("table.openRow", { row: index + 1 })}
                  onClick={(event) => {
                    event.stopPropagation();
                  }}
                >
                  <IconChevronRight size={ICON_SIZE} aria-hidden />
                </ActionIcon>
              ) : (
                rowActions(record)
              ),
          },
        ];

  const sorting: DataTableSortProps<T> =
    onSortChange === undefined
      ? {}
      : {
          sortStatus: {
            columnAccessor: sort?.field ?? "",
            direction: sort?.direction ?? "asc",
          },
          onSortStatusChange: (status) => {
            onSortChange({ field: String(status.columnAccessor), direction: status.direction });
          },
        };

  const pagination: DataTablePaginationProps =
    paging.page === undefined
      ? {}
      : {
          totalRecords: paging.total,
          page: paging.page,
          recordsPerPage: paging.pageSize,
          onPageChange: paging.onPageChange,
          loadingText: t("common.loading"),
          paginationText: ({ from, to, totalRecords }) =>
            t("table.range", { from, to, total: totalRecords }),
          getPaginationControlProps: (control) => ({
            "aria-label": control === "previous" ? t("table.previousPage") : t("table.nextPage"),
          }),
          getPaginationItemProps: (item) => ({
            "aria-label": t("table.page", { page: item }),
          }),
        };

  return (
    <MantineDataTable<T>
      className={classes.table}
      withTableBorder
      borderRadius="md"
      minHeight={records.length === 0 ? EMPTY_HEIGHT : undefined}
      columns={[...columns, ...linkColumn]}
      records={records}
      {...pagination}
      {...sorting}
      sortLabels={{
        unsorted: t("table.notSorted"),
        ascending: t("table.ascending"),
        descending: t("table.descending"),
      }}
      fetching={loading}
      noRecordsText={emptyText}
      highlightOnHover={activate !== undefined}
      onRowClick={
        activate === undefined
          ? undefined
          : ({ record }) => {
              activate(record);
            }
      }
      customRowAttributes={
        activate === undefined || rowHref !== undefined
          ? undefined
          : (record) => ({
              tabIndex: 0,
              onKeyDown: (event: KeyboardEvent) => {
                if (event.key === "Enter" && event.target === event.currentTarget) {
                  activate(record);
                }
              },
            })
      }
    />
  );
};
