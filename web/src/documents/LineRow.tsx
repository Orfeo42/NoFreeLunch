import { ActionIcon, Checkbox, NativeSelect, Text, Textarea, TextInput } from "@mantine/core";
import { IconTrash } from "@tabler/icons-react";
import { memo } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { i18n } from "../i18n/i18n";
import { Amount } from "../ui/Amount";
import { decimalText } from "../ui/decimal";
import { DecimalInput } from "../ui/DecimalInput";
import { formatPercentage } from "../ui/format";
import type { LineErrors, LineValues, VatRate } from "./documentLine";
import classes from "./DocumentLines.module.css";
import { ProductPicker } from "./ProductPicker";

const ICON_SIZE = 18;
const SIZE = "sm";

type Props = {
  index: number;
  line: LineValues;
  amount: number | undefined;
  rates: VatRate[];
  errors: LineErrors;
  note: string | undefined;
  withReturn: boolean;
  onChange: (index: number, patch: Partial<LineValues>) => void;
  onRemove: (index: number) => void;
};

const rateLabel = (rate: VatRate, rates: VatRate[]): string => {
  const percentage = formatPercentage(rate.percentage);
  const shared = rates.some((item) => item.id !== rate.id && item.percentage === rate.percentage);
  const label = shared
    ? i18n.t("productsPage.rateOption", { percentage, description: rate.description })
    : percentage;
  return rate.archived ? i18n.t("documents.archivedRateOption", { label }) : label;
};

const Row = ({
  index,
  line,
  amount,
  rates,
  errors,
  note,
  withReturn,
  onChange,
  onRemove,
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const number = index + 1;
  const path = `lines.${String(index)}`;
  const named = (field: string): string => t("documents.ofLine", { field, line: number });
  const carried = [line.kept_rate, line.picked_rate].filter(
    (rate, position, both): rate is VatRate =>
      rate !== null &&
      !rates.some((item) => item.id === rate.id) &&
      both.findIndex((item) => item?.id === rate.id) === position,
  );
  const offered = [...rates, ...carried].filter(
    (rate) =>
      String(rate.id) === line.vat_rate_id ||
      ((line.credited_line_id ?? null) === null &&
        (!rate.archived || rate.id === line.kept_rate?.id)),
  );
  const options = offered.map((rate) => ({
    value: String(rate.id),
    label: rateLabel(rate, offered),
  }));
  const known = options.some((option) => option.value === line.vat_rate_id);

  return (
    <li className={classes.row} data-path={path} tabIndex={-1}>
      <Text className={classes.number} fw={700}>
        {t("documents.line", { line: number })}
      </Text>
      {errors.line === undefined ? null : (
        <Text className={classes.problem} size="sm" c="var(--mantine-color-error)" role="alert">
          {errors.line}
        </Text>
      )}
      <div className={classes.product}>
        {(line.order_line_id ?? line.credited_line_id ?? null) !== null ? (
          <TextInput
            size={SIZE}
            label={t("documents.product")}
            aria-label={named(t("documents.product"))}
            data-path={`${path}.product_id`}
            readOnly
            value={line.product_id === null ? t("documents.freeLine") : line.product_code}
            error={errors.product_id}
          />
        ) : (
          <ProductPicker
            size={SIZE}
            label={t("documents.product")}
            aria-label={named(t("documents.product"))}
            data-path={`${path}.product_id`}
            placeholder={t("documents.freeLine")}
            clearable
            value={line.product_id}
            code={line.product_code}
            error={errors.product_id}
            onChange={(product) => {
              onChange(
                index,
                product === null
                  ? { product_id: null, product_code: "" }
                  : {
                      product_id: product.id,
                      product_code: product.code,
                      description: product.name,
                      unit: product.unit,
                      net_unit_price: decimalText(
                        product.net_unit_price,
                        i18n.resolvedLanguage ?? "it",
                      ),
                      vat_rate_id: product.vat_rate.archived ? "" : String(product.vat_rate.id),
                      picked_rate: product.vat_rate,
                    },
              );
            }}
          />
        )}
      </div>
      <Textarea
        className={classes.description}
        size={SIZE}
        label={t("documents.description")}
        aria-label={named(t("documents.description"))}
        withAsterisk
        aria-required
        autosize
        minRows={1}
        data-path={`${path}.description`}
        value={line.description}
        error={errors.description}
        onChange={(event) => {
          onChange(index, { description: event.currentTarget.value });
        }}
      />
      <DecimalInput
        size={SIZE}
        label={t("documents.quantity")}
        aria-label={named(t("documents.quantity"))}
        required
        data-path={`${path}.quantity`}
        value={line.quantity}
        error={errors.quantity}
        onChange={(value) => {
          onChange(index, { quantity: value });
        }}
      />
      <TextInput
        size={SIZE}
        label={t("documents.unit")}
        aria-label={named(t("documents.unit"))}
        autoComplete="off"
        data-path={`${path}.unit`}
        value={line.unit}
        error={errors.unit}
        onChange={(event) => {
          onChange(index, { unit: event.currentTarget.value });
        }}
      />
      <DecimalInput
        size={SIZE}
        label={t("documents.price")}
        aria-label={named(t("documents.price"))}
        required
        data-path={`${path}.net_unit_price`}
        value={line.net_unit_price}
        error={errors.net_unit_price}
        onChange={(value) => {
          onChange(index, { net_unit_price: value });
        }}
      />
      <NativeSelect
        size={SIZE}
        label={t("documents.vat")}
        aria-label={named(t("documents.vat"))}
        withAsterisk
        aria-required
        data-path={`${path}.vat_rate_id`}
        data={known ? options : [{ value: "", label: "" }, ...options]}
        value={known ? line.vat_rate_id : ""}
        error={errors.vat_rate_id}
        onChange={(event) => {
          onChange(index, { vat_rate_id: event.currentTarget.value });
        }}
      />
      <div className={classes.amount}>
        <span className={classes.amountLabel}>{t("documents.amount")}</span>
        <span role="group" aria-label={named(t("documents.amount"))}>
          {amount === undefined ? t("documents.noAmount") : <Amount cents={amount} />}
        </span>
      </div>
      <ActionIcon
        className={classes.remove}
        variant="default"
        size="lg"
        aria-label={t("documents.removeLine", { line: number })}
        onClick={() => {
          onRemove(index);
        }}
      >
        <IconTrash size={ICON_SIZE} aria-hidden />
      </ActionIcon>
      {!withReturn || line.product_id === null ? null : (
        <Checkbox
          className={classes.returned}
          size={SIZE}
          label={t("creditNotes.returned")}
          aria-label={named(t("creditNotes.returned"))}
          data-path={`${path}.returned`}
          checked={line.returned ?? false}
          onChange={(event) => {
            onChange(index, { returned: event.currentTarget.checked });
          }}
        />
      )}
      {note === undefined ? null : (
        <Text className={classes.note} size="sm" c="dimmed">
          {note}
        </Text>
      )}
    </li>
  );
};

const sameValues = (left: object, right: object): boolean =>
  Object.keys(left).length === Object.keys(right).length &&
  Object.entries(left).every(([key, value]) => Reflect.get(right, key) === value);

export const LineRow = memo(
  Row,
  (previous, next) =>
    previous.index === next.index &&
    previous.amount === next.amount &&
    previous.note === next.note &&
    previous.withReturn === next.withReturn &&
    previous.rates === next.rates &&
    previous.onChange === next.onChange &&
    previous.onRemove === next.onRemove &&
    JSON.stringify(previous.line) === JSON.stringify(next.line) &&
    sameValues(previous.errors, next.errors),
);
