import { useQuery } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { DocumentCard } from "../documents/DocumentCard";
import { NEW_ID } from "../ui/recordState";
import { ORDER_LIST_KEY, orderNumber } from "./order";
import { OrderStatusBadge } from "./OrderStatusBadge";

const SHOWN = 5;

type Props = {
  customerId: number;
  archived: boolean;
};

export const CustomerOrders = ({ customerId, archived }: Props): JSX.Element => {
  const { t } = useTranslation();
  const orders = useQuery({
    queryKey: [...ORDER_LIST_KEY, "customer", customerId],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/orders", {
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
      rows: data.items.map((order) => ({
        id: order.id,
        to: `/orders/${String(order.id)}`,
        name: t("ordersPage.name", { number: orderNumber(order) }),
        date: order.date,
        badge: <OrderStatusBadge status={order.status} />,
        cents: order.gross_cents,
      })),
    }),
  });

  return (
    <DocumentCard
      title={t("ordersPage.title")}
      query={orders}
      emptyText={t("ordersPage.noneForCustomer")}
      all={{
        to: `/orders?customer_id=${String(customerId)}`,
        label: t("ordersPage.allOfCustomer", { count: orders.data?.total ?? 0 }),
      }}
      create={
        archived
          ? undefined
          : [
              {
                to: `/orders/${NEW_ID}?customer=${String(customerId)}`,
                label: t("ordersPage.newOrder"),
              },
            ]
      }
    />
  );
};
