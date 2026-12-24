import { Anchor, Stack, Text } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconFileOff } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router";
import { api, ApiError } from "../api/client";
import type { VatRate } from "../documents/documentLine";
import { loadOrder } from "../orders/loadOrder";
import { ORDERS_KEY, orderNumber } from "../orders/order";
import type { Order } from "../orders/order";
import { Loading } from "../ui/Loading";
import { PageHeader } from "../ui/PageHeader";
import { QueryState } from "../ui/QueryState";
import { RecordPage } from "../ui/RecordPage";
import { recordKey } from "../ui/recordState";
import { parseWholeNumber } from "../ui/wholeNumber";
import { useVatRates } from "../vatRates/useVatRates";
import { INVOICES_KEY, invoiceNumber, NEW_INVOICE } from "./invoice";
import type { Invoice } from "./invoice";
import { InvoiceForm } from "./InvoiceForm";
import { IssuedInvoice } from "./IssuedInvoice";

const ICON_SIZE = 28;
const NOTHING_AVAILABLE: ReadonlyMap<number, string> = new Map();

type Props = {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
  rates: VatRate[];
  onUnsavedChange: (unsaved: boolean) => void;
};

const loadInvoice = async (id: number, signal: AbortSignal): Promise<Invoice> => {
  const { data, response } = await api.GET("/api/v1/invoices/{id}", {
    params: { path: { id } },
    signal,
  });
  if (data === undefined) {
    throw new ApiError(response.status, null);
  }
  return data;
};

const blockedBy = (order: Order): "orderNotOpen" | "nothingLeft" | null => {
  if (order.actions.includes("invoice")) {
    return null;
  }
  return order.status === "cancelled" || order.status === "closed" ? "orderNotOpen" : "nothingLeft";
};

const OrderDraft = ({ orderId, ...props }: Props & { orderId: number }): JSX.Element => {
  const { t } = useTranslation();
  const order = useQuery({
    queryKey: recordKey(ORDERS_KEY, String(orderId)),
    queryFn: ({ signal }) => loadOrder(orderId, signal),
    refetchOnMount: "always",
  });
  const invoiceId = props.invoice.id === 0 ? undefined : props.invoice.id;
  const invoiceable = useQuery({
    queryKey: [...ORDERS_KEY, "invoiceable", orderId, invoiceId ?? null],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/orders/{id}/invoiceable-lines", {
        params: { path: { id: orderId }, query: { invoice_id: invoiceId } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return new Map(data.items.map((line) => [line.order_line_id, line.available_quantity]));
    },
    refetchOnMount: "always",
  });
  const [known, setKnown] = useState(invoiceable.data);
  if (invoiceable.data !== undefined && invoiceable.data !== known) {
    setKnown(invoiceable.data);
  }
  const [entry, setEntry] = useState<{ blocked: ReturnType<typeof blockedBy> } | null>(null);
  if (
    entry === null &&
    order.isFetchedAfterMount &&
    order.data !== undefined &&
    invoiceable.isFetchedAfterMount
  ) {
    setEntry({ blocked: props.invoice.id === 0 ? blockedBy(order.data) : null });
  }

  if (entry === null && !order.isError && !invoiceable.isError) {
    return <Loading />;
  }

  return (
    <QueryState query={order}>
      {(data) =>
        entry !== null && entry.blocked !== null ? (
          <>
            <PageHeader title={t("invoicesPage.newDraft")} />
            <Stack gap="sm" align="flex-start">
              <Text role="status">{t(`invoicesPage.${entry.blocked}`)}</Text>
              <Anchor component={Link} to={`/orders/${String(data.id)}`}>
                {t("ordersPage.name", { number: orderNumber(data) })}
              </Anchor>
            </Stack>
          </>
        ) : (
          <QueryState query={invoiceable} fallback={known}>
            {(available) => <InvoiceForm {...props} order={data} available={available} />}
          </QueryState>
        )
      }
    </QueryState>
  );
};

const Draft = (props: Props): JSX.Element => {
  const [params] = useSearchParams();
  const asked = parseWholeNumber(params.get("order") ?? "") ?? 0;
  const orderId = props.invoice.id === 0 ? asked : (props.invoice.order_id ?? 0);

  return orderId > 0 ? (
    <OrderDraft {...props} orderId={orderId} />
  ) : (
    <InvoiceForm {...props} order={null} available={NOTHING_AVAILABLE} />
  );
};

const InvoiceRecord = ({
  invoice,
  query,
  rates,
}: {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
  rates: UseQueryResult<{ items: VatRate[] }>;
}): JSX.Element => {
  const [drafted] = useState(invoice.status === "draft");
  const [unsaved, setUnsaved] = useState(false);

  return invoice.status === "draft" || unsaved ? (
    <QueryState query={rates}>
      {(list) => (
        <Draft invoice={invoice} query={query} rates={list.items} onUnsavedChange={setUnsaved} />
      )}
    </QueryState>
  ) : (
    <IssuedInvoice invoice={invoice} query={query} focusActions={drafted} />
  );
};

export const InvoicePage = (): JSX.Element => {
  const { t } = useTranslation();
  const rates = useVatRates("all");

  return (
    <RecordPage
      listKey={INVOICES_KEY}
      listPath="/invoices"
      listTitle={t("invoicesPage.title")}
      newTitle={t("invoicesPage.newDraft")}
      newRecord={NEW_INVOICE}
      load={loadInvoice}
      nameOf={(invoice) => {
        const number = invoiceNumber(invoice);
        return number === null ? t("invoicesPage.draftName") : t("invoicesPage.name", { number });
      }}
      notFoundIcon={<IconFileOff size={ICON_SIZE} />}
      notFoundTitle={t("invoicesPage.notFoundTitle")}
      notFoundText={t("invoicesPage.notFoundText")}
      backLabel={t("invoicesPage.backToList")}
    >
      {(invoice, query) => <InvoiceRecord invoice={invoice} query={query} rates={rates} />}
    </RecordPage>
  );
};
