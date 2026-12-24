import { Button, Group } from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { IconFilter } from "@tabler/icons-react";
import { useId } from "react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { DateInput } from "../ui/DateInput";
import type { ListState } from "../ui/useListParams";
import { CustomerPicker } from "./CustomerPicker";
import classes from "./DocumentFilters.module.css";

const ICON_SIZE = 16;

type Props = {
  list: ListState;
  otherActive?: number;
  withCustomer?: boolean;
  children?: ReactNode;
};

export const DocumentFilters = ({
  list,
  otherActive = 0,
  withCustomer = true,
  children,
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const [opened, { toggle }] = useDisclosure(false);
  const panel = useId();
  const { customer_id: customer = "", from = "", to = "" } = list.filters;
  const active = otherActive + [customer, from, to].filter((value) => value !== "").length;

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
        {active === 0 ? t("documents.filters") : t("documents.activeFilters", { count: active })}
      </Button>
      <Group
        id={panel}
        className={classes.panel}
        data-closed={!opened || undefined}
        align="flex-end"
        gap="md"
      >
        {children}
        {withCustomer ? (
          <div className={classes.customer}>
            <CustomerPicker
              label={t("documents.customer")}
              placeholder={t("documents.anyCustomer")}
              clearable
              withArchived
              value={customer === "" ? null : Number(customer)}
              onChange={(id) => {
                list.setFilter("customer_id", id === null ? "" : String(id));
              }}
            />
          </div>
        ) : null}
        <DateInput
          label={t("documents.from")}
          value={from}
          onChange={(value) => {
            list.setFilter("from", value);
          }}
        />
        <DateInput
          label={t("documents.to")}
          value={to}
          onChange={(value) => {
            list.setFilter("to", value);
          }}
        />
      </Group>
    </>
  );
};
