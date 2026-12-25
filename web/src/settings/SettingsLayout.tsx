import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Outlet } from "react-router";
import type { italian } from "../i18n/it";
import { LinkTabs } from "../ui/LinkTabs";
import { PageHeader } from "../ui/PageHeader";

type Tab = {
  key: keyof typeof italian.settingsPage.tabs;
  path: string;
};

const TABS: readonly Tab[] = [
  { key: "general", path: "/settings" },
  { key: "company", path: "/settings/company" },
  { key: "vatRates", path: "/settings/vat-rates" },
  { key: "paymentTerms", path: "/settings/payment-terms" },
  { key: "numberings", path: "/settings/numberings" },
];

export const SettingsLayout = (): JSX.Element => {
  const { t } = useTranslation();

  return (
    <>
      <PageHeader title={t("settingsPage.title")} />
      <LinkTabs
        label={t("settingsPage.tabsLabel")}
        tabs={TABS.map((tab) => ({ label: t(`settingsPage.tabs.${tab.key}`), path: tab.path }))}
      />
      <Outlet />
    </>
  );
};
