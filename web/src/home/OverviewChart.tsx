import { LineChart } from "@mantine/charts";
import { Switch, Table, Text, useComputedColorScheme } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Amount } from "../ui/Amount";
import { formatAmount, formatCompactAmount, formatMonth } from "../ui/format";
import { TitledCard } from "../ui/TitledCard";
import type { Overview } from "./overview";
import classes from "./OverviewChart.module.css";

const CHART_HEIGHT = 300;
const AXIS_WIDTH = 72;
const EDGE_PADDING = 12;
const RECEIPTS_DASH = "6 4";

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
        yAxisProps={{ width: AXIS_WIDTH, tickFormatter: formatCompactAmount }}
      />
      <Switch size="md" label={t("home.showTable")} checked={table} onChange={toggle} />
      {table ? (
        <Table.ScrollContainer minWidth={0}>
          <Table tabularNums horizontalSpacing={4} aria-label={t("home.chart")}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t("home.monthColumn")}</Table.Th>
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
                    <Text inherit visibleFrom="sm">
                      {formatMonth(month.month, "long")}
                    </Text>
                    <Text inherit hiddenFrom="sm">
                      {formatMonth(month.month, "short")}
                    </Text>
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
