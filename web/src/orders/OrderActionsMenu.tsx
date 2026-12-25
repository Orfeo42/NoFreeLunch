import { Menu } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { NEW_ID, recordKey } from "../ui/recordState";
import { RowActionsMenu } from "../ui/RowActionsMenu";
import { RowMenuState } from "../ui/RowMenuState";
import { loadOrder } from "./loadOrder";
import { ORDER_LIST_KEY, orderNumber, ORDERS_KEY } from "./order";
import type { OrderSummary } from "./order";
import { ORDER_STATE_ACTIONS } from "./orderActions";
import type { OrderStateAction } from "./orderActions";

const DANGER = "var(--mantine-color-error)";
const MENU_ORDER = ["close", "cancel", "reopen"] as const;

type Props = {
  order: OrderSummary;
  busyId: number | null;
  onAction: (id: number, action: OrderStateAction) => void;
};

const OrderMenuItems = ({ order: { id }, busyId, onAction }: Props): JSX.Element => {
  const { t } = useTranslation();
  const query = useQuery({
    queryKey: recordKey(ORDERS_KEY, String(id)),
    queryFn: ({ signal }) => loadOrder(id, signal),
    refetchOnMount: "always",
  });

  return (
    <RowMenuState query={query} goneText={t("ordersPage.gone")}>
      {({ actions }) => {
        const changes = MENU_ORDER.filter((action) => actions.includes(action));
        return (
          <>
            <Menu.Item component={Link} to={`/orders/${String(id)}`}>
              {t(actions.includes("edit") ? "common.edit" : "common.open")}
            </Menu.Item>
            {actions.includes("invoice") ? (
              <Menu.Item component={Link} to={`/invoices/${NEW_ID}?order=${String(id)}`}>
                {t("ordersPage.createInvoice")}
              </Menu.Item>
            ) : null}
            {changes.length === 0 ? null : <Menu.Divider />}
            {changes.map((action) => (
              <Menu.Item
                key={action}
                disabled={busyId !== null}
                c={ORDER_STATE_ACTIONS[action].confirm?.danger === true ? DANGER : undefined}
                onClick={() => {
                  onAction(id, action);
                }}
              >
                {t(ORDER_STATE_ACTIONS[action].labelKey)}
              </Menu.Item>
            ))}
          </>
        );
      }}
    </RowMenuState>
  );
};

export const OrderActionsMenu = ({ order, busyId, onAction }: Props): JSX.Element => {
  const { t } = useTranslation();

  return (
    <RowActionsMenu
      id={order.id}
      label={t("ordersPage.rowActions", { number: orderNumber(order) })}
      listKey={ORDER_LIST_KEY}
      recordQueryKey={recordKey(ORDERS_KEY, String(order.id))}
      shown={{ status: order.status }}
      busy={busyId === order.id}
    >
      <OrderMenuItems order={order} busyId={busyId} onAction={onAction} />
    </RowActionsMenu>
  );
};
