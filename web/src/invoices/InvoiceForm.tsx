import { Alert, Anchor, Button, Group, SimpleGrid, Stack, Text, Textarea } from "@mantine/core";
import { formRootRule } from "@mantine/form";
import type { FormValidateInput } from "@mantine/form";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { useContext, useEffect, useMemo, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { ConfirmButton } from "../ui/ConfirmButton";
import { Link, useNavigate, useSearchParams } from "react-router";
import { api, ApiError } from "../api/client";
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
import { useDocumentForm } from "../documents/useDocumentForm";
import { useDocumentTotals } from "../documents/useDocumentTotals";
import { useRefreshDocuments } from "../documents/useRefreshDocuments";
import { i18n } from "../i18n/i18n";
import { orderNumber } from "../orders/order";
import type { Order } from "../orders/order";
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
import { today } from "../ui/today";
import { useOpenCreated } from "../ui/useOpenCreated";
import { parseWholeNumber } from "../ui/wholeNumber";
import { VAT_RATE_LIST_KEY } from "../vatRates/queryKeys";
import { fromOrderLine, INVOICES_KEY, invoiceNumber } from "./invoice";
import type { Invoice, InvoiceInput } from "./invoice";
import { InvoiceStatusBadge } from "./InvoiceStatusBadge";
import { IssueDialog } from "./IssueDialog";

const NOTES_LENGTH = 2000;
const NOTES_ROWS = 3;
const FIRST_LINE_KEY = "first";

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
  available: ReadonlyMap<number, string>;
  onUnsavedChange: (unsaved: boolean) => void;
};

const rules = (available: ReadonlyMap<number, string>): FormValidateInput<InvoiceValues> => ({
  customer_id: (value) => (value === "" ? i18n.t("fieldErrors.required") : null),
  date: (value) => (value === "" ? i18n.t("fieldErrors.required") : null),
  due_date: (value, values) => {
    if (value === "") {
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

export const InvoiceForm = ({
  invoice,
  query,
  rates,
  order,
  available,
  onUnsavedChange,
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const openCreated = useOpenCreated("/invoices");
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const announce = useContext(AnnounceContext);
  const [params] = useSearchParams();
  const creating = invoice.id === 0;
  const [preselected] = useState(() => {
    const customer = parseWholeNumber(params.get("customer") ?? "") ?? 0;
    return customer > 0 ? String(customer) : "";
  });
  const refresh = useRefreshDocuments();

  const validate = useMemo(() => rules(available), [available]);
  const [issuing, setIssuing] = useState(false);
  const issueTrigger = useRef<Element | null>(null);

  const state = useDocumentForm<InvoiceValues, Invoice>({
    record: invoice,
    query,
    queryKey: ({ id }) => recordKey(INVOICES_KEY, String(id)),
    toValues: (record, keys) =>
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
                    .filter((line) => Number(available.get(line.id)) > 0)
                    .map((line) => fromOrderLine(line, available.get(line.id) ?? "0")),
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
        due_date: values.due_date,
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
  const { form, changeLine, addLine, removeLine } = state;
  const totals = useDocumentTotals(form.values.lines);

  useEffect(() => {
    onUnsavedChange(state.changed);
  }, [onUnsavedChange, state.changed]);

  const customerId = form.values.customer_id === "" ? null : Number(form.values.customer_id);
  const untouchedDue = form.values.due_date === null;
  const askable = untouchedDue && customerId !== null && form.values.date !== "";
  const proposal = useQuery({
    queryKey: ["proposed-due-date", customerId, form.values.date],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/proposed-due-date", {
        params: { query: { customer_id: customerId ?? 0, date: form.values.date } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    enabled: askable,
  });
  const proposed = askable ? proposal.data : undefined;
  let hint: string | undefined;
  if (proposed !== undefined) {
    hint = t(
      proposed.source === "default" ? "invoicesPage.termsDefault" : "invoicesPage.termsCustomer",
      { count: proposed.days },
    );
  } else if (askable) {
    hint = t("invoicesPage.dueOnSave");
  }

  const restored = useRef<number | null>(null);
  const restorations = useRef(0);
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

  const orderPath = order === null ? "/invoices" : `/orders/${String(order.id)}`;
  const leave = async (): Promise<void> => {
    announce(t("invoicesPage.deleted"));
    await navigate(orderPath, { replace: true });
    queryClient.removeQueries({ queryKey: recordKey(INVOICES_KEY, String(invoice.id)) });
    refresh();
  };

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
            badge={<InvoiceStatusBadge status={invoice.status} />}
            open={{
              label: t("issueInvoice.action"),
              onOpen: () => {
                issueTrigger.current = document.activeElement;
                setIssuing(true);
              },
            }}
            actions={[
              {
                name: "delete" as const,
                label: t("invoicesPage.delete"),
                confirm: {
                  title: t("invoicesPage.deleteTitle"),
                  message: t(
                    order === null ? "invoicesPage.deleteFree" : "invoicesPage.deleteMessage",
                  ),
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
        {invoice.status === "draft" || state.superseded !== null ? null : (
          <Alert color="orange" role="alert" icon={<IconAlertTriangle aria-hidden />}>
            <Stack gap="sm" align="flex-start">
              <Text size="sm">{t("invoicesPage.noLongerDraft")}</Text>
              <ConfirmButton
                label={t("common.reload")}
                title={t("recordForm.reloadTitle")}
                message={t("recordForm.reloadMessage")}
                loading={state.reloading}
                onConfirm={() => {
                  void state.reload();
                }}
              />
            </Stack>
          </Alert>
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
                value={form.values.due_date ?? proposed?.due_date ?? ""}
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
                      restorations.current += 1;
                      addLine({
                        ...fromOrderLine(line, available.get(line.id) ?? "0"),
                        key: `restored-${String(restorations.current)}`,
                      });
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
        {issuing ? (
          <IssueDialog
            invoice={invoice}
            query={query}
            onClose={() => {
              setIssuing(false);
              if (issueTrigger.current instanceof HTMLElement) {
                issueTrigger.current.focus();
              }
            }}
            onIssued={async (issued) => {
              await state.adopt(issued);
              refresh();
              announce(t("issueInvoice.done", { number: invoiceNumber(issued) }));
            }}
          />
        ) : null}
      </Stack>
    </>
  );
};
