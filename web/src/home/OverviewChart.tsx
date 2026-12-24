import { LineChart } from "@mantine/charts";
import "@mantine/charts/styles.css";
import { Switch, Table, useComputedColorScheme } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Amount } from "../ui/Amount";
import { formatAmount, formatCompactAmount, formatMonth } from "../ui/format";
import { TitledCard } from "../ui/TitledCard";
import { CHART_HEIGHT } from "./overview";
import type { Overview } from "./overview";
import classes from "./OverviewChart.module.css";

const AXIS_WIDTH = 72;
const EDGE_PADDING = 12;
const RECEIPTS_DASH = "6 4";
const FLAT_DOMAIN = [0, 1];
const FLAT_TICKS = [0];

type Props = {
  months: Overview["months"];
};

export const OverviewChart = ({ months }: Props): JSX.Element => {
  const { t } = useTranslation();
  const scheme = useComputedColorScheme("light");
  const [table, { toggle }] = useDisclosure(false);

  const series = [
    {
      name: "invoiced_cents",
      label: t("home.invoiced"),
      color: scheme === "dark" ? "indigo.5" : "indigo.8",
    },
    { name: "collected_cents", label: t("home.collected"), color: "orange.8" },
    {
      name: "receipts_cents",
      label: t("home.receipts"),
      color: "teal.8",
      strokeDasharray: RECEIPTS_DASH,
    },
  ];

  const flat = months.every(
    (month) =>
      month.invoiced_cents === 0 && month.collected_cents === 0 && month.receipts_cents === 0,
  );

  return (
    <TitledCard title={t("home.chart")}>
      <LineChart
        h={CHART_HEIGHT}
        data={months.map((month) => ({ ...month, label: formatMonth(month.month, "short") }))}
        dataKey="label"
        series={series}
        curveType="linear"
        withLegend
        valueFormatter={formatAmount}
        legendProps={{ itemSorter: null }}
        tooltipProps={{ itemSorter: undefined }}
        xAxisProps={{ padding: { left: EDGE_PADDING, right: EDGE_PADDING } }}
        yAxisProps={{
          width: AXIS_WIDTH,
          tickFormatter: formatCompactAmount,
          ...(flat ? { domain: FLAT_DOMAIN, ticks: FLAT_TICKS } : {}),
        }}
      />
      <Switch size="md" label={t("home.showTable")} checked={table} onChange={toggle} />
      {table ? (
        <Table.ScrollContainer minWidth={0} className={classes.numbers}>
          <Table
            tabularNums
            horizontalSpacing={4}
            aria-label={t("home.chart")}
            className={classes.table}
          >
            <Table.Thead>
              <Table.Tr>
                <Table.Th className={classes.month}>{t("home.monthColumn")}</Table.Th>
                {series.map((item) => (
                  <Table.Th key={item.name} ta="right">
                    {item.label}
                  </Table.Th>
                ))}
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {months.map((month) => (
                <Table.Tr key={month.month}>
                  <Table.Th scope="row" fw={400} className={classes.month}>
                    {formatMonth(month.month, "long")}
                  </Table.Th>
                  <Table.Td>
                    <Amount cents={month.invoiced_cents} />
                  </Table.Td>
                  <Table.Td>
                    <Amount cents={month.collected_cents} />
                  </Table.Td>
                  <Table.Td>
                    <Amount cents={month.receipts_cents} />
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      ) : null}
    </TitledCard>
  );
};
