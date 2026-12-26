import { Alert, Anchor, Stack, Text } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconAlertTriangle, IconFileOff } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router";
import { api, ApiError } from "../api/client";
import { useSessionDraft } from "../api/session";
import type { ManagedVatRate } from "../documents/documentLine";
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
import { loadCreditable } from "./loadCreditable";
import { loadInvoice } from "./loadInvoice";
import { IssuedInvoice } from "./IssuedInvoice";
import { OrphanCreditDraft } from "./OrphanCreditDraft";

const ICON_SIZE = 28;
const NOTHING_AVAILABLE: ReadonlyMap<number, string> = new Map();

type Props = {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
  rates: ManagedVatRate[];
  onUnsavedChange: (unsaved: boolean) => void;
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
            {(available) => (
              <InvoiceForm
                {...props}
                order={data}
                available={available}
                creditNote={false}
                credited={null}
                creditable={null}
              />
            )}
          </QueryState>
        )
      }
    </QueryState>
  );
};

const CreditDraft = ({ creditedId, ...props }: Props & { creditedId: number }): JSX.Element => {
  const { t } = useTranslation();
  const credited = useQuery({
    queryKey: recordKey(INVOICES_KEY, String(creditedId)),
    queryFn: ({ signal }) => loadInvoice(creditedId, signal),
    refetchOnMount: "always",
  });
  const creditable = useQuery({
    queryKey: [...INVOICES_KEY, "creditable", creditedId],
    queryFn: ({ signal }) => loadCreditable(creditedId, signal),
    refetchOnMount: "always",
  });
  const [entry, setEntry] = useState<{ nothingLeft: boolean } | null>(null);
  if (entry === null && credited.isFetchedAfterMount && creditable.isFetchedAfterMount) {
    setEntry({
      nothingLeft:
        props.invoice.id === 0 &&
        creditable.data?.lines.every((line) => line.proposal === null) === true,
    });
  }

  if (entry === null && !credited.isError && !creditable.isError) {
    return <Loading />;
  }

  return (
    <QueryState query={credited}>
      {(invoice) => {
        if (entry?.nothingLeft === true) {
          return (
            <>
              <PageHeader title={t("creditNotes.newTitle")} />
              <Stack gap="sm" align="flex-start">
                <Text role="status">{t("creditNotes.nothingLeft")}</Text>
                <Anchor component={Link} to={`/invoices/${String(invoice.id)}`}>
                  {t("invoicesPage.name", { number: invoiceNumber(invoice) })}
                </Anchor>
              </Stack>
            </>
          );
        }
        if (props.invoice.actions.includes("delete") && !props.invoice.actions.includes("edit")) {
          return <OrphanCreditDraft invoice={props.invoice} credited={invoice} />;
        }
        return (
          <QueryState query={creditable}>
            {(left) => (
              <InvoiceForm
                {...props}
                order={null}
                available={NOTHING_AVAILABLE}
                creditNote
                credited={invoice}
                creditable={left}
              />
            )}
          </QueryState>
        );
      }}
    </QueryState>
  );
};

const Draft = (props: Props): JSX.Element => {
  const [params] = useSearchParams();
  const creating = props.invoice.id === 0;
  const askedOrder = parseWholeNumber(params.get("order") ?? "") ?? 0;
  const askedCredit = parseWholeNumber(params.get("credit") ?? "") ?? 0;
  const orderId = creating ? askedOrder : (props.invoice.order_id ?? 0);
  const creditedId = creating ? askedCredit : (props.invoice.credited_invoice?.id ?? 0);
  const creditNote = creating
    ? params.get("kind") === "credit_note"
    : props.invoice.kind === "credit_note";

  if (orderId > 0) {
    return <OrderDraft {...props} orderId={orderId} />;
  }
  return creditedId > 0 ? (
    <CreditDraft {...props} creditedId={creditedId} />
  ) : (
    <InvoiceForm
      {...props}
      order={null}
      available={NOTHING_AVAILABLE}
      creditNote={creditNote}
      credited={null}
      creditable={null}
    />
  );
};

const InvoiceRecord = ({
  invoice,
  query,
  rates,
}: {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
  rates: UseQueryResult<{ items: ManagedVatRate[] }>;
}): JSX.Element => {
  const draft =
    invoice.id === 0 || invoice.actions.includes("edit") || invoice.actions.includes("delete");
  const [drafted] = useState(draft);
  const [unsaved, setUnsaved] = useState(false);
  const [dropped, setDropped] = useState(false);
  const { t } = useTranslation();
  useSessionDraft(
    drafted ? "draft" : `record:${String(invoice.id)}`,
    () => undefined,
    () => {
      setDropped(true);
    },
  );

  return draft || unsaved ? (
    <QueryState query={rates} fresh>
      {(list) => (
        <Draft invoice={invoice} query={query} rates={list.items} onUnsavedChange={setUnsaved} />
      )}
    </QueryState>
  ) : (
    <>
      {dropped ? (
        <Alert color="orange" role="alert" icon={<IconAlertTriangle aria-hidden />}>
          {t(
            invoice.kind === "credit_note"
              ? "creditNotes.noLongerDraft"
              : "invoicesPage.noLongerDraft",
          )}
        </Alert>
      ) : null}
      <IssuedInvoice invoice={invoice} query={query} focusActions={drafted} />
    </>
  );
};

export const InvoicePage = (): JSX.Element => {
  const { t } = useTranslation();
  const rates = useVatRates("all");
  const [params] = useSearchParams();
  const newCreditNote = params.has("credit") || params.get("kind") === "credit_note";
  const newTitle = newCreditNote ? t("creditNotes.newTitle") : t("invoicesPage.newDraft");

  return (
    <RecordPage
      listKey={INVOICES_KEY}
      listPath="/invoices"
      listTitle={t("invoicesPage.title")}
      newTitle={newTitle}
      newRecord={NEW_INVOICE}
      load={loadInvoice}
      nameOf={(invoice) => {
        const number = invoiceNumber(invoice);
        if (invoice.kind === "credit_note") {
          return number === null ? t("creditNotes.draftName") : t("creditNotes.name", { number });
        }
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
