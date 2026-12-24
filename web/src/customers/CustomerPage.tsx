import { Button } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { useQuery } from "@tanstack/react-query";
import { IconUserQuestion } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link, NavigationType, useLocation, useNavigationType, useParams } from "react-router";
import { api, ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import { EmptyState } from "../ui/EmptyState";
import { QueryState } from "../ui/QueryState";
import { CREATED_STATE } from "../ui/recordState";
import { parseWholeNumber } from "../ui/wholeNumber";
import { CUSTOMERS_KEY, NEW_CUSTOMER, NEW_ID } from "./customer";
import { CustomerForm } from "./CustomerForm";

const ICON_SIZE = 28;
const NOT_FOUND = 404;

const CustomerRecord = ({ id }: { id: string }): JSX.Element => {
  const { t } = useTranslation();
  const creating = id === NEW_ID;
  const number = parseWholeNumber(id) ?? 0;
  const customer = useQuery({
    queryKey: [...CUSTOMERS_KEY, "detail", id],
    queryFn: async ({ signal }) => {
      if (creating) {
        return NEW_CUSTOMER;
      }
      const { data, response } = await api.GET("/api/v1/customers/{id}", {
        params: { path: { id: number } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    enabled: creating || number > 0,
    initialData: creating ? NEW_CUSTOMER : undefined,
    staleTime: creating ? Infinity : 0,
    gcTime: creating ? 0 : undefined,
  });
  const missing =
    (!creating && number <= 0) ||
    (customer.data === undefined &&
      customer.error instanceof ApiError &&
      customer.error.status === NOT_FOUND);
  const name = creating ? t("customersPage.newCustomer") : customer.data?.name;
  const title = missing ? t("customersPage.notFoundTitle") : name;
  useDocumentTitle(
    `${title === undefined ? "" : `${title} · `}${t("customersPage.title")} · ${APP_NAME}`,
  );

  if (missing) {
    return (
      <EmptyState
        icon={<IconUserQuestion size={ICON_SIZE} />}
        title={t("customersPage.notFoundTitle")}
        text={t("customersPage.notFoundText")}
        action={
          <Button component={Link} to="/customers" variant="default">
            {t("customersPage.backToList")}
          </Button>
        }
      />
    );
  }

  return (
    <QueryState query={customer}>
      {(data) => <CustomerForm customer={data} query={customer} />}
    </QueryState>
  );
};

export const CustomerPage = (): JSX.Element => {
  const { id = "" } = useParams();
  const location = useLocation();
  const navigation = useNavigationType();
  const [shown, setShown] = useState({ id, generation: 0 });
  if (shown.id !== id) {
    const created =
      shown.id === NEW_ID &&
      navigation === NavigationType.Replace &&
      location.state === CREATED_STATE;
    setShown({ id, generation: created ? shown.generation : shown.generation + 1 });
  }

  return <CustomerRecord key={shown.generation} id={id} />;
};
