import { api, ApiError } from "../api/client";
import type { Order } from "./order";

export const ORDER_STATE_ACTIONS = {
  cancel: {
    labelKey: "ordersPage.cancel",
    doneKey: "ordersPage.cancelledDone",
    confirm: {
      titleKey: "ordersPage.cancelTitle",
      messageKey: "ordersPage.cancelMessage",
      danger: true,
    },
  },
  close: {
    labelKey: "ordersPage.close",
    doneKey: "ordersPage.closedDone",
    confirm: {
      titleKey: "ordersPage.closeTitle",
      messageKey: "ordersPage.closeMessage",
      danger: false,
    },
  },
  reopen: { labelKey: "ordersPage.reopen", doneKey: "ordersPage.reopenedDone", confirm: null },
} as const;

export type OrderStateAction = keyof typeof ORDER_STATE_ACTIONS;

export const changeOrderState = async (id: number, action: OrderStateAction): Promise<Order> => {
  const { data, response } = await api.POST(`/api/v1/orders/{id}/${action}`, {
    params: { path: { id } },
  });
  if (data === undefined) {
    throw new ApiError(response.status, null);
  }
  return data;
};
