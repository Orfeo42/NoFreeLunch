import { Alert, Anchor, Button, Group, Stack, Text } from "@mantine/core";
import { useQueryClient } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconBan } from "@tabler/icons-react";
import { use, useEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { DocumentRows } from "../documents/DocumentCard";
import { DocumentView } from "../documents/DocumentView";
import classes from "../documents/DocumentView.module.css";
import { useRefreshDocuments } from "../documents/useRefreshDocuments";
import { i18n } from "../i18n/i18n";
import { orderNumber } from "../orders/order";
import { AnnounceContext } from "../ui/announce";
import { countries } from "../ui/countries";
import { DateText } from "../ui/DateText";
import { formatDate } from "../ui/format";
import { PageHeader } from "../ui/PageHeader";
import { NEW_ID, recordKey } from "../ui/recordState";
import { TitledCard } from "../ui/TitledCard";
import { businessDay } from "../ui/today";
import { CancelDialog } from "./CancelDialog";
import { INVOICES_KEY, invoiceNumber } from "./invoice";
import type { Invoice } from "./invoice";
import { InvoiceStatusBadge } from "./InvoiceStatusBadge";
import { Payments } from "./Payments";

const BLOCKED_TEXTS = {
  payments: "payments.reverseFirst",
  credits: "creditNotes.reverseFirst",
  credit_notes: "creditNotes.blocksCancel",
  credit_used: "creditNotes.usedFirst",
} as const satisfies Record<NonNullable<Invoice["cancel_block"]>, string>;

type Props = {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
  focusActions: boolean;
};

export const IssuedInvoice = ({ invoice, query, focusActions }: Props): JSX.Element => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const refresh = useRefreshDocuments();
  const announce = use(AnnounceContext);
  const [cancelling, setCancelling] = useState(false);
  const actions = useRef<HTMLDivElement>(null);
  const number = invoiceNumber(invoice) ?? "";
  const creditNote = invoice.kind === "credit_note";
  const origin = invoice.credited_invoice;
  const issued = invoice.status === "issued";
  const cancellable = issued && invoice.cancel_block === null;
  const blocked = invoice.cancel_block === null ? null : t(BLOCKED_TEXTS[invoice.cancel_block]);
  const state = `${invoice.status} ${String(cancellable)}`;
  const shownState = useRef(focusActions ? null : state);

  useEffect(() => {
    if (shownState.current === state) {
      return;
    }
    shownState.current = state;
    if (document.activeElement === document.body) {
      (actions.current?.querySelector<HTMLElement>("button") ?? actions.current)?.focus({
        preventScroll: true,
      });
    }
  }, [state]);

  const addressLines = (address: NonNullable<Invoice["customer"]>["address"]): string =>
    [
      address.street,
      [address.postal_code, address.city, address.province].filter(Boolean).join(" "),
      countries(i18n.resolvedLanguage ?? "it").find((country) => country.value === address.country)
        ?.label ?? address.country,
    ]
      .filter(Boolean)
      .join("\n");

  const buyer = invoice.customer;
  const seller = invoice.company;
  const buyerAddress = buyer === null ? "" : addressLines(buyer.address);
  const buyerDetails =
    buyer === null
      ? []
      : [
          { label: t("customersPage.vatNumber"), value: buyer.vat_number },
          { label: t("customersPage.taxCode"), value: buyer.tax_code },
          {
            label: t("customersPage.address"),
            value: buyerAddress === "" ? "" : <span className={classes.text}>{buyerAddress}</span>,
          },
        ].filter((detail) => detail.value !== "");
  const sellerDetails =
    seller === null
      ? []
      : [
          { label: t("companyPage.name"), value: seller.name },
          { label: t("companyPage.vatNumber"), value: seller.vat_number },
          { label: t("companyPage.taxCode"), value: seller.tax_code },
          { label: t("companyPage.address"), value: addressLines(seller.address) },
          { label: t("companyPage.email"), value: seller.email },
          { label: t("companyPage.certifiedEmail"), value: seller.certified_email },
          { label: t("companyPage.phone"), value: seller.phone },
          { label: t("companyPage.website"), value: seller.website },
          { label: t("companyPage.bankName"), value: seller.bank_name },
          { label: t("companyPage.iban"), value: seller.iban },
        ].filter((detail) => detail.value !== "");

  return (
    <>
      <PageHeader title={t(creditNote ? "creditNotes.name" : "invoicesPage.name", { number })} />
      <Stack gap="lg">
        <Group ref={actions} gap="sm" tabIndex={-1}>
          <InvoiceStatusBadge status={invoice.status} />
          {invoice.imported ? <Text size="sm">{t("invoicesPage.imported")}</Text> : null}
          {cancellable ? (
            <Button
              variant="default"
              onClick={() => {
                setCancelling(true);
              }}
            >
              {t(creditNote ? "creditNotes.cancelAction" : "cancelInvoice.action")}
            </Button>
          ) : null}
          {invoice.can_credit ? (
            <Button
              component={Link}
              to={`/invoices/${NEW_ID}?credit=${String(invoice.id)}`}
              variant="default"
            >
              {t("creditNotes.create")}
            </Button>
          ) : null}
          {blocked === null ? null : (
            <Text size="sm" c="dimmed">
              {blocked}
            </Text>
          )}
        </Group>
        {invoice.cancelled_at === null ? null : (
          <Alert
            color="red"
            icon={<IconBan aria-hidden />}
            title={t(creditNote ? "creditNotes.notice" : "cancelInvoice.notice", {
              day: formatDate(businessDay(new Date(invoice.cancelled_at))),
            })}
          >
            <Text size="sm" className={classes.text}>
              {t("cancelInvoice.noticeReason", { reason: invoice.cancel_reason })}
            </Text>
          </Alert>
        )}
        {issued || invoice.payments.length > 0 || invoice.credit_uses.length > 0 ? (
          <Payments invoice={invoice} query={query} />
        ) : null}
        {invoice.credit_notes.length === 0 ? null : (
          <TitledCard title={t("creditNotes.title")}>
            <DocumentRows
              rows={invoice.credit_notes.map((note) => ({
                id: note.id,
                to: `/invoices/${String(note.id)}`,
                name: invoiceNumber(note) ?? t("invoicesPage.draft"),
                date: note.date,
                badge: <InvoiceStatusBadge status={note.status} />,
                cents: note.gross_cents,
              }))}
            />
          </TitledCard>
        )}
        <DocumentView
          details={[
            { label: t("invoicesPage.customer"), value: invoice.customer_name },
            ...buyerDetails,
            { label: t("invoicesPage.date"), value: <DateText value={invoice.date} /> },
            ...(creditNote || invoice.due_date === null
              ? []
              : [
                  {
                    label: t("invoicesPage.dueDate"),
                    value: <DateText value={invoice.due_date} />,
                  },
                ]),
            ...(origin === null
              ? []
              : [
                  {
                    label: t("creditNotes.invoice"),
                    value: (
                      <Anchor component={Link} to={`/invoices/${String(origin.id)}`}>
                        {t("invoicesPage.name", { number: invoiceNumber(origin) })}
                      </Anchor>
                    ),
                  },
                ]),
            ...(invoice.order_number === null || invoice.order_year === null
              ? []
              : [
                  {
                    label: t("invoicesPage.order"),
                    value:
                      invoice.order_id === null ? (
                        orderNumber({ number: invoice.order_number, year: invoice.order_year })
                      ) : (
                        <Anchor component={Link} to={`/orders/${String(invoice.order_id)}`}>
                          {orderNumber({ number: invoice.order_number, year: invoice.order_year })}
                        </Anchor>
                      ),
                  },
                ]),
          ]}
          lines={invoice.lines}
          lineNotes={
            new Map(
              invoice.lines
                .filter((line) => line.returned)
                .map((line) => [line.id, t("creditNotes.returned")]),
            )
          }
          totals={invoice.totals}
          grossCents={Math.abs(invoice.gross_cents)}
          notes={invoice.notes}
        />
        {sellerDetails.length === 0 ? null : (
          <TitledCard title={t("invoicesPage.issuer")}>
            <dl className={classes.details}>
              {sellerDetails.map((detail) => (
                <div key={detail.label}>
                  <dt>{detail.label}</dt>
                  <dd className={classes.text}>{detail.value}</dd>
                </div>
              ))}
            </dl>
          </TitledCard>
        )}
      </Stack>
      {cancelling ? (
        <CancelDialog
          invoice={invoice}
          query={query}
          onClose={() => {
            setCancelling(false);
            (actions.current?.querySelector<HTMLElement>("button") ?? actions.current)?.focus();
          }}
          onCancelled={async (cancelled) => {
            setCancelling(false);
            await queryClient.cancelQueries({
              queryKey: recordKey(INVOICES_KEY, String(cancelled.id)),
            });
            queryClient.setQueryData(recordKey(INVOICES_KEY, String(cancelled.id)), cancelled);
            refresh();
            announce(t(creditNote ? "creditNotes.cancelDone" : "cancelInvoice.done", { number }));
          }}
        />
      ) : null}
    </>
  );
};
