import { SimpleGrid } from "@mantine/core";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { invoiceNumber } from "../invoices/invoice";
import { orderNumber } from "../orders/order";
import { OrderStatusBadge } from "../orders/OrderStatusBadge";
import { Amount } from "../ui/Amount";
import { formatAmount, formatDate, formatStockQuantity } from "../ui/format";
import { AttentionList } from "./AttentionList";
import type { Overview } from "./overview";

type Props = {
  overview: Overview;
};

export const AttentionLists = ({ overview }: Props): JSX.Element => {
  const { t } = useTranslation();
  const { overdue, to_invoice: toInvoice, below_minimum: belowMinimum } = overview;

  return (
    <SimpleGrid cols={{ base: 1, md: 3 }} spacing="sm">
      <AttentionList
        title={t("home.overdue")}
        summary={t("home.overdueTotal", { amount: formatAmount(overdue.owed_cents) })}
        total={overdue.total}
        listPath="/invoices?payment_status=overdue&sort=due_date&direction=asc"
        allText={t("home.overdueAll", { total: overdue.total })}
        items={overdue.items.map((invoice) => ({
          id: invoice.id,
          path: `/invoices/${String(invoice.id)}`,
          label: invoice.customer_name,
          description: [
            t("invoicesPage.name", { number: invoiceNumber(invoice) }),
            ...(invoice.due_date === null
              ? []
              : [t("home.dueOn", { date: formatDate(invoice.due_date) })]),
          ].join(" · "),
          value: <Amount cents={invoice.owed_cents} />,
        }))}
      />
      <AttentionList
        title={t("home.toInvoice")}
        total={toInvoice.total}
        listPath="/orders?status=to_invoice&sort=date&direction=asc"
        allText={t("home.toInvoiceAll", { total: toInvoice.total })}
        items={toInvoice.items.map((order) => ({
          id: order.id,
          path: `/orders/${String(order.id)}`,
          label: order.customer_name,
          description: t("home.orderOf", {
            number: orderNumber(order),
            date: formatDate(order.date),
          }),
          value:
            order.status === "partly_invoiced" ? (
              <OrderStatusBadge status={order.status} />
            ) : undefined,
        }))}
      />
      <AttentionList
        title={t("home.belowMinimum")}
        total={belowMinimum.total}
        listPath="/stock?below_minimum=true&sort=on_hand"
        allText={t("home.belowMinimumAll", { total: belowMinimum.total })}
        items={belowMinimum.items.map((level) => ({
          id: level.id,
          path: `/products/${String(level.id)}`,
          label: level.name,
          description: t("home.stockOf", {
            onHand: formatStockQuantity(level.on_hand, level.unit),
            minimum: formatStockQuantity(level.minimum_quantity ?? "", level.unit),
          }),
        }))}
      />
    </SimpleGrid>
  );
};
