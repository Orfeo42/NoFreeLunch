import { useQuery } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { DocumentCard } from "../documents/DocumentCard";
import { INVOICE_LIST_KEY, invoiceNumber } from "./invoice";
import { InvoiceStatusBadge } from "./InvoiceStatusBadge";

const SHOWN = 100;

type Props = {
  orderId: number;
};

export const OrderInvoices = ({ orderId }: Props): JSX.Element => {
  const { t } = useTranslation();
  const invoices = useQuery({
    queryKey: [...INVOICE_LIST_KEY, "order", orderId],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/invoices", {
        params: { query: { order_id: orderId, sort: "date", direction: "desc", page_size: SHOWN } },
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
        name: invoiceNumber(invoice) ?? t("invoicesPage.draft"),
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
      emptyText={t("invoicesPage.noneForOrder")}
    />
  );
};
