import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { StatusBadge } from "../ui/StatusBadge";
import type { Order } from "./order";

export const OrderStatusBadge = ({ status }: Pick<Order, "status">): JSX.Element => {
  const { t } = useTranslation();

  return (
    <StatusBadge
      tone={status === "open" ? "success" : "neutral"}
      label={t(`ordersPage.${status}`)}
    />
  );
};
