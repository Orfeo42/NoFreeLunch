import { NativeSelect } from "@mantine/core";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { DocumentFilters } from "../documents/DocumentFilters";
import type { ListState } from "../ui/useListParams";
import { INVOICE_KINDS, INVOICE_STATUSES, PAYMENT_STATUSES } from "./invoice";

type Props = {
  list: ListState;
};

export const InvoiceFilters = ({ list }: Props): JSX.Element => {
  const { t } = useTranslation();
  const { kind = "all", status = "all", payment_status: payment = "all" } = list.filters;

  return (
    <DocumentFilters
      list={list}
      otherActive={[kind, status, payment].filter((value) => value !== "all").length}
    >
      <NativeSelect
        label={t("creditNotes.kind")}
        data={INVOICE_KINDS.map((value) => ({
          value,
          label: t(value === "all" ? "list.all" : `creditNotes.${value}Filter`),
        }))}
        value={kind}
        onChange={(event) => {
          list.setFilter("kind", event.currentTarget.value);
        }}
      />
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
      <NativeSelect
        label={t("payments.status")}
        data={PAYMENT_STATUSES.map((value) => ({
          value,
          label: t(value === "all" ? "list.all" : `payments.${value}Filter`),
        }))}
        value={payment}
        onChange={(event) => {
          list.setFilter("payment_status", event.currentTarget.value);
        }}
      />
    </DocumentFilters>
  );
};
