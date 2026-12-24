import { Anchor, Button, Group, SimpleGrid, Stack, Text, Textarea } from "@mantine/core";
import { formRootRule } from "@mantine/form";
import type { FormValidateInput } from "@mantine/form";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link, useLocation, useNavigate, useSearchParams } from "react-router";
import { api, ApiError } from "../api/client";
import { CUSTOMERS_KEY } from "../customers/customer";
import { loadCustomer } from "../customers/loadCustomer";
import { CustomerPicker } from "../documents/CustomerPicker";
import {
  blankLine,
  fromDocumentLine,
  lineRules,
  MAX_LINES,
  QUANTITY_DECIMALS,
  toLineInput,
} from "../documents/documentLine";
import type { LineValues, VatRate } from "../documents/documentLine";
import { DocumentLines } from "../documents/DocumentLines";
import { DocumentTotals } from "../documents/DocumentTotals";
import { useDocumentTotals } from "../documents/useDocumentTotals";
import { useRefreshDocuments } from "../documents/useRefreshDocuments";
import { i18n } from "../i18n/i18n";
import { orderNumber } from "../orders/order";
import type { Order } from "../orders/order";
import { useSettings } from "../settings/useSettings";
import { AnnounceContext } from "../ui/announce";
import { DateInput } from "../ui/DateInput";
import { parseDecimal } from "../ui/decimal";
import { formatStockQuantity } from "../ui/format";
import { HINT_BELOW } from "../ui/hintBelow";
import { PageHeader } from "../ui/PageHeader";
import { RecordActions } from "../ui/RecordActions";
import { RecordForm } from "../ui/RecordForm";
import { recordKey } from "../ui/recordState";
import { TitledCard } from "../ui/TitledCard";
import { addDays, today } from "../ui/today";
import { useOpenCreated } from "../ui/useOpenCreated";
import { useRecordForm } from "../ui/useRecordForm";
import { parseWholeNumber } from "../ui/wholeNumber";
import { VAT_RATE_LIST_KEY } from "../vatRates/queryKeys";
import { availableQuantity, fromOrderLine, INVOICES_KEY } from "./invoice";
import type { Invoice, InvoiceInput } from "./invoice";
import { InvoiceStatusBadge } from "./InvoiceStatusBadge";

const NOTES_LENGTH = 2000;
const NOTES_ROWS = 3;
const FIRST_LINE_KEY = "first";
const TERMS_SETTING = "payment_terms_days";

type InvoiceValues = {
  customer_id: string;
  date: string;
  due_date: string | null;
  notes: string;
  lines: LineValues[];
};

type Props = {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
  rates: VatRate[];
  order: Order | null;
};

const rules = (
  termsKnown: boolean,
  available: ReadonlyMap<number, string>,
): FormValidateInput<InvoiceValues> => ({
  customer_id: (value) => (value === "" ? i18n.t("fieldErrors.required") : null),
  date: (value) => (value === "" ? i18n.t("fieldErrors.required") : null),
  due_date: (value, values) => {
    if (value === "" || (value === null && !termsKnown)) {
      return i18n.t("fieldErrors.required");
    }
    return value !== null && value < values.date ? i18n.t("invoicesPage.dueBeforeDate") : null;
  },
  notes: (value) => (value.length > NOTES_LENGTH ? i18n.t("fieldErrors.too_long") : null),
  lines: {
    [formRootRule]: (value: LineValues[]) =>
      value.length === 0 ? i18n.t("documents.linesRequired") : null,
    ...lineRules,
    quantity: (value: string, values: InvoiceValues, path: string): string | null => {
      const invalid = lineRules.quantity(value);
      if (invalid !== null) {
        return invalid;
      }
      const source = values.lines[Number(path.split(".")[1])]?.order_line_id ?? null;
      const limit = source === null ? undefined : available.get(source);
      const quantity = parseDecimal(value, QUANTITY_DECIMALS, i18n.resolvedLanguage ?? "it");
      return limit !== undefined && Number(quantity) > Number(limit)
        ? i18n.t("fieldErrors.more_than_remaining")
        : null;
    },
  },
});

export const InvoiceForm = ({ invoice, query, rates, order }: Props): JSX.Element => {
  const { t } = useTranslation();
  const openCreated = useOpenCreated("/invoices");
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const location = useLocation();
  const announce = useContext(AnnounceContext);
  const [params] = useSearchParams();
  const creating = invoice.id === 0;
  const [entered] = useState(() => location.key === "default");
  const [preselected] = useState(() => {
    const customer = parseWholeNumber(params.get("customer") ?? "") ?? 0;
    return customer > 0 ? String(customer) : "";
  });
  const [keys] = useState(() => new Map<number, string>());
  const refresh = useRefreshDocuments();

  const available = useMemo(
    () => new Map(order?.lines.map((line) => [line.id, availableQuantity(line, invoice)]) ?? []),
    [order, invoice],
  );
  const [termsKnown, setTermsKnown] = useState(false);
  const validate = useMemo(() => rules(termsKnown, available), [termsKnown, available]);

  const state = useRecordForm<InvoiceValues, Invoice>({
    record: invoice,
    query,
    queryKey: ({ id }) => recordKey(INVOICES_KEY, String(id)),
    toValues: (record) =>
      record.id === 0
        ? {
            customer_id: order === null ? preselected : String(order.customer_id),
            date: today(),
            due_date: null,
            notes: "",
            lines:
              order === null
                ? [blankLine(rates, FIRST_LINE_KEY)]
                : order.lines
                    .filter((line) => Number(line.remaining_quantity) > 0)
                    .map((line) => fromOrderLine(line, line.remaining_quantity)),
          }
        : {
            customer_id: String(record.customer_id),
            date: record.date,
            due_date: record.due_date,
            notes: record.notes,
            lines: record.lines.map((line) => ({
              ...fromDocumentLine(line, keys.get(line.id) ?? `line-${String(line.id)}`),
              order_line_id: line.order_line_id,
            })),
          },
    send: async (values, version) => {
      const body: InvoiceInput = {
        order_id: order?.id ?? null,
        customer_id: Number(values.customer_id),
        date: values.date,
        due_date: values.due_date ?? proposed,
        notes: values.notes,
        lines: values.lines.map((line) => ({
          ...toLineInput(line),
          order_line_id: line.order_line_id ?? null,
        })),
        version,
      };
      try {
        const { data, response } = creating
          ? await api.POST("/api/v1/invoices", { body })
          : await api.PUT("/api/v1/invoices/{id}", { params: { path: { id: invoice.id } }, body });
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
        refresh();
        throw error;
      }
    },
    onSaved: (saved) => {
      if (creating) {
        openCreated(saved.id);
      }
      refresh();
    },
    validate,
    errorTexts: { due_date: { invalid: t("invoicesPage.dueBeforeDate") } },
  });
  const { form } = state;
  const { setFieldValue, insertListItem, removeListItem, clearFieldError } = form;
  const totals = useDocumentTotals(form.values.lines);

  const customerId = form.values.customer_id === "" ? null : Number(form.values.customer_id);
  const customer = useQuery({
    queryKey: recordKey(CUSTOMERS_KEY, String(customerId)),
    queryFn: ({ signal }) => loadCustomer(customerId ?? 0, signal),
    enabled: customerId !== null,
  });
  const settings = useSettings();
  const fallback = settings.data?.items.find((item) => item.key === TERMS_SETTING)?.value;
  const own = customer.data?.payment_terms_days;
  const terms =
    own === undefined ? null : (own ?? (typeof fallback === "number" ? fallback : null));
  const proposed =
    terms === null || form.values.date === "" ? "" : addDays(form.values.date, terms);
  if (termsKnown !== (terms !== null)) {
    setTermsKnown(terms !== null);
  }
  const hint =
    form.values.due_date !== null || terms === null
      ? undefined
      : t(own === null ? "invoicesPage.termsDefault" : "invoicesPage.termsCustomer", {
          count: terms,
        });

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

  const restored = useRef<number | null>(null);
  useEffect(() => {
    const index = restored.current;
    if (index === null) {
      return;
    }
    restored.current = null;
    document.querySelector<HTMLElement>(`[data-path="lines.${String(index)}.quantity"]`)?.focus();
  }, [form.values.lines.length]);

  const notes = new Map(
    form.values.lines.flatMap((line) => {
      const source = order?.lines.find((item) => item.id === line.order_line_id);
      if (source === undefined) {
        return [];
      }
      const note = t("invoicesPage.lineRemaining", {
        ordered: formatStockQuantity(source.quantity, source.unit),
        remaining: formatStockQuantity(available.get(source.id) ?? "0", source.unit),
      });
      return [[line.key, note]];
    }),
  );
  const missing =
    order?.lines.filter(
      (line) =>
        Number(available.get(line.id)) > 0 &&
        !form.values.lines.some((item) => item.order_line_id === line.id),
    ) ?? [];

  const remove = async (): Promise<void> => {
    await api.DELETE("/api/v1/invoices/{id}", { params: { path: { id: invoice.id } } });
  };

  const leave = async (): Promise<void> => {
    announce(t("invoicesPage.deleted"));
    if (entered) {
      await navigate(order === null ? "/invoices" : `/orders/${String(order.id)}`, {
        replace: true,
      });
    } else {
      await navigate(-1);
    }
    queryClient.removeQueries({ queryKey: recordKey(INVOICES_KEY, String(invoice.id)) });
    refresh();
  };

  const orderPath = order === null ? "/invoices" : `/orders/${String(order.id)}`;
  const orderLink =
    order === null ? null : (
      <Anchor component={Link} to={orderPath}>
        {t("ordersPage.name", { number: orderNumber(order) })}
      </Anchor>
    );

  return (
    <>
      <PageHeader title={creating ? t("invoicesPage.newDraft") : t("invoicesPage.draftName")} />
      <Stack gap="lg">
        {creating ? null : (
          <RecordActions
            state={invoice.status}
            badge={<InvoiceStatusBadge />}
            actions={[
              {
                name: "delete" as const,
                label: t("invoicesPage.delete"),
                confirm: {
                  title: t("invoicesPage.deleteTitle"),
                  message: t("invoicesPage.deleteMessage"),
                  danger: true,
                },
              },
            ]}
            unsaved={state.changed || state.saving}
            blockedText={t("archive.blocked")}
            send={remove}
            onDone={leave}
          />
        )}
        <RecordForm
          state={state}
          label={t("invoicesPage.formLabel")}
          cancelPath={creating ? orderPath : undefined}
          supersededLink={orderLink}
          reloadable={!creating}
          ready={creating && order !== null}
        >
          <TitledCard title={t("documents.details")}>
            <SimpleGrid cols={{ base: 1, md: 3 }} spacing="md">
              {order === null ? (
                <CustomerPicker
                  label={t("invoicesPage.customer")}
                  required
                  data-path="customer_id"
                  value={customerId}
                  inputWrapperOrder={HINT_BELOW}
                  known={{ id: invoice.customer_id, name: invoice.customer_name }}
                  error={form.errors.customer_id}
                  onChange={(id) => {
                    form.setFieldValue("customer_id", id === null ? "" : String(id));
                  }}
                />
              ) : (
                <div>
                  <Text size="sm" fw={500}>
                    {t("invoicesPage.customer")}
                  </Text>
                  <Text>{order.customer_name}</Text>
                  {orderLink}
                </div>
              )}
              <DateInput
                {...form.getInputProps("date")}
                label={t("invoicesPage.date")}
                value={form.values.date}
                onChange={(value) => {
                  form.setFieldValue("date", value);
                }}
                required
              />
              <DateInput
                {...form.getInputProps("due_date")}
                label={t("invoicesPage.dueDate")}
                description={hint}
                inputWrapperOrder={HINT_BELOW}
                value={form.values.due_date ?? proposed}
                onChange={(value) => {
                  form.setFieldValue("due_date", value);
                }}
                min={form.values.date}
                required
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
          {missing.length === 0 ? null : (
            <TitledCard title={t("invoicesPage.missing")}>
              {missing.map((line) => (
                <Group key={line.id} justify="space-between">
                  <Text>
                    {line.description} (
                    {formatStockQuantity(available.get(line.id) ?? "0", line.unit)})
                  </Text>
                  <Button
                    variant="default"
                    aria-label={t("invoicesPage.restoreOf", { description: line.description })}
                    disabled={form.values.lines.length >= MAX_LINES}
                    onClick={() => {
                      restored.current = form.values.lines.length;
                      addLine(fromOrderLine(line, available.get(line.id) ?? "0"));
                    }}
                  >
                    {t("invoicesPage.restore")}
                  </Button>
                </Group>
              ))}
            </TitledCard>
          )}
          <DocumentTotals {...totals} />
        </RecordForm>
      </Stack>
    </>
  );
};
