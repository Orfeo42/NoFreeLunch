import { IconUserQuestion } from "@tabler/icons-react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { RecordPage } from "../ui/RecordPage";
import { CUSTOMERS_KEY, NEW_CUSTOMER } from "./customer";
import { CustomerForm } from "./CustomerForm";
import { loadCustomer } from "./loadCustomer";

const ICON_SIZE = 28;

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
