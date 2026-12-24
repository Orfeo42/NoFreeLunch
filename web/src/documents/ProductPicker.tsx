import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { PRODUCTS_KEY } from "../products/product";
import type { Product } from "../products/product";
import { recordKey } from "../ui/recordState";
import { SearchSelect } from "./SearchSelect";
import type { SearchSelectProps } from "./SearchSelect";
import { PICKER_SIZE, usePickerSearch } from "./usePickerSearch";

type Props = SearchSelectProps & {
  value: number | null;
  code: string;
  onChange: (product: Product | null) => void;
};

export const ProductPicker = ({ value, code, onChange, ...field }: Props): JSX.Element => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [focused, setFocused] = useState(false);
  const record = useQuery({
    queryKey: recordKey(PRODUCTS_KEY, String(value)),
    queryFn: async ({ signal }): Promise<Product> => {
      const { data, response } = await api.GET("/api/v1/products/{id}", {
        params: { path: { id: value ?? 0 } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    enabled: value !== null && focused,
  });
  const named =
    record.data === undefined
      ? code
      : t("documents.productOption", { code: record.data.code, name: record.data.name });
  const label =
    record.data?.archived === true ? t("documents.archivedOption", { label: named }) : named;
  const picker = usePickerSearch(label);
  const products = useQuery({
    queryKey: [...PRODUCTS_KEY, "list", "picker", picker.term],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/products", {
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
    <div
      onFocus={() => {
        setFocused(true);
      }}
    >
      <SearchSelect
        {...field}
        picker={picker}
        selected={value === null ? null : { value: String(value), label }}
        results={(products.data?.items ?? []).map((item) => ({
          value: String(item.id),
          label: t("documents.productOption", { code: item.code, name: item.name }),
        }))}
        total={products.data?.total ?? 0}
        loading={products.isFetching}
        failure={products.isError ? errorMessage(products.error) : null}
        onChange={(next) => {
          const product = products.data?.items.find((item) => String(item.id) === next);
          if (product !== undefined) {
            queryClient.setQueryData(recordKey(PRODUCTS_KEY, String(product.id)), product);
          }
          if (next === null || product !== undefined) {
            onChange(product ?? null);
          }
        }}
      />
    </div>
  );
};
