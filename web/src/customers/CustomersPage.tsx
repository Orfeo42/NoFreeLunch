import { Group, Text } from "@mantine/core";
import type { MantineTheme } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { IconUsers } from "@tabler/icons-react";
import type { DataTableColumn } from "mantine-datatable";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import { ListPage } from "../ui/ListPage";
import { StatusBadge } from "../ui/StatusBadge";
import { LIST_PAGE_SIZE, useListParams } from "../ui/useListParams";
import { CUSTOMERS_KEY, NEW_ID } from "./customer";
import type { Customer } from "./customer";
import classes from "./CustomersPage.module.css";

const ICON_SIZE = 28;

const wideScreen = (theme: MantineTheme): string => `(min-width: ${theme.breakpoints.md})`;

export const CustomersPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("customersPage.title")} · ${APP_NAME}`);
  const list = useListParams(["name", "city"]);
  const { search, status, sort, direction, page } = list;
  const customers = useQuery({
    queryKey: [...CUSTOMERS_KEY, "list", { search, status, sort, direction, page }],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/customers", {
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

  const columns: DataTableColumn<Customer>[] = [
    {
      accessor: "name",
      title: t("customersPage.name"),
      sortable: true,
      cellsClassName: classes.wrap,
      render: (customer) => (
        <Group gap="xs">
          <Text inherit>{customer.name}</Text>
          {status === "all" && customer.archived ? (
            <StatusBadge tone="warning" label={t("archive.badge")} />
          ) : null}
        </Group>
      ),
    },
    {
      accessor: "vat_number",
      title: t("customersPage.vatNumber"),
      visibleMediaQuery: wideScreen,
    },
    {
      accessor: "city",
      title: t("customersPage.city"),
      sortable: true,
      cellsClassName: classes.wrap,
      render: (customer) => customer.address.city,
    },
    {
      accessor: "email",
      title: t("customersPage.email"),
      cellsClassName: classes.wrap,
      visibleMediaQuery: wideScreen,
    },
    {
      accessor: "phone",
      title: t("customersPage.phone"),
      noWrap: true,
      visibleMediaQuery: wideScreen,
    },
  ];

  return (
    <ListPage
      title={t("customersPage.title")}
      newLabel={t("customersPage.newCustomer")}
      newPath={`/customers/${NEW_ID}`}
      searchLabel={t("customersPage.search")}
      emptyIcon={<IconUsers size={ICON_SIZE} />}
      emptyTitle={t("customersPage.emptyTitle")}
      emptyText={t("customersPage.emptyText")}
      list={list}
      query={customers}
      columns={columns}
      rowHref={(customer) => `/customers/${String(customer.id)}`}
    />
  );
};
