import { AppShell, Burger, Group, NavLink, Title, VisuallyHidden } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { useCallback, useEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation } from "react-router";
import { APP_NAME } from "../appName";
import { AnnounceContext } from "../ui/announce";
import { CREATED_STATE } from "../ui/recordState";
import { ColorSchemeControl } from "./ColorSchemeControl";
import { SECTIONS } from "./sections";
import classes from "./Shell.module.css";
import { VersionLine } from "./VersionLine";

const HEADER_HEIGHT = 56;
const NAVBAR_WIDTH = 260;
const ICON_SIZE = 20;
const MAIN_ID = "main-content";

export const Shell = (): JSX.Element => {
  const { t } = useTranslation();
  const location = useLocation();
  const [opened, { toggle, close }] = useDisclosure(false);
  const main = useRef<HTMLElement>(null);
  const focusedPath = useRef(location.pathname);
  const [announcement, setAnnouncement] = useState({ count: 0, message: "" });
  const announce = useCallback((message: string): void => {
    setAnnouncement(({ count }) => ({ count: count + 1, message }));
  }, []);

  useEffect(() => {
    close();
  }, [location.key, close]);

  useEffect(() => {
    if (opened || focusedPath.current === location.pathname) {
      return;
    }
    focusedPath.current = location.pathname;
    if (location.state !== CREATED_STATE) {
      main.current?.focus({ preventScroll: true });
    }
  }, [opened, location.pathname, location.state]);

  return (
    <>
      <a className={classes.skipLink} href={`#${MAIN_ID}`} data-covered={opened || undefined}>
        {t("shell.skipToContent")}
      </a>
      <AppShell
        header={{ height: HEADER_HEIGHT }}
        navbar={{ width: NAVBAR_WIDTH, breakpoint: "sm", collapsed: { mobile: !opened } }}
        padding="lg"
      >
        <AppShell.Header>
          <Group h="100%" px="md" gap="sm">
            <Burger
              opened={opened}
              onClick={toggle}
              hiddenFrom="sm"
              aria-label={t("shell.toggleNavigation")}
              aria-expanded={opened}
            />
            <Title order={1} size="h3">
              {APP_NAME}
            </Title>
          </Group>
        </AppShell.Header>
        <AppShell.Navbar
          p="sm"
          aria-label={t("shell.navigation")}
          className={classes.navbar}
          data-closed={!opened || undefined}
        >
          <AppShell.Section grow>
            {SECTIONS.map((section) => {
              const exact = location.pathname === section.path;
              const within =
                location.pathname.startsWith(`${section.path}/`) ||
                location.pathname === section.alsoAt;
              return (
                <NavLink
                  key={section.key}
                  component={Link}
                  to={section.path}
                  label={t(`sections.${section.key}`)}
                  leftSection={<section.icon size={ICON_SIZE} aria-hidden />}
                  active={exact || within}
                  aria-current={exact ? "page" : within || undefined}
                  onClick={close}
                />
              );
            })}
          </AppShell.Section>
          <AppShell.Section>
            <ColorSchemeControl />
            <VersionLine />
          </AppShell.Section>
        </AppShell.Navbar>
        <AppShell.Main
          ref={main}
          id={MAIN_ID}
          tabIndex={-1}
          className={classes.main}
          data-covered={opened || undefined}
        >
          <AnnounceContext value={announce}>
            <Outlet />
          </AnnounceContext>
          <VisuallyHidden aria-live="polite">
            <span key={announcement.count}>{announcement.message}</span>
          </VisuallyHidden>
        </AppShell.Main>
      </AppShell>
    </>
  );
};
