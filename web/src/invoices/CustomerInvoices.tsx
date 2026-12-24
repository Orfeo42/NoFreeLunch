import { useQuery } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { DocumentCard } from "../documents/DocumentCard";
import { NEW_ID } from "../ui/recordState";
import { INVOICE_LIST_KEY, invoiceNumber } from "./invoice";
import { InvoiceStatusBadge } from "./InvoiceStatusBadge";

const SHOWN = 5;

type Props = {
  customerId: number;
  archived: boolean;
};

export const CustomerInvoices = ({ customerId, archived }: Props): JSX.Element => {
  const { t } = useTranslation();
  const invoices = useQuery({
    queryKey: [...INVOICE_LIST_KEY, "customer", customerId],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/invoices", {
        params: {
          query: { customer_id: customerId, sort: "date", direction: "desc", page_size: SHOWN },
        },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    select: (data) => ({
      total: data.total,
      rows: data.items.map((invoice) => ({
        id: invoice.id,
        to: `/invoices/${String(invoice.id)}`,
        name:
          invoice.kind === "credit_note"
            ? t("creditNotes.listName", {
                number: invoiceNumber(invoice) ?? t("invoicesPage.draft"),
              })
            : (invoiceNumber(invoice) ?? t("invoicesPage.draft")),
        date: invoice.date,
        badge: <InvoiceStatusBadge status={invoice.status} />,
        cents: invoice.gross_cents,
      })),
    }),
  });

  return (
    <DocumentCard
      title={t("invoicesPage.title")}
      query={invoices}
      emptyText={t("invoicesPage.noneForCustomer")}
      all={{
        to: `/invoices?customer_id=${String(customerId)}`,
        label: t("invoicesPage.allOfCustomer", { count: invoices.data?.total ?? 0 }),
      }}
      create={
        archived
          ? undefined
          : [
              {
                to: `/invoices/${NEW_ID}?customer=${String(customerId)}`,
                label: t("invoicesPage.newInvoice"),
              },
              {
                to: `/invoices/${NEW_ID}?kind=credit_note&customer=${String(customerId)}`,
                label: t("creditNotes.newTitle"),
              },
            ]
      }
    />
  );
};
