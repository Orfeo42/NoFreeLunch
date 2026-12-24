import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { StatusBadge } from "../ui/StatusBadge";
import type { StatusTone } from "../ui/StatusBadge";
import type { Invoice } from "./invoice";

type PaymentStatus = NonNullable<Invoice["payment_status"]>;

const TONES: Record<PaymentStatus, StatusTone> = {
  unpaid: "neutral",
  partly_paid: "warning",
  paid: "success",
  overdue: "danger",
  credit_left: "info",
};

type Props = {
  status: PaymentStatus;
  kind: Invoice["kind"];
};

export const PaymentStatusBadge = ({ status, kind }: Props): JSX.Element => {
  const { t } = useTranslation();
  const label =
    kind === "credit_note" && status === "paid" ? t("creditNotes.used") : t(`payments.${status}`);

  return <StatusBadge tone={TONES[status]} label={label} />;
};
