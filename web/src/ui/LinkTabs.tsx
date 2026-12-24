import { Group } from "@mantine/core";
import type { JSX } from "react";
import { NavLink } from "react-router";
import classes from "./LinkTabs.module.css";

type Props = {
  label: string;
  tabs: readonly { label: string; path: string }[];
};

export const LinkTabs = ({ label, tabs }: Props): JSX.Element => (
  <Group component="nav" gap={0} mb="lg" aria-label={label} className={classes.tabs}>
    {tabs.map((tab) => (
      <NavLink key={tab.path} to={tab.path} end className={classes.tab}>
        {tab.label}
      </NavLink>
    ))}
  </Group>
);
