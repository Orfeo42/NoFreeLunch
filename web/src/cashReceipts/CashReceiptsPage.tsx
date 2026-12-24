import { NativeSelect, Stack, Text } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { IconCash } from "@tabler/icons-react";
import type { DataTableColumn } from "mantine-datatable";
import { useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import { DocumentFilters } from "../documents/DocumentFilters";
import { PERIOD_FILTERS } from "../documents/filterRules";
import { RevenueTabs } from "../invoices/RevenueTabs";
import { Amount } from "../ui/Amount";
import cells from "../ui/cells.module.css";
import { DateText } from "../ui/DateText";
import { formatAmount, formatPercentage } from "../ui/format";
import { ListPage } from "../ui/ListPage";
import { StatusBadge } from "../ui/StatusBadge";
import { LIST_PAGE_SIZE, useListParams } from "../ui/useListParams";
import { wideScreen } from "../ui/wideScreen";
import { CASH_RECEIPT_KEY, CASH_RECEIPT_STATUSES } from "./cashReceipt";
import type { CashReceipt } from "./cashReceipt";
import { ReceiptDialog } from "./ReceiptDialog";
import { RecordDialog } from "./RecordDialog";

const ICON_SIZE = 28;
const NOTE_LINES = 2;

export const CashReceiptsPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("cashReceipts.title")} · ${APP_NAME}`);
  const list = useListParams({
    sorts: ["date", "gross"],
    direction: "desc",
    filters: { ...PERIOD_FILTERS, status: CASH_RECEIPT_STATUSES },
  });
  const { search, sort, direction, page, filters } = list;
  const receipts = useQuery({
    queryKey: [...CASH_RECEIPT_KEY, { search, sort, direction, page, ...filters }],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/cash-receipts", {
        params: {
          query: {
            search: search === "" ? undefined : search,
            status: filters.status === "all" ? undefined : filters.status,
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
  const [recording, setRecording] = useState(false);
  const [opened, setOpened] = useState<CashReceipt | null>(null);
  const origin = useRef<Element | null>(null);

  const restoreFocus = (): void => {
    if (origin.current instanceof HTMLElement && origin.current.isConnected) {
      origin.current.focus();
    } else {
      document.querySelector("main")?.focus();
    }
  };

  const cancelledBadge = <StatusBadge label={t("cashReceipts.cancelled")} tone="neutral" />;
  const rateText = (receipt: CashReceipt): string =>
    receipt.vat_rate === null
      ? t("cashReceipts.noRate")
      : formatPercentage(receipt.vat_rate.percentage);

  const columns: DataTableColumn<CashReceipt>[] = [
    {
      accessor: "date",
      title: t("cashReceipts.date"),
      sortable: true,
      cellsClassName: cells.wrap,
      render: (receipt) => (
        <Stack gap={4} align="flex-start">
          <DateText value={receipt.date} />
          {receipt.note === "" ? null : (
            <Text size="sm" hiddenFrom="md" lineClamp={NOTE_LINES}>
              {receipt.note}
            </Text>
          )}
          <Text size="sm" c="dimmed" hiddenFrom="md">
            {t(`payments.${receipt.method}`)}
          </Text>
          <Text size="sm" c="dimmed" hiddenFrom="md">
            {t("cashReceipts.vat")}: {rateText(receipt)}
          </Text>
          {receipt.cancelled_at === null ? null : (
            <Text component="div" hiddenFrom="md">
              {cancelledBadge}
            </Text>
          )}
        </Stack>
      ),
    },
    {
      accessor: "note",
      title: t("payments.note"),
      visibleMediaQuery: wideScreen,
      cellsClassName: cells.wrap,
      render: (receipt) => (
        <Text inherit lineClamp={NOTE_LINES}>
          {receipt.note}
        </Text>
      ),
    },
    {
      accessor: "method",
      title: t("payments.method"),
      visibleMediaQuery: wideScreen,
      render: (receipt) => t(`payments.${receipt.method}`),
    },
    {
      accessor: "vat_rate",
      title: t("cashReceipts.vatRate"),
      visibleMediaQuery: wideScreen,
      render: rateText,
    },
    {
      accessor: "cancelled_at",
      title: t("cashReceipts.status"),
      visibleMediaQuery: wideScreen,
      render: (receipt) => (receipt.cancelled_at === null ? null : cancelledBadge),
    },
    {
      accessor: "gross",
      title: t("payments.amount"),
      sortable: true,
      textAlign: "right",
      noWrap: true,
      render: (receipt) =>
        receipt.cancelled_at === null ? (
          <Amount cents={receipt.gross_cents} />
        ) : (
          <Text inherit td="line-through" c="dimmed">
            <Amount cents={receipt.gross_cents} />
          </Text>
        ),
    },
  ];

  return (
    <>
      <ListPage
        title={t("cashReceipts.title")}
        tabs={<RevenueTabs />}
        newLabel={t("cashReceipts.record")}
        onNew={() => {
          origin.current = document.activeElement;
          setRecording(true);
        }}
        searchLabel={t("cashReceipts.search")}
        emptyIcon={<IconCash size={ICON_SIZE} />}
        emptyTitle={t("cashReceipts.emptyTitle")}
        emptyText={t("cashReceipts.emptyText")}
        filters={
          <DocumentFilters
            list={list}
            withCustomer={false}
            otherActive={filters.status === "all" ? 0 : 1}
          >
            <NativeSelect
              label={t("cashReceipts.status")}
              data={CASH_RECEIPT_STATUSES.map((value) => ({
                value,
                label: t(value === "all" ? "list.all" : `cashReceipts.${value}Filter`),
              }))}
              value={filters.status}
              onChange={(event) => {
                list.setFilter("status", event.currentTarget.value);
              }}
            />
          </DocumentFilters>
        }
        summary={
          receipts.data === undefined ? null : (
            <Text fw={600}>
              {t("cashReceipts.sum", { amount: formatAmount(receipts.data.gross_cents) })}
            </Text>
          )
        }
        list={list}
        query={receipts}
        columns={columns}
        onRowClick={(receipt) => {
          origin.current = document.activeElement;
          setOpened(receipt);
        }}
      />
      {recording ? (
        <RecordDialog
          onClose={() => {
            setRecording(false);
            restoreFocus();
          }}
        />
      ) : null}
      {opened === null ? null : (
        <ReceiptDialog
          receipt={opened}
          onClose={() => {
            setOpened(null);
            restoreFocus();
          }}
        />
      )}
    </>
  );
};
