import { Anchor, Paper, SimpleGrid, Stack, Text, Title, VisuallyHidden } from "@mantine/core";
import clsx from "clsx";
import { useId } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { formatAmount } from "../ui/format";
import type { Overview } from "./overview";
import classes from "./OverviewFigures.module.css";

type Props = {
  overview: Overview;
};

type Period = {
  key: "month" | "year";
  from: string;
  to: string;
};

const MONTH_LENGTH = "yyyy-mm".length;
const YEAR_LENGTH = "yyyy".length;
const DATE_LENGTH = "yyyy-mm-dd".length;

const periodsOf = (today: string): Period[] => {
  const year = today.slice(0, YEAR_LENGTH);
  const month = today.slice(0, MONTH_LENGTH);
  const lastDay = new Date(Date.UTC(Number(year), Number(month.slice(YEAR_LENGTH + 1)), 0));
  return [
    { key: "month", from: `${month}-01`, to: lastDay.toISOString().slice(0, DATE_LENGTH) },
    { key: "year", from: `${year}-01-01`, to: `${year}-12-31` },
  ];
};

const FIGURES = [
  { key: "invoiced", field: "invoiced_cents", list: "/invoices?status=issued" },
  { key: "collected", field: "collected_cents", list: null },
  { key: "owed", field: "owed_cents", list: "/invoices?payment_status=owed" },
  { key: "receipts", field: "receipts_cents", list: "/cash-receipts?status=active" },
] as const;

export const OverviewFigures = ({ overview }: Props): JSX.Element => {
  const { t } = useTranslation();
  const titleId = useId();
  const periods = periodsOf(overview.today);

  return (
    <section aria-labelledby={titleId}>
      <VisuallyHidden>
        <Title order={3} id={titleId}>
          {t("home.figures")}
        </Title>
      </VisuallyHidden>
      <SimpleGrid cols={{ base: 2, lg: 4 }} spacing="sm">
        {FIGURES.map((figure) => (
          <Paper
            key={figure.key}
            component="section"
            withBorder
            radius="md"
            p="xs"
            className={clsx(figure.key === "receipts" && classes.apart)}
            aria-label={t(`home.${figure.key}`)}
          >
            <Stack gap="xs" h="100%" justify="space-between">
              <div>
                <Title order={4}>{t(`home.${figure.key}`)}</Title>
                <Text size="sm" c="dimmed">
                  {t(`home.${figure.key}Hint`)}
                </Text>
              </div>
              <dl>
                {periods.map((period) => {
                  const amount = formatAmount(overview[period.key][figure.field]);
                  return (
                    <div key={period.key}>
                      <Text component="dt" size="sm" c="dimmed">
                        {t(`home.${period.key}`)}
                      </Text>
                      <Text component="dd" size="lg" fw={600} m={0} className={classes.value}>
                        {figure.list === null ? (
                          amount
                        ) : (
                          <Anchor
                            component={Link}
                            to={`${figure.list}&from=${period.from}&to=${period.to}`}
                            inherit
                            underline="always"
                            aria-label={t("home.figureLink", {
                              figure: t(`home.${figure.key}`),
                              period: t(`home.${period.key}`),
                              amount,
                            })}
                          >
                            {amount}
                          </Anchor>
                        )}
                      </Text>
                    </div>
                  );
                })}
              </dl>
            </Stack>
          </Paper>
        ))}
      </SimpleGrid>
    </section>
  );
};
