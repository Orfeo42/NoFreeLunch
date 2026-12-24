import { Button, Group, Switch, Text } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { IconBuildingWarehouse } from "@tabler/icons-react";
import type { DataTableColumn } from "mantine-datatable";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { APP_NAME } from "../appName";
import classes from "../ui/cells.module.css";
import { formatStockQuantity } from "../ui/format";
import { ListPage } from "../ui/ListPage";
import { StatusBadge } from "../ui/StatusBadge";
import { LIST_PAGE_SIZE, useListParams } from "../ui/useListParams";
import { wideScreen } from "../ui/wideScreen";
import { STOCK_KEY } from "./queryKeys";

const ICON_SIZE = 28;

type StockLevel = components["schemas"]["StockLevel"];

export const StockPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("stockPage.title")} · ${APP_NAME}`);
  const list = useListParams({
    sorts: ["name", "code", "on_hand"],
    archive: true,
    filters: { below_minimum: ["false", "true"] },
  });
  const { search, sort, direction, page, filters } = list;
  const { status } = filters;
  const belowMinimum = filters.below_minimum === "true";
  const levels = useQuery({
    queryKey: [...STOCK_KEY, "list", { search, status, sort, direction, page, belowMinimum }],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/stock", {
        params: {
          query: {
            search: search === "" ? undefined : search,
            status,
            below_minimum: belowMinimum,
            sort,
            direction,
            page,
            page_size: LIST_PAGE_SIZE,
          },
        },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    placeholderData: keepPreviousData,
  });

  const badge = (level: StockLevel): JSX.Element | null => {
    if (level.below_zero) {
      return <StatusBadge tone="danger" label={t("stockPage.negative")} />;
    }
    return level.below_minimum ? (
      <StatusBadge tone="warning" label={t("stockPage.belowMinimum")} />
    ) : null;
  };

  const columns: DataTableColumn<StockLevel>[] = [
    {
      accessor: "code",
      title: t("stockPage.code"),
      sortable: true,
      cellsClassName: classes.wrap,
    },
    {
      accessor: "name",
      title: t("stockPage.name"),
      sortable: true,
      cellsClassName: classes.wrap,
      render: (level) => (
        <Group gap="xs">
          <Text inherit>{level.name}</Text>
          {status === "all" && level.archived ? (
            <StatusBadge tone="warning" label={t("archive.badge")} />
          ) : null}
          <Text component="div" hiddenFrom="md">
            {badge(level)}
          </Text>
        </Group>
      ),
    },
    {
      accessor: "on_hand",
      title: t("stockPage.onHand"),
      sortable: true,
      textAlign: "right",
      noWrap: true,
      render: (level) => formatStockQuantity(level.on_hand, level.unit),
    },
    {
      accessor: "promised",
      title: t("stockPage.promised"),
      textAlign: "right",
      noWrap: true,
      visibleMediaQuery: wideScreen,
      render: (level) => formatStockQuantity(level.promised, level.unit),
    },
    {
      accessor: "available",
      title: t("stockPage.available"),
      textAlign: "right",
      noWrap: true,
      render: (level) => formatStockQuantity(level.available, level.unit),
    },
    {
      accessor: "minimum_quantity",
      title: t("stockPage.minimumQuantity"),
      textAlign: "right",
      noWrap: true,
      visibleMediaQuery: wideScreen,
      render: (level) =>
        level.minimum_quantity === null
          ? ""
          : formatStockQuantity(level.minimum_quantity, level.unit),
    },
    {
      accessor: "below_minimum",
      title: t("stockPage.state"),
      visibleMediaQuery: wideScreen,
      render: badge,
    },
  ];

  return (
    <ListPage
      title={t("stockPage.title")}
      searchLabel={t("stockPage.search")}
      emptyIcon={<IconBuildingWarehouse size={ICON_SIZE} />}
      emptyTitle={t("stockPage.emptyTitle")}
      emptyText={t("stockPage.emptyText")}
      emptyAction={
        <Button component={Link} to="/products" variant="default">
          {t("stockPage.goToProducts")}
        </Button>
      }
      filters={
        <Switch
          size="md"
          mb={6}
          label={t("stockPage.onlyBelowMinimum")}
          checked={belowMinimum}
          onChange={(event) => {
            list.setFilter("below_minimum", String(event.currentTarget.checked));
          }}
        />
      }
      list={list}
      query={levels}
      columns={columns}
      rowHref={(level) => `/products/${String(level.id)}`}
    />
  );
};
