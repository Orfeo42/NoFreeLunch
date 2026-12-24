import { keepPreviousData, useQuery } from "@tanstack/react-query";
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
  knownName?: string;
  onChange: (id: number | null) => void;
};

export const CustomerPicker = ({
  value,
  knownName = "",
  onChange,
  ...field
}: Props): JSX.Element => {
  const { t } = useTranslation();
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
  const name = record.data?.name ?? knownName;
  const label =
    record.data?.archived === true ? t("documents.archivedOption", { label: name }) : name;
  const picker = usePickerSearch(label);
  const customers = useQuery({
    queryKey: [...CUSTOMERS_KEY, "list", "picker", picker.term],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/customers", {
        params: {
          query: {
            search: picker.term === "" ? undefined : picker.term,
            status: "active",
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
      picker={picker}
      selected={value === null ? null : { value: String(value), label }}
      results={(customers.data?.items ?? []).map((item) => ({
        value: String(item.id),
        label: item.name,
      }))}
      total={customers.data?.total ?? 0}
      loading={customers.isFetching}
      failure={customers.isError ? errorMessage(customers.error) : null}
      onChange={(next) => {
        onChange(next === null ? null : Number(next));
      }}
    />
  );
};
