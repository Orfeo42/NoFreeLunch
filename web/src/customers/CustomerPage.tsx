import { IconUserQuestion } from "@tabler/icons-react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { RecordPage } from "../ui/RecordPage";
import { CUSTOMERS_KEY, NEW_CUSTOMER } from "./customer";
import type { Customer } from "./customer";
import { CustomerForm } from "./CustomerForm";

const ICON_SIZE = 28;

const loadCustomer = async (id: number, signal: AbortSignal): Promise<Customer> => {
  const { data, response } = await api.GET("/api/v1/customers/{id}", {
    params: { path: { id } },
    signal,
  });
  if (data === undefined) {
    throw new ApiError(response.status, null);
  }
  return data;
};

export const CustomerPage = (): JSX.Element => {
  const { t } = useTranslation();

  return (
    <RecordPage
      listKey={CUSTOMERS_KEY}
      listPath="/customers"
      listTitle={t("customersPage.title")}
      newTitle={t("customersPage.newCustomer")}
      newRecord={NEW_CUSTOMER}
      load={loadCustomer}
      nameOf={(customer) => customer.name}
      notFoundIcon={<IconUserQuestion size={ICON_SIZE} />}
      notFoundTitle={t("customersPage.notFoundTitle")}
      notFoundText={t("customersPage.notFoundText")}
      backLabel={t("customersPage.backToList")}
    >
      {(customer, query) => <CustomerForm customer={customer} query={query} />}
    </RecordPage>
  );
};
