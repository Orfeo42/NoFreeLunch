import { Stack, Text } from "@mantine/core";
import type { DataTableColumn } from "mantine-datatable";
import { useState } from "react";
import type { JSX } from "react";
import { Amount } from "../ui/Amount";
import { DataTable } from "../ui/DataTable";
import type { Sort } from "../ui/DataTable";
import { DateText } from "../ui/DateText";
import { formatQuantity } from "../ui/format";
import { DEMO_ROWS } from "./demoData";
import type { DemoRow } from "./demoData";

const PAGE_SIZE = 3;

const COLUMNS: DataTableColumn<DemoRow>[] = [
  { accessor: "customer", title: "Cliente", sortable: true, noWrap: true },
  {
    accessor: "issuedOn",
    title: "Data",
    sortable: true,
    render: (row) => <DateText value={row.issuedOn} />,
  },
  {
    accessor: "quantity",
    title: "Quantità",
    textAlign: "right",
    render: (row) => formatQuantity(row.quantity),
  },
  {
    accessor: "cents",
    title: "Importo",
    sortable: true,
    textAlign: "right",
    render: (row) => <Amount cents={row.cents} />,
  },
];

const compare = (first: DemoRow, second: DemoRow, sort: Sort): number => {
  const sign = sort.direction === "asc" ? 1 : -1;
  if (sort.field === "cents") {
    return sign * (first.cents - second.cents);
  }
  if (sort.field === "issuedOn") {
    return sign * first.issuedOn.localeCompare(second.issuedOn);
  }
  return sign * first.customer.localeCompare(second.customer);
};

export const DemoTables = (): JSX.Element => {
  const [page, setPage] = useState(1);
  const [sort, setSort] = useState<Sort | null>({ field: "issuedOn", direction: "asc" });
  const [chosen, setChosen] = useState("nessuna");

  const sorted =
    sort === null ? [...DEMO_ROWS] : [...DEMO_ROWS].sort((a, b) => compare(a, b, sort));
  const records = sorted.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
  const shared = {
    columns: COLUMNS,
    total: DEMO_ROWS.length,
    page,
    pageSize: PAGE_SIZE,
    sort,
    onPageChange: setPage,
    onSortChange: setSort,
    emptyText: "Nessun documento",
  };

  return (
    <Stack gap="md">
      <Text>Riga scelta: {chosen}</Text>
      <DataTable
        {...shared}
        records={records}
        loading={false}
        onRowClick={(row) => {
          setChosen(row.customer);
        }}
      />
      <DataTable {...shared} records={records} loading={false} rowHref={() => "/dev/components"} />
      <DataTable {...shared} records={records} loading />
      <DataTable {...shared} records={[]} total={0} loading={false} />
    </Stack>
  );
};
