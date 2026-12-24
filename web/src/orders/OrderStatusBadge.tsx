import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { StatusBadge } from "../ui/StatusBadge";
import type { StatusTone } from "../ui/StatusBadge";
import type { Order } from "./order";

const TONES: Record<Order["status"], StatusTone> = {
  open: "info",
  partly_invoiced: "warning",
  invoiced: "success",
  closed: "neutral",
  cancelled: "danger",
};

export const OrderStatusBadge = ({ status }: Pick<Order, "status">): JSX.Element => {
  const { t } = useTranslation();

  return <StatusBadge tone={TONES[status]} label={t(`ordersPage.${status}`)} />;
};
