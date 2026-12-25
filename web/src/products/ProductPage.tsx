import { IconPackageOff } from "@tabler/icons-react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { QueryState } from "../ui/QueryState";
import { RecordPage } from "../ui/RecordPage";
import { useVatRates } from "../vatRates/useVatRates";
import { NEW_PRODUCT, PRODUCTS_KEY } from "./product";
import type { Product } from "./product";
import { ProductForm } from "./ProductForm";

const ICON_SIZE = 28;

const loadProduct = async (id: number, signal: AbortSignal): Promise<Product> => {
  const { data, response } = await api.GET("/api/v1/products/{id}", {
    params: { path: { id } },
    signal,
  });
  if (data === undefined) {
    throw new ApiError(response.status, null);
  }
  return data;
};

export const ProductPage = (): JSX.Element => {
  const { t } = useTranslation();
  const rates = useVatRates("active");

  return (
    <RecordPage
      listKey={PRODUCTS_KEY}
      listPath="/products"
      listTitle={t("productsPage.title")}
      newTitle={t("productsPage.newProduct")}
      newRecord={NEW_PRODUCT}
      load={loadProduct}
      nameOf={(product) => product.name}
      notFoundIcon={<IconPackageOff size={ICON_SIZE} />}
      notFoundTitle={t("productsPage.notFoundTitle")}
      notFoundText={t("productsPage.notFoundText")}
      backLabel={t("productsPage.backToList")}
    >
      {(product, query) => (
        <QueryState query={rates} fresh>
          {(list) => <ProductForm product={product} query={query} activeRates={list.items} />}
        </QueryState>
      )}
    </RecordPage>
  );
};
