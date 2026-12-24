import { Anchor, Button, Group, Stack, Text } from "@mantine/core";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconPlus } from "@tabler/icons-react";
import type { JSX, ReactNode } from "react";
import { Link } from "react-router";
import { Amount } from "../ui/Amount";
import { DateText } from "../ui/DateText";
import { QueryState } from "../ui/QueryState";
import { TitledCard } from "../ui/TitledCard";
import classes from "./DocumentCard.module.css";

const ICON_SIZE = 18;

type CardRow = {
  id: number;
  to: string;
  name: string;
  date: string;
  badge: ReactNode;
  cents: number;
};

export type CardRows = {
  total: number;
  rows: CardRow[];
};

export const DocumentRows = ({ rows }: { rows: CardRow[] }): JSX.Element => (
  <ul className={classes.list}>
    {rows.map((row) => (
      <li key={row.id} className={classes.row}>
        <Anchor component={Link} to={row.to}>
          {row.name}
        </Anchor>
        <DateText value={row.date} />
        {row.badge}
        <span className={classes.total}>
          <Amount cents={row.cents} />
        </span>
      </li>
    ))}
  </ul>
);

type Props = {
  title: string;
  query: UseQueryResult<CardRows>;
  emptyText: string;
  all?: { to: string; label: string };
  create?: { to: string; label: string }[];
};

export const DocumentCard = ({ title, query, emptyText, all, create }: Props): JSX.Element => (
  <TitledCard title={title}>
    <QueryState query={query}>
      {(data) =>
        data.rows.length === 0 ? (
          <Text c="dimmed">{emptyText}</Text>
        ) : (
          <Stack gap="sm">
            <DocumentRows rows={data.rows} />
            {all === undefined ? null : (
              <Anchor component={Link} to={all.to}>
                {all.label}
              </Anchor>
            )}
          </Stack>
        )
      }
    </QueryState>
    {create === undefined ? null : (
      <Group>
        {create.map((action) => (
          <Button
            key={action.to}
            component={Link}
            to={action.to}
            variant="default"
            leftSection={<IconPlus size={ICON_SIZE} aria-hidden />}
          >
            {action.label}
          </Button>
        ))}
      </Group>
    )}
  </TitledCard>
);
