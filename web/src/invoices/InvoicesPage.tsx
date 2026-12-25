import { Anchor, Button, Group, Stack, Text } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { IconFileInvoice, IconPlus } from "@tabler/icons-react";
import clsx from "clsx";
import type { DataTableColumn } from "mantine-datatable";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api, ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import { DOCUMENT_FILTERS } from "../documents/filterRules";
import { orderNumber } from "../orders/order";
import { Amount } from "../ui/Amount";
import classes from "../ui/cells.module.css";
import { DateText } from "../ui/DateText";
import { formatAmount } from "../ui/format";
import { ListPage } from "../ui/ListPage";
import { NEW_ID } from "../ui/recordState";
import { LIST_PAGE_SIZE, useListParams } from "../ui/useListParams";
import { useRowDialog } from "../ui/useRowDialog";
import { wideScreen } from "../ui/wideScreen";
import {
  INVOICE_KINDS,
  INVOICE_LIST_KEY,
  INVOICE_STATUSES,
  invoiceNumber,
  PAYMENT_STATUSES,
} from "./invoice";
import type { InvoiceSummary } from "./invoice";
import { InvoiceActionsMenu } from "./InvoiceActionsMenu";
import { InvoiceFilters } from "./InvoiceFilters";
import { InvoiceRowDialog } from "./InvoiceRowDialog";
import type { InvoiceRowAction } from "./InvoiceRowDialog";
import phone from "./InvoicesPage.module.css";
import { InvoiceStatusBadge } from "./InvoiceStatusBadge";
import { PaymentStatusBadge } from "./PaymentStatusBadge";
import { RevenueTabs } from "./RevenueTabs";

const ICON_SIZE = 28;
const BUTTON_ICON_SIZE = 16;

export const InvoicesPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("invoicesPage.title")} · ${APP_NAME}`);
  const list = useListParams({
    sorts: ["date", "number", "due_date", "customer", "gross"],
    direction: "desc",
    filters: {
      ...DOCUMENT_FILTERS,
      kind: INVOICE_KINDS,
      status: INVOICE_STATUSES,
      payment_status: PAYMENT_STATUSES,
    },
  });
  const { search, sort, direction, page, filters } = list;
  const invoices = useQuery({
    queryKey: [...INVOICE_LIST_KEY, { search, sort, direction, page, ...filters }],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/invoices", {
        params: {
          query: {
            search: search === "" ? undefined : search,
            kind: filters.kind === "all" ? undefined : filters.kind,
            status: filters.status === "all" ? undefined : filters.status,
            payment_status: filters.payment_status === "all" ? undefined : filters.payment_status,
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

  const dialog = useRowDialog<InvoiceRowAction>();

  const orderLink = (
    invoice: InvoiceSummary,
    label: (number: string) => string,
  ): JSX.Element | null =>
    invoice.order_id === null ||
    invoice.order_number === null ||
    invoice.order_year === null ? null : (
      <Anchor
        component={Link}
        to={`/orders/${String(invoice.order_id)}`}
        inherit
        onClick={(event) => {
          event.stopPropagation();
        }}
      >
        {label(orderNumber({ number: invoice.order_number, year: invoice.order_year }))}
      </Anchor>
    );

  const columns: DataTableColumn<InvoiceSummary>[] = [
    {
      accessor: "number",
      title: t("invoicesPage.number"),
      sortable: true,
      noWrap: true,
      render: (invoice) => invoiceNumber(invoice) ?? t("invoicesPage.draft"),
    },
    {
      accessor: "customer",
      title: t("invoicesPage.customer"),
      sortable: true,
      cellsClassName: classes.wrap,
      render: (invoice) => (
        <Stack gap={4} align="flex-start">
          <Text inherit>{invoice.customer_name}</Text>
          {invoice.kind === "credit_note" ? (
            <Text size="sm" fw={700}>
              {t("creditNotes.mark")}
            </Text>
          ) : null}
          <Text size="sm" c="dimmed" hiddenFrom="md">
            <DateText value={invoice.date} />
          </Text>
          {invoice.kind === "credit_note" || invoice.due_date === null ? null : (
            <Text size="sm" c="dimmed" hiddenFrom="md">
              {t("invoicesPage.dueDate")}: <DateText value={invoice.due_date} />
            </Text>
          )}
          <Text size="sm" hiddenFrom="md">
            {orderLink(invoice, (number) => t("ordersPage.name", { number }))}
          </Text>
          {invoice.status === "draft" ? null : (
            <Text component="div" className={clsx(phone.badge, classes.phoneBadge)} hiddenFrom="md">
              {invoice.payment_status === null ? (
                <InvoiceStatusBadge status={invoice.status} />
              ) : (
                <PaymentStatusBadge status={invoice.payment_status} kind={invoice.kind} />
              )}
            </Text>
          )}
        </Stack>
      ),
    },
    {
      accessor: "order",
      title: t("invoicesPage.order"),
      visibleMediaQuery: wideScreen,
      noWrap: true,
      render: (invoice) => orderLink(invoice, (number) => number),
    },
    {
      accessor: "date",
      title: t("invoicesPage.date"),
      sortable: true,
      visibleMediaQuery: wideScreen,
      render: (invoice) => <DateText value={invoice.date} />,
    },
    {
      accessor: "due_date",
      title: t("invoicesPage.dueDate"),
      sortable: true,
      visibleMediaQuery: wideScreen,
      render: (invoice) =>
        invoice.kind === "credit_note" || invoice.due_date === null ? null : (
          <DateText value={invoice.due_date} />
        ),
    },
    {
      accessor: "status",
      title: t("invoicesPage.status"),
      visibleMediaQuery: wideScreen,
      render: (invoice) => <InvoiceStatusBadge status={invoice.status} />,
    },
    {
      accessor: "payment_status",
      title: t("payments.status"),
      visibleMediaQuery: wideScreen,
      render: (invoice) =>
        invoice.payment_status === null ? null : (
          <PaymentStatusBadge status={invoice.payment_status} kind={invoice.kind} />
        ),
    },
    {
      accessor: "gross",
      title: t("invoicesPage.total"),
      sortable: true,
      textAlign: "right",
      noWrap: true,
      render: (invoice) => <Amount cents={invoice.gross_cents} />,
    },
    {
      accessor: "owed_cents",
      title: t("payments.owed"),
      textAlign: "right",
      noWrap: true,
      visibleMediaQuery: wideScreen,
      render: (invoice) =>
        invoice.payment_status === null ? null : <Amount cents={invoice.owed_cents} />,
    },
  ];

  return (
    <>
      <ListPage
        title={t("invoicesPage.title")}
        tabs={<RevenueTabs />}
        newLabel={t("invoicesPage.newInvoice")}
        newPath={`/invoices/${NEW_ID}`}
        secondaryAction={
          <Button
            component={Link}
            to={`/invoices/${NEW_ID}?kind=credit_note`}
            variant="default"
            leftSection={<IconPlus size={BUTTON_ICON_SIZE} aria-hidden />}
          >
            {t("creditNotes.newTitle")}
          </Button>
        }
        searchLabel={t("invoicesPage.search")}
        emptyIcon={<IconFileInvoice size={ICON_SIZE} />}
        emptyTitle={t("invoicesPage.emptyTitle")}
        emptyText={t("invoicesPage.emptyText")}
        filters={<InvoiceFilters list={list} />}
        summary={
          invoices.data === undefined ? null : (
            <Group gap="lg">
              <Text fw={600}>
                {t("invoicesPage.billed", { amount: formatAmount(invoices.data.gross_cents) })}
              </Text>
              {invoices.data.owed_cents > 0 ? (
                <Text fw={600}>
                  {t("invoicesPage.toCollect", { amount: formatAmount(invoices.data.owed_cents) })}
                </Text>
              ) : null}
            </Group>
          )
        }
        list={list}
        query={invoices}
        columns={columns}
        rowHref={(invoice) => `/invoices/${String(invoice.id)}`}
        rowActions={(invoice) => <InvoiceActionsMenu invoice={invoice} onAction={dialog.open} />}
      />
      {dialog.opened === null ? null : (
        <InvoiceRowDialog
          id={dialog.opened.id}
          action={dialog.opened.action}
          onClose={dialog.close}
        />
      )}
    </>
  );
};
