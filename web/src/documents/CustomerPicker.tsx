import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { CUSTOMERS_KEY } from "../customers/customer";
import type { Customer } from "../customers/customer";
import { recordKey } from "../ui/recordState";
import { SearchSelect } from "./SearchSelect";
import type { SearchSelectProps } from "./SearchSelect";
import { PICKER_SIZE, usePickerSearch } from "./usePickerSearch";

type Props = SearchSelectProps & {
  value: number | null;
  known?: { id: number; name: string };
  withArchived?: boolean;
  onChange: (id: number | null) => void;
};

export const CustomerPicker = ({
  value,
  known,
  withArchived = false,
  placeholder,
  onChange,
  ...field
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [settled, setSettled] = useState<{ value: number; name: string } | null>(null);
  const record = useQuery({
    queryKey: recordKey(CUSTOMERS_KEY, String(value)),
    queryFn: async ({ signal }): Promise<Customer> => {
      const { data, response } = await api.GET("/api/v1/customers/{id}", {
        params: { path: { id: value ?? 0 } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    enabled: value !== null,
  });
  const knownName = known !== undefined && known.id === value ? known.name : undefined;
  const found = knownName ?? record.data?.name;
  if (value !== null && found !== undefined && settled?.value !== value) {
    setSettled({ value, name: found });
  }
  const read = settled !== null && settled.value === value ? settled.name : found;
  const unread = value !== null && read === undefined && record.isError;
  const name = unread ? t("documents.customerFallback", { id: value }) : read;
  const unnamed = value !== null && name === undefined;
  const picker = usePickerSearch(name ?? "");
  const customers = useQuery({
    queryKey: [...CUSTOMERS_KEY, "list", "picker", withArchived, picker.term],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/customers", {
        params: {
          query: {
            search: picker.term === "" ? undefined : picker.term,
            status: withArchived ? "all" : "active",
            page_size: PICKER_SIZE,
          },
        },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    enabled: picker.opened,
    placeholderData: keepPreviousData,
  });

  return (
    <SearchSelect
      {...field}
      error={field.error ?? (unread ? t("documents.customerUnread") : undefined)}
      placeholder={unnamed ? t("common.loading") : placeholder}
      disabled={unnamed}
      description={record.data?.archived === true ? t("documents.archivedCustomer") : undefined}
      picker={picker}
      selected={value === null || name === undefined ? null : { value: String(value), label: name }}
      results={(customers.data?.items ?? []).map((item) => ({
        value: String(item.id),
        label: item.name,
        text: [item.name, item.vat_number || item.tax_code, item.address.city]
          .filter((part) => part !== "")
          .join(" · "),
      }))}
      total={customers.data?.total ?? 0}
      loading={customers.isFetching}
      failure={customers.isError ? errorMessage(customers.error) : null}
      onChange={(next) => {
        const customer = customers.data?.items.find((item) => String(item.id) === next);
        if (customer !== undefined) {
          queryClient.setQueryData(recordKey(CUSTOMERS_KEY, String(customer.id)), customer);
        }
        if (next === null || customer !== undefined) {
          onChange(customer?.id ?? null);
        }
      }}
    />
  );
};
