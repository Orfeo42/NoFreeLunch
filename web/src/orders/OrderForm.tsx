import { SimpleGrid, Stack, Text, Textarea } from "@mantine/core";
import { formRootRule } from "@mantine/form";
import type { FormValidateInput } from "@mantine/form";
import { useQueryClient } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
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
import { useDocumentForm } from "../documents/useDocumentForm";
import { useDocumentTotals } from "../documents/useDocumentTotals";
import { useRefreshDocuments } from "../documents/useRefreshDocuments";
import { i18n } from "../i18n/i18n";
import { OrderInvoices } from "../invoices/OrderInvoices";
import { DateInput } from "../ui/DateInput";
import { DateText } from "../ui/DateText";
import { formatStockQuantity } from "../ui/format";
import { PageHeader } from "../ui/PageHeader";
import { RecordActions } from "../ui/RecordActions";
import { RecordForm } from "../ui/RecordForm";
import { recordKey } from "../ui/recordState";
import { TitledCard } from "../ui/TitledCard";
import { today } from "../ui/today";
import { useOpenCreated } from "../ui/useOpenCreated";
import { parseWholeNumber } from "../ui/wholeNumber";
import { VAT_RATE_LIST_KEY } from "../vatRates/queryKeys";
import { ORDERS_KEY, orderNumber } from "./order";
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

  const refresh = useRefreshDocuments();

  const state = useDocumentForm<OrderValues, Order>({
    record: order,
    query,
    queryKey: ({ id }) => recordKey(ORDERS_KEY, String(id)),
    toValues: (record, keys) =>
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
        return data;
      } catch (error: unknown) {
        void queryClient.invalidateQueries({ queryKey: VAT_RATE_LIST_KEY });
        throw error;
      }
    },
    onSaved: (saved) => {
      if (creating) {
        openCreated(saved.id);
      }
      refresh();
    },
    validate: RULES,
    errorTexts: {
      expected_delivery_date: { invalid: t("documents.beforeDate") },
      customer_id: { in_use: t("ordersPage.customerInUse") },
      lines: { in_use: t("ordersPage.lineInUse") },
    },
  });
  const { form, changeLine, addLine, removeLine } = state;
  const totals = useDocumentTotals(form.values.lines);

  const editable = order.status !== "cancelled" && order.status !== "closed";
  const readOnly = !editable && !state.changed;
  const view = useRef<HTMLDivElement>(null);
  const wasReadOnly = useRef(readOnly);
  useEffect(() => {
    if (readOnly && !wasReadOnly.current && document.activeElement === document.body) {
      document.querySelector("main")?.focus();
    }
    wasReadOnly.current = readOnly;
  }, [readOnly]);

  const changeState = async (action: "cancel" | "close" | "reopen"): Promise<Order> => {
    const { data, response } = await api.POST(`/api/v1/orders/{id}/${action}`, {
      params: { path: { id: order.id } },
    });
    if (data === undefined) {
      throw new ApiError(response.status, null);
    }
    return data;
  };

  const invoiced = order.lines.some((line) => Number(line.invoiced_quantity) > 0);
  const remaining = order.lines.some((line) => Number(line.remaining_quantity) > 0);
  const progress = new Map(
    invoiced
      ? order.lines.map((line) => [
          line.id,
          t("ordersPage.lineProgress", {
            ordered: formatStockQuantity(line.quantity, line.unit),
            invoiced: formatStockQuantity(line.invoiced_quantity, line.unit),
            remaining: formatStockQuantity(line.remaining_quantity, line.unit),
          }),
        ])
      : [],
  );
  const notes = new Map(
    form.values.lines.flatMap((line) => {
      const note = line.id === null ? undefined : progress.get(line.id);
      return note === undefined ? [] : [[line.key, note]];
    }),
  );

  const actions = [
    ...(order.status === "open" || (order.status === "closed" && !invoiced)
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
      : []),
    ...(order.status === "partly_invoiced"
      ? [
          {
            name: "close" as const,
            label: t("ordersPage.close"),
            confirm: {
              title: t("ordersPage.closeTitle"),
              message: t("ordersPage.closeMessage"),
            },
          },
        ]
      : []),
    ...(order.status === "closed"
      ? [{ name: "reopen" as const, label: t("ordersPage.reopen") }]
      : []),
  ];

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
            link={
              editable && remaining
                ? {
                    label: t("ordersPage.createInvoice"),
                    to: `/invoices/new?order=${String(order.id)}`,
                  }
                : undefined
            }
            actions={actions}
            unsaved={state.changed || state.saving}
            blockedText={t("archive.blocked")}
            send={changeState}
            onDone={async (answer) => {
              await state.adopt(answer);
              refresh();
            }}
          />
        )}
        <Text role="status" size="sm">
          {order.status === "cancelled" ? t("ordersPage.cancelledNotice") : null}
          {order.status === "closed" ? t("ordersPage.closedNotice") : null}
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
            lineNotes={progress}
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
                  known={{ id: order.customer_id, name: order.customer_name }}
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
              notes={notes}
              onChange={changeLine}
              onAdd={addLine}
              onRemove={removeLine}
            />
            <DocumentTotals {...totals} />
          </RecordForm>
        )}
        {creating ? null : <OrderInvoices orderId={order.id} />}
      </Stack>
    </>
  );
};
