import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { LinkTabs } from "../ui/LinkTabs";

export const RevenueTabs = (): JSX.Element => {
  const { t } = useTranslation();

  return (
    <LinkTabs
      label={t("invoicesPage.tabsLabel")}
      tabs={[
        { label: t("invoicesPage.title"), path: "/invoices" },
        { label: t("cashReceipts.title"), path: "/cash-receipts" },
      ]}
    />
  );
};
