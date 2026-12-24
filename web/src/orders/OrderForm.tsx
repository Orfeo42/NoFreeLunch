import { SimpleGrid, Stack, Text, Textarea } from "@mantine/core";
import { formRootRule } from "@mantine/form";
import type { FormValidateInput } from "@mantine/form";
import { useQueryClient } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router";
import { api, ApiError } from "../api/client";
import { CustomerPicker } from "../documents/CustomerPicker";
import { blankLine, fromDocumentLine, lineRules, toLineInput } from "../documents/documentLine";
import type { LineValues, VatRate } from "../documents/documentLine";
import { DocumentLines } from "../documents/DocumentLines";
import { DocumentTotals } from "../documents/DocumentTotals";
import { DocumentView } from "../documents/DocumentView";
import { useDocumentTotals } from "../documents/useDocumentTotals";
import { i18n } from "../i18n/i18n";
import { STOCK_KEY } from "../stock/queryKeys";
import { DateInput } from "../ui/DateInput";
import { DateText } from "../ui/DateText";
import { PageHeader } from "../ui/PageHeader";
import { RecordActions } from "../ui/RecordActions";
import { RecordForm } from "../ui/RecordForm";
import { recordKey } from "../ui/recordState";
import { TitledCard } from "../ui/TitledCard";
import { today } from "../ui/today";
import { useOpenCreated } from "../ui/useOpenCreated";
import { useRecordForm } from "../ui/useRecordForm";
import { parseWholeNumber } from "../ui/wholeNumber";
import { VAT_RATE_LIST_KEY } from "../vatRates/queryKeys";
import { ORDER_LIST_KEY, ORDERS_KEY, orderNumber } from "./order";
import type { Order, OrderInput } from "./order";
import { OrderStatusBadge } from "./OrderStatusBadge";

const NOTES_LENGTH = 2000;
const NOTES_ROWS = 3;
const FIRST_LINE_KEY = "first";
const HINT_BELOW: ("label" | "input" | "description" | "error")[] = [
  "label",
  "input",
  "description",
  "error",
];

type OrderValues = {
  customer_id: string;
  date: string;
  expected_delivery_date: string;
  notes: string;
  lines: LineValues[];
};

type Props = {
  order: Order;
  query: UseQueryResult<Order>;
  rates: VatRate[];
};

const RULES: FormValidateInput<OrderValues> = {
  customer_id: (value) => (value === "" ? i18n.t("fieldErrors.required") : null),
  date: (value) => (value === "" ? i18n.t("fieldErrors.required") : null),
  expected_delivery_date: (value, values) =>
    value !== "" && value < values.date ? i18n.t("documents.beforeDate") : null,
  notes: (value) => (value.length > NOTES_LENGTH ? i18n.t("fieldErrors.too_long") : null),
  lines: {
    [formRootRule]: (value: LineValues[]) =>
      value.length === 0 ? i18n.t("documents.linesRequired") : null,
    ...lineRules,
  },
};

const toInput = (values: OrderValues, version: number): OrderInput => ({
  customer_id: Number(values.customer_id),
  date: values.date,
  expected_delivery_date:
    values.expected_delivery_date === "" ? null : values.expected_delivery_date,
  notes: values.notes,
  lines: values.lines.map(toLineInput),
  version,
});

export const OrderForm = ({ order, query, rates }: Props): JSX.Element => {
  const { t } = useTranslation();
  const openCreated = useOpenCreated("/orders");
  const queryClient = useQueryClient();
  const [params] = useSearchParams();
  const creating = order.id === 0;
  const [preselected] = useState(() => {
    const customer = parseWholeNumber(params.get("customer") ?? "") ?? 0;
    return customer > 0 ? String(customer) : "";
  });
  const [keys] = useState(() => new Map<number, string>());

  const refresh = (): void => {
    void queryClient.invalidateQueries({ queryKey: ORDER_LIST_KEY });
    void queryClient.invalidateQueries({ queryKey: STOCK_KEY });
  };

  const state = useRecordForm<OrderValues, Order>({
    record: order,
    query,
    queryKey: ({ id }) => recordKey(ORDERS_KEY, String(id)),
    toValues: (record) =>
      record.id === 0
        ? {
            customer_id: preselected,
            date: today(),
            expected_delivery_date: "",
            notes: "",
            lines: [blankLine(rates, FIRST_LINE_KEY)],
          }
        : {
            customer_id: String(record.customer_id),
            date: record.date,
            expected_delivery_date: record.expected_delivery_date ?? "",
            notes: record.notes,
            lines: record.lines.map((line) =>
              fromDocumentLine(line, keys.get(line.id) ?? `line-${String(line.id)}`),
            ),
          },
    send: async (values, version) => {
      const body = toInput(values, version);
      try {
        const { data, response } = creating
          ? await api.POST("/api/v1/orders", { body })
          : await api.PUT("/api/v1/orders/{id}", { params: { path: { id: order.id } }, body });
        if (data === undefined) {
          throw new ApiError(response.status, null);
        }
        values.lines.forEach((line, index) => {
          const stored = data.lines[index];
          if (stored !== undefined) {
            keys.set(stored.id, line.key);
          }
        });
        return data;
      } catch (error: unknown) {
        void queryClient.invalidateQueries({ queryKey: VAT_RATE_LIST_KEY });
        throw error;
      }
    },
    onSaved: (saved) => {
      refresh();
      if (creating) {
        openCreated(saved.id);
      }
    },
    validate: RULES,
    errorTexts: { expected_delivery_date: { invalid: t("documents.beforeDate") } },
  });
  const { form } = state;
  const { setFieldValue, insertListItem, removeListItem, clearFieldError } = form;
  const totals = useDocumentTotals(form.values.lines);

  const changeLine = useCallback(
    (index: number, patch: Partial<LineValues>): void => {
      for (const [field, value] of Object.entries(patch)) {
        setFieldValue(`lines.${String(index)}.${field}`, value);
      }
    },
    [setFieldValue],
  );
  const addLine = useCallback(
    (line: LineValues): void => {
      clearFieldError("lines");
      insertListItem("lines", line);
    },
    [insertListItem, clearFieldError],
  );
  const removeLine = useCallback(
    (index: number): void => {
      clearFieldError("lines");
      removeListItem("lines", index);
    },
    [removeListItem, clearFieldError],
  );

  const readOnly = order.status !== "open" && !state.changed;
  const view = useRef<HTMLDivElement>(null);
  const wasReadOnly = useRef(readOnly);
  useEffect(() => {
    if (readOnly && !wasReadOnly.current && document.activeElement === document.body) {
      document.querySelector("main")?.focus();
    }
    wasReadOnly.current = readOnly;
  }, [readOnly]);

  const cancel = async (): Promise<Order> => {
    const { data, response } = await api.POST("/api/v1/orders/{id}/cancel", {
      params: { path: { id: order.id } },
    });
    if (data === undefined) {
      throw new ApiError(response.status, null);
    }
    return data;
  };

  const actions =
    order.status === "open"
      ? [
          {
            name: "cancel" as const,
            label: t("ordersPage.cancel"),
            confirm: {
              title: t("ordersPage.cancelTitle"),
              message: t("ordersPage.cancelMessage"),
              danger: true,
            },
          },
        ]
      : [];

  return (
    <>
      <PageHeader
        title={
          creating ? t("ordersPage.newOrder") : t("ordersPage.name", { number: orderNumber(order) })
        }
        description={creating ? t("ordersPage.numberLater") : undefined}
      />
      <Stack gap="lg" ref={view}>
        {creating ? null : (
          <RecordActions
            state={order.status}
            badge={<OrderStatusBadge status={order.status} />}
            actions={actions}
            unsaved={state.changed || state.saving}
            blockedText={t("archive.blocked")}
            send={cancel}
            onDone={async (answer) => {
              await state.adopt(answer);
              refresh();
            }}
          />
        )}
        <Text role="status" size="sm">
          {order.status === "cancelled" ? t("ordersPage.cancelledNotice") : null}
        </Text>
        {readOnly ? (
          <DocumentView
            details={[
              { label: t("ordersPage.customer"), value: order.customer_name },
              { label: t("ordersPage.date"), value: <DateText value={order.date} /> },
              ...(order.expected_delivery_date === null
                ? []
                : [
                    {
                      label: t("ordersPage.expected"),
                      value: <DateText value={order.expected_delivery_date} />,
                    },
                  ]),
            ]}
            lines={order.lines}
            totals={order.totals}
            notes={order.notes}
          />
        ) : (
          <RecordForm
            state={state}
            label={t("ordersPage.formLabel")}
            cancelPath={creating ? "/orders" : undefined}
          >
            <TitledCard title={t("documents.details")}>
              <SimpleGrid cols={{ base: 1, md: 3 }} spacing="md">
                <CustomerPicker
                  label={t("ordersPage.customer")}
                  required
                  data-path="customer_id"
                  inputWrapperOrder={HINT_BELOW}
                  value={form.values.customer_id === "" ? null : Number(form.values.customer_id)}
                  knownName={
                    form.values.customer_id === String(order.customer_id)
                      ? order.customer_name
                      : undefined
                  }
                  error={form.errors.customer_id}
                  onChange={(id) => {
                    form.setFieldValue("customer_id", id === null ? "" : String(id));
                  }}
                />
                <DateInput
                  {...form.getInputProps("date")}
                  label={t("ordersPage.date")}
                  value={form.values.date}
                  onChange={(value) => {
                    form.setFieldValue("date", value);
                  }}
                  required
                />
                <DateInput
                  {...form.getInputProps("expected_delivery_date")}
                  label={t("ordersPage.expected")}
                  value={form.values.expected_delivery_date}
                  onChange={(value) => {
                    form.setFieldValue("expected_delivery_date", value);
                  }}
                  min={form.values.date}
                />
              </SimpleGrid>
              <Textarea
                {...form.getInputProps("notes")}
                label={t("documents.notes")}
                autosize
                minRows={NOTES_ROWS}
              />
            </TitledCard>
            <DocumentLines
              lines={form.values.lines}
              rates={rates}
              amounts={totals.amounts}
              errors={form.errors}
              onChange={changeLine}
              onAdd={addLine}
              onRemove={removeLine}
            />
            <DocumentTotals {...totals} />
          </RecordForm>
        )}
      </Stack>
    </>
  );
};
