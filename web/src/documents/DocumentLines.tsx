import { Button, Group, Stack, Text } from "@mantine/core";
import { IconPlus } from "@tabler/icons-react";
import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef } from "react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { TitledCard } from "../ui/TitledCard";
import { VAT_RATE_LIST_KEY } from "../vatRates/queryKeys";
import { blankLine, LINE_FIELDS, MAX_LINES, priceSignature, pricedLine } from "./documentLine";
import type { LineErrors, LineValues, ManagedVatRate } from "./documentLine";
import classes from "./DocumentLines.module.css";
import { LineRow } from "./LineRow";

const ICON_SIZE = 18;

type Props = {
  lines: LineValues[];
  rates: ManagedVatRate[];
  amounts: ReadonlyMap<string, number>;
  errors: Record<string, ReactNode>;
  notes?: ReadonlyMap<string, string>;
  withReturn?: boolean;
  onChange: (index: number, patch: Partial<LineValues>) => void;
  onAdd?: (line: LineValues) => void;
  onRemove: (index: number) => void;
};

const errorText = (error: ReactNode): string | undefined =>
  typeof error === "string" ? error : undefined;

const lineErrors = (errors: Record<string, ReactNode>, index: number): LineErrors => {
  const path = `lines.${String(index)}`;
  const found: LineErrors = {};
  const whole =
    errorText(errors[path]) ??
    errorText(errors[`${path}.id`]) ??
    errorText(errors[`${path}.order_line_id`]) ??
    errorText(errors[`${path}.credited_line_id`]) ??
    errorText(errors[`${path}.returned`]);
  if (whole !== undefined) {
    found.line = whole;
  }
  for (const field of LINE_FIELDS) {
    const error = errorText(errors[`${path}.${field}`]);
    if (error !== undefined) {
      found[field] = error;
    }
  }
  return found;
};

export const DocumentLines = ({
  lines,
  rates,
  amounts,
  errors,
  notes,
  withReturn = false,
  onChange,
  onAdd,
  onRemove,
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const list = useRef<HTMLDivElement>(null);
  const add = useRef<HTMLButtonElement>(null);
  const target = useRef<number | null>(null);
  const full = lines.length >= MAX_LINES;
  const queryClient = useQueryClient();
  const unlisted = lines
    .flatMap((line) => [line.kept_rate, line.picked_rate])
    .filter((rate) => rate !== null && !rates.some((item) => item.id === rate.id))
    .map((rate) => rate?.id)
    .join();

  useEffect(() => {
    if (unlisted !== "") {
      void queryClient.invalidateQueries({ queryKey: VAT_RATE_LIST_KEY });
    }
  }, [unlisted, queryClient]);

  const remove = useCallback(
    (index: number): void => {
      target.current = index;
      onRemove(index);
    },
    [onRemove],
  );

  useEffect(() => {
    const index = target.current;
    if (index === null) {
      return;
    }
    target.current = null;
    const next = Math.min(index, lines.length - 1);
    const field = list.current?.querySelector<HTMLElement>(
      `[data-path="lines.${String(next)}.description"]`,
    );
    (field ?? add.current ?? list.current)?.focus();
  }, [lines.length]);

  return (
    <TitledCard title={t("documents.lines")}>
      <div
        ref={list}
        className={classes.container}
        data-path={onAdd === undefined ? "lines" : undefined}
        tabIndex={onAdd === undefined ? -1 : undefined}
      >
        <Stack gap="sm">
          {errorText(errors.lines) === undefined ? null : (
            <Text size="sm" c="var(--mantine-color-error)" role="alert">
              {errorText(errors.lines)}
            </Text>
          )}
          {lines.length === 0 ? null : (
            <div className={classes.headings} aria-hidden>
              <span>{t("documents.product")}</span>
              <span>{t("documents.description")} *</span>
              <span>{t("documents.quantity")} *</span>
              <span>{t("documents.unit")}</span>
              <span>{t("documents.price")} *</span>
              <span>{t("documents.vat")} *</span>
              <span className={classes.right}>{t("documents.amount")}</span>
            </div>
          )}
          <ul className={classes.rows}>
            {lines.map((line, index) => {
              const priced = pricedLine(line);
              return (
                <LineRow
                  key={line.key}
                  index={index}
                  line={line}
                  amount={priced === null ? undefined : amounts.get(priceSignature(priced))}
                  rates={rates}
                  errors={lineErrors(errors, index)}
                  note={notes?.get(line.key)}
                  withReturn={withReturn}
                  onChange={onChange}
                  onRemove={remove}
                />
              );
            })}
          </ul>
          {onAdd === undefined ? null : (
            <Group gap="sm">
              <Button
                ref={add}
                variant="default"
                data-path="lines"
                leftSection={<IconPlus size={ICON_SIZE} aria-hidden />}
                disabled={full}
                onClick={() => {
                  target.current = lines.length;
                  onAdd(blankLine(rates));
                }}
              >
                {t("documents.addLine")}
              </Button>
              {full ? (
                <Text size="sm" c="dimmed">
                  {t("documents.limit", { max: MAX_LINES })}
                </Text>
              ) : null}
            </Group>
          )}
        </Stack>
      </div>
    </TitledCard>
  );
};
