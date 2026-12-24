import { Anchor, Button, Group, Stack, Text } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { IconPlus } from "@tabler/icons-react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api, ApiError } from "../api/client";
import { Amount } from "../ui/Amount";
import { DateText } from "../ui/DateText";
import { QueryState } from "../ui/QueryState";
import { NEW_ID } from "../ui/recordState";
import { TitledCard } from "../ui/TitledCard";
import classes from "./CustomerOrders.module.css";
import { ORDER_LIST_KEY, orderNumber } from "./order";
import { OrderStatusBadge } from "./OrderStatusBadge";

const SHOWN = 5;
const ICON_SIZE = 18;

type Props = {
  customerId: number;
  archived: boolean;
};

export const CustomerOrders = ({ customerId, archived }: Props): JSX.Element => {
  const { t } = useTranslation();
  const orders = useQuery({
    queryKey: [...ORDER_LIST_KEY, "customer", customerId],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/orders", {
        params: {
          query: { customer_id: customerId, sort: "date", direction: "desc", page_size: SHOWN },
        },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
  });

  return (
    <TitledCard title={t("ordersPage.title")}>
      <QueryState query={orders}>
        {(data) =>
          data.items.length === 0 ? (
            <Text c="dimmed">{t("ordersPage.noneForCustomer")}</Text>
          ) : (
            <Stack gap="sm">
              <ul className={classes.list}>
                {data.items.map((order) => (
                  <li key={order.id} className={classes.row}>
                    <Anchor component={Link} to={`/orders/${String(order.id)}`}>
                      {t("ordersPage.name", { number: orderNumber(order) })}
                    </Anchor>
                    <DateText value={order.date} />
                    <OrderStatusBadge status={order.status} />
                    <span className={classes.total}>
                      <Amount cents={order.gross_cents} />
                    </span>
                  </li>
                ))}
              </ul>
              <Anchor component={Link} to={`/orders?customer_id=${String(customerId)}`}>
                {t("ordersPage.allOfCustomer", { count: data.total })}
              </Anchor>
            </Stack>
          )
        }
      </QueryState>
      {archived ? null : (
        <Group>
          <Button
            component={Link}
            to={`/orders/${NEW_ID}?customer=${String(customerId)}`}
            variant="default"
            leftSection={<IconPlus size={ICON_SIZE} aria-hidden />}
          >
            {t("ordersPage.newOrder")}
          </Button>
        </Group>
      )}
    </TitledCard>
  );
};
