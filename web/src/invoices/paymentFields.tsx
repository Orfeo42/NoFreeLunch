import { NativeSelect } from "@mantine/core";
import type { NativeSelectProps } from "@mantine/core";
import type { ComponentProps, JSX } from "react";
import { useTranslation } from "react-i18next";
import type { components } from "../api/schema";
import { DateInput } from "../ui/DateInput";
import { DecimalInput } from "../ui/DecimalInput";
import { today } from "../ui/today";

const CURRENCY = "€";
const FIRST_DATE = "2000-01-01";
const METHODS = ["bank_transfer", "bank_receipt", "cash", "card", "check", "other"] as const;

export type PaymentMethod = components["schemas"]["PaymentInput"]["method"];

export const AmountInput = (
  props: Omit<ComponentProps<typeof DecimalInput>, "unit">,
): JSX.Element => <DecimalInput {...props} unit={CURRENCY} />;

export const PastDateInput = (
  props: Omit<ComponentProps<typeof DateInput>, "min" | "max">,
): JSX.Element => <DateInput {...props} min={FIRST_DATE} max={today()} />;

export const MethodSelect = ({
  first,
  ...props
}: Omit<NativeSelectProps, "data"> & { first: PaymentMethod }): JSX.Element => {
  const { t } = useTranslation();

  return (
    <NativeSelect
      {...props}
      data={[first, ...METHODS.filter((method) => method !== first)].map((method) => ({
        value: method,
        label: t(`payments.${method}`),
      }))}
    />
  );
};
