import { Stack, Text } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { IconClipboardList } from "@tabler/icons-react";
import type { DataTableColumn } from "mantine-datatable";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import { DOCUMENT_FILTERS } from "../documents/filterRules";
import { Amount } from "../ui/Amount";
import classes from "../ui/cells.module.css";
import { ConfirmDialog } from "../ui/ConfirmDialog";
import { DateText } from "../ui/DateText";
import { ListPage } from "../ui/ListPage";
import { NEW_ID } from "../ui/recordState";
import { LIST_PAGE_SIZE, useListParams } from "../ui/useListParams";
import { wideScreen } from "../ui/wideScreen";
import { ORDER_LIST_KEY, ORDER_STATUSES, orderNumber } from "./order";
import type { OrderSummary } from "./order";
import { ORDER_STATE_ACTIONS } from "./orderActions";
import { OrderActionsMenu } from "./OrderActionsMenu";
import { OrderFilters } from "./OrderFilters";
import { OrderStatusBadge } from "./OrderStatusBadge";
import { useOrderRowActions } from "./useOrderRowActions";

const ICON_SIZE = 28;

export const OrdersPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("ordersPage.title")} · ${APP_NAME}`);
  const list = useListParams({
    sorts: ["date", "number", "customer", "gross"],
    direction: "desc",
    filters: { status: ORDER_STATUSES, ...DOCUMENT_FILTERS },
  });
  const { search, sort, direction, page, filters } = list;
  const orders = useQuery({
    queryKey: [...ORDER_LIST_KEY, { search, sort, direction, page, ...filters }],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/orders", {
        params: {
          query: {
            search: search === "" ? undefined : search,
            status: filters.status,
            customer_id: filters.customer_id === "" ? undefined : Number(filters.customer_id),
            from: filters.from === "" ? undefined : filters.from,
            to: filters.to === "" ? undefined : filters.to,
            sort,
            direction,
            page,
            page_size: LIST_PAGE_SIZE,
          },
        },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    placeholderData: keepPreviousData,
  });

  const rowActions = useOrderRowActions();
  const opened = rowActions.opened;
  const dialog = opened === null ? null : ORDER_STATE_ACTIONS[opened.action];

  const columns: DataTableColumn<OrderSummary>[] = [
    {
      accessor: "number",
      title: t("ordersPage.number"),
      sortable: true,
      noWrap: true,
      render: (order) => (
        <Stack gap={4}>
          <Text inherit>{orderNumber(order)}</Text>
          <Text size="sm" c="dimmed" hiddenFrom="md">
            <DateText value={order.date} />
          </Text>
        </Stack>
      ),
    },
    {
      accessor: "date",
      title: t("ordersPage.date"),
      sortable: true,
      visibleMediaQuery: wideScreen,
      render: (order) => <DateText value={order.date} />,
    },
    {
      accessor: "customer",
      title: t("ordersPage.customer"),
      sortable: true,
      cellsClassName: classes.wrap,
      render: (order) => (
        <Stack gap={4} align="flex-start">
          <Text inherit>{order.customer_name}</Text>
          <Text component="div" className={classes.phoneBadge} hiddenFrom="md">
            <OrderStatusBadge status={order.status} />
          </Text>
        </Stack>
      ),
    },
    {
      accessor: "expected_delivery_date",
      title: t("ordersPage.expected"),
      visibleMediaQuery: wideScreen,
      render: (order) =>
        order.expected_delivery_date === null ? null : (
          <DateText value={order.expected_delivery_date} />
        ),
    },
    {
      accessor: "status",
      title: t("ordersPage.status"),
      visibleMediaQuery: wideScreen,
      render: (order) => <OrderStatusBadge status={order.status} />,
    },
    {
      accessor: "gross",
      title: t("ordersPage.total"),
      sortable: true,
      textAlign: "right",
      noWrap: true,
      render: (order) => <Amount cents={order.gross_cents} />,
    },
  ];

  return (
    <>
      <ListPage
        title={t("ordersPage.title")}
        newLabel={t("ordersPage.newOrder")}
        newPath={`/orders/${NEW_ID}`}
        searchLabel={t("ordersPage.search")}
        emptyIcon={<IconClipboardList size={ICON_SIZE} />}
        emptyTitle={t("ordersPage.emptyTitle")}
        emptyText={t("ordersPage.emptyText")}
        filters={<OrderFilters list={list} />}
        list={list}
        query={orders}
        columns={columns}
        rowHref={(order) => `/orders/${String(order.id)}`}
        rowActions={(order) => (
          <OrderActionsMenu order={order} busyId={rowActions.busyId} onAction={rowActions.choose} />
        )}
      />
      {dialog === null ? null : (
        <ConfirmDialog
          title={t(dialog.confirm === null ? dialog.labelKey : dialog.confirm.titleKey)}
          message={dialog.confirm === null ? undefined : t(dialog.confirm.messageKey)}
          confirmLabel={t(dialog.labelKey)}
          danger={dialog.confirm?.danger}
          busy={rowActions.busyId !== null}
          failure={rowActions.failure}
          onClose={rowActions.close}
          onConfirm={rowActions.confirm}
        />
      )}
    </>
  );
};
