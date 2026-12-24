import { Button, Group, SegmentedControl } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { IconFilter } from "@tabler/icons-react";
import { useId } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { CustomerPicker } from "../documents/CustomerPicker";
import { DateInput } from "../ui/DateInput";
import type { ListState } from "../ui/useListParams";
import { ORDER_STATUSES } from "./order";
import classes from "./OrderFilters.module.css";

const ICON_SIZE = 16;

type Props = {
  list: ListState;
};

export const OrderFilters = ({ list }: Props): JSX.Element => {
  const { t } = useTranslation();
  const [opened, { toggle }] = useDisclosure(false);
  const panel = useId();
  const { status = "all", customer_id: customer = "", from = "", to = "" } = list.filters;
  const active = [status !== "all", customer !== "", from !== "", to !== ""].filter(Boolean).length;

  return (
    <>
      <Button
        variant="default"
        hiddenFrom="md"
        leftSection={<IconFilter size={ICON_SIZE} aria-hidden />}
        aria-expanded={opened}
        aria-controls={panel}
        onClick={toggle}
      >
        {active === 0 ? t("ordersPage.filters") : t("ordersPage.activeFilters", { count: active })}
      </Button>
      <Group
        id={panel}
        className={classes.panel}
        data-closed={!opened || undefined}
        align="flex-end"
        gap="md"
      >
        <SegmentedControl
          aria-label={t("list.status")}
          data={ORDER_STATUSES.map((value) => ({
            value,
            label: t(value === "all" ? "list.all" : `ordersPage.${value}Filter`),
          }))}
          value={status}
          onChange={(value) => {
            list.setFilter("status", value);
          }}
        />
        <div className={classes.customer}>
          <CustomerPicker
            label={t("ordersPage.customer")}
            placeholder={t("ordersPage.anyCustomer")}
            clearable
            withArchived
            value={customer === "" ? null : Number(customer)}
            onChange={(id) => {
              list.setFilter("customer_id", id === null ? "" : String(id));
            }}
          />
        </div>
        <DateInput
          label={t("ordersPage.from")}
          value={from}
          onChange={(value) => {
            list.setFilter("from", value);
          }}
        />
        <DateInput
          label={t("ordersPage.to")}
          value={to}
          onChange={(value) => {
            list.setFilter("to", value);
          }}
        />
      </Group>
    </>
  );
};
