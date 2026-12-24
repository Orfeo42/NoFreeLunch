import { Anchor, Box, NavLink, Stack, Text } from "@mantine/core";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { TitledCard } from "../ui/TitledCard";

export type AttentionItem = {
  id: number;
  path: string;
  label: string;
  description: string;
  value?: ReactNode;
};

type Props = {
  title: string;
  summary?: string;
  items: AttentionItem[];
  total: number;
  listPath: string;
  allText: string;
};

export const AttentionList = ({
  title,
  summary,
  items,
  total,
  listPath,
  allText,
}: Props): JSX.Element => {
  const { t } = useTranslation();

  return (
    <TitledCard title={title}>
      {total === 0 ? (
        <Text c="dimmed">{t("home.nothing")}</Text>
      ) : (
        <Stack gap="xs">
          {summary === undefined ? null : <Text fw={600}>{summary}</Text>}
          <Box mx="calc(-1 * var(--mantine-spacing-xs))">
            {items.map((item) => (
              <NavLink
                key={item.id}
                component={Link}
                to={item.path}
                px="xs"
                py={4}
                label={item.label}
                description={item.description}
                rightSection={item.value}
              />
            ))}
          </Box>
          <Anchor component={Link} to={listPath} underline="always">
            {allText}
          </Anchor>
        </Stack>
      )}
    </TitledCard>
  );
};
