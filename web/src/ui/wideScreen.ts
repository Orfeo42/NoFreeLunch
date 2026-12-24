import type { MantineTheme } from "@mantine/core";

export const wideScreen = (theme: MantineTheme): string => `(min-width: ${theme.breakpoints.md})`;
