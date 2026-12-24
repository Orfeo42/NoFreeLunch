import { Group } from "@mantine/core";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { NavLink, Outlet } from "react-router";
import type { italian } from "../i18n/it";
import { PageHeader } from "../ui/PageHeader";
import classes from "./SettingsLayout.module.css";

type Tab = {
  key: keyof typeof italian.settingsPage.tabs;
  path: string;
};

const TABS: readonly Tab[] = [
  { key: "general", path: "/settings" },
  { key: "company", path: "/settings/company" },
  { key: "vatRates", path: "/settings/vat-rates" },
];

export const SettingsLayout = (): JSX.Element => {
  const { t } = useTranslation();

  return (
    <>
      <PageHeader title={t("settingsPage.title")} />
      <Group
        component="nav"
        gap={0}
        mb="lg"
        aria-label={t("settingsPage.tabsLabel")}
        className={classes.tabs}
      >
        {TABS.map((tab) => (
          <NavLink key={tab.key} to={tab.path} end className={classes.tab}>
            {t(`settingsPage.tabs.${tab.key}`)}
          </NavLink>
        ))}
      </Group>
      <Outlet />
    </>
  );
};
