import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { PRODUCTS_KEY } from "../products/product";
import type { Product } from "../products/product";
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
  const picker = usePickerSearch(value === null ? "" : code);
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
    <SearchSelect
      {...field}
      picker={picker}
      selected={value === null ? null : { value: String(value), label: code }}
      results={(products.data?.items ?? []).map((item) => ({
        value: String(item.id),
        label: item.code,
        text: t("documents.productOption", { code: item.code, name: item.name }),
      }))}
      total={products.data?.total ?? 0}
      loading={products.isFetching}
      failure={products.isError ? errorMessage(products.error) : null}
      onChange={(next) => {
        const product = products.data?.items.find((item) => String(item.id) === next);
        if (next === null || product !== undefined) {
          onChange(product ?? null);
        }
      }}
    />
  );
};
