import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { StatusBadge } from "../ui/StatusBadge";

export const InvoiceStatusBadge = (): JSX.Element => {
  const { t } = useTranslation();

  return <StatusBadge tone="neutral" label={t("invoicesPage.draft")} />;
};
