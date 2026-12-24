import { NativeSelect } from "@mantine/core";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { DocumentFilters } from "../documents/DocumentFilters";
import type { ListState } from "../ui/useListParams";
import { INVOICE_STATUSES } from "./invoice";

type Props = {
  list: ListState;
};

export const InvoiceFilters = ({ list }: Props): JSX.Element => {
  const { t } = useTranslation();
  const { status = "all" } = list.filters;

  return (
    <DocumentFilters list={list} otherActive={status === "all" ? 0 : 1}>
      <NativeSelect
        label={t("invoicesPage.status")}
        data={INVOICE_STATUSES.map((value) => ({
          value,
          label: t(value === "all" ? "list.all" : `invoicesPage.${value}Filter`),
        }))}
        value={status}
        onChange={(event) => {
          list.setFilter("status", event.currentTarget.value);
        }}
      />
    </DocumentFilters>
  );
};
