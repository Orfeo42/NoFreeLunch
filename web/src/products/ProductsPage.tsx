import { Group, Text } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { IconPackage } from "@tabler/icons-react";
import type { DataTableColumn } from "mantine-datatable";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import classes from "../ui/cells.module.css";
import { formatPercentage, formatPrice } from "../ui/format";
import { ListPage } from "../ui/ListPage";
import { NEW_ID } from "../ui/recordState";
import { StatusBadge } from "../ui/StatusBadge";
import { LIST_PAGE_SIZE, useListParams } from "../ui/useListParams";
import { wideScreen } from "../ui/wideScreen";
import { PRODUCTS_KEY } from "./product";
import type { Product } from "./product";

const ICON_SIZE = 28;

export const ProductsPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("productsPage.title")} · ${APP_NAME}`);
  const list = useListParams({ sorts: ["name", "code", "net_unit_price"], archive: true });
  const { search, sort, direction, page, filters } = list;
  const { status } = filters;
  const products = useQuery({
    queryKey: [...PRODUCTS_KEY, "list", { search, status, sort, direction, page }],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/products", {
        params: {
          query: {
            search: search === "" ? undefined : search,
            status,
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

  const columns: DataTableColumn<Product>[] = [
    {
      accessor: "code",
      title: t("productsPage.code"),
      sortable: true,
      cellsClassName: classes.wrap,
    },
    {
      accessor: "name",
      title: t("productsPage.name"),
      sortable: true,
      cellsClassName: classes.wrap,
      render: (product) => (
        <Group gap="xs">
          <Text inherit>{product.name}</Text>
          {status === "all" && product.archived ? (
            <StatusBadge tone="warning" label={t("archive.badge")} />
          ) : null}
        </Group>
      ),
    },
    {
      accessor: "kind",
      title: t("productsPage.kind"),
      visibleMediaQuery: wideScreen,
      render: (product) => t(`productsPage.${product.kind}`),
    },
    {
      accessor: "unit",
      title: t("productsPage.unitShort"),
      cellsClassName: classes.wrap,
      visibleMediaQuery: wideScreen,
    },
    {
      accessor: "net_unit_price",
      title: t("productsPage.price"),
      sortable: true,
      textAlign: "right",
      noWrap: true,
      render: (product) => formatPrice(product.net_unit_price),
    },
    {
      accessor: "vat_rate",
      title: t("productsPage.vat"),
      textAlign: "right",
      noWrap: true,
      visibleMediaQuery: wideScreen,
      render: (product) => formatPercentage(product.vat_rate.percentage),
    },
  ];

  return (
    <ListPage
      title={t("productsPage.title")}
      newLabel={t("productsPage.newProduct")}
      newPath={`/products/${NEW_ID}`}
      searchLabel={t("productsPage.search")}
      emptyIcon={<IconPackage size={ICON_SIZE} />}
      emptyTitle={t("productsPage.emptyTitle")}
      emptyText={t("productsPage.emptyText")}
      list={list}
      query={products}
      columns={columns}
      rowHref={(product) => `/products/${String(product.id)}`}
    />
  );
};
