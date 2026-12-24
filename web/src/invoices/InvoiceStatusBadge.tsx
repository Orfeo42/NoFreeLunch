import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { StatusBadge } from "../ui/StatusBadge";
import type { StatusTone } from "../ui/StatusBadge";
import type { Invoice } from "./invoice";

const TONES: Record<Invoice["status"], StatusTone> = {
  draft: "neutral",
  issued: "success",
  cancelled: "danger",
};

export const InvoiceStatusBadge = ({ status }: Pick<Invoice, "status">): JSX.Element => {
  const { t } = useTranslation();

  return <StatusBadge tone={TONES[status]} label={t(`invoicesPage.${status}`)} />;
};
