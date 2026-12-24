import { IconClipboardOff } from "@tabler/icons-react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { QueryState } from "../ui/QueryState";
import { RecordPage } from "../ui/RecordPage";
import { useVatRates } from "../vatRates/useVatRates";
import { NEW_ORDER, ORDERS_KEY, orderNumber } from "./order";
import type { Order } from "./order";
import { OrderForm } from "./OrderForm";

const ICON_SIZE = 28;

const loadOrder = async (id: number, signal: AbortSignal): Promise<Order> => {
  const { data, response } = await api.GET("/api/v1/orders/{id}", {
    params: { path: { id } },
    signal,
  });
  if (data === undefined) {
    throw new ApiError(response.status, null);
  }
  return data;
};

export const OrderPage = (): JSX.Element => {
  const { t } = useTranslation();
  const rates = useVatRates("all");

  return (
    <RecordPage
      listKey={ORDERS_KEY}
      listPath="/orders"
      listTitle={t("ordersPage.title")}
      newTitle={t("ordersPage.newOrder")}
      newRecord={NEW_ORDER}
      load={loadOrder}
      nameOf={(order) => t("ordersPage.name", { number: orderNumber(order) })}
      notFoundIcon={<IconClipboardOff size={ICON_SIZE} />}
      notFoundTitle={t("ordersPage.notFoundTitle")}
      notFoundText={t("ordersPage.notFoundText")}
      backLabel={t("ordersPage.backToList")}
    >
      {(order, query) => (
        <QueryState query={rates}>
          {(list) => <OrderForm order={order} query={query} rates={list.items} />}
        </QueryState>
      )}
    </RecordPage>
  );
};
