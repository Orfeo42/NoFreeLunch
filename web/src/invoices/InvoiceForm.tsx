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
import type { FieldTexts } from "../api/fieldErrors";
import type { components } from "../api/schema";
import { CustomerPicker } from "../documents/CustomerPicker";
import {
  blankLine,
  fromDocumentLine,
  lineRules,
  MAX_LINES,
  QUANTITY_DECIMALS,
  toLineInput,
} from "../documents/documentLine";
import type { LineValues, ManagedVatRate } from "../documents/documentLine";
import { DocumentLines } from "../documents/DocumentLines";
import { DocumentTotals } from "../documents/DocumentTotals";
import { useDocumentForm } from "../documents/useDocumentForm";
import { useDocumentTotals } from "../documents/useDocumentTotals";
import { useRefreshDocuments } from "../documents/useRefreshDocuments";
import { i18n } from "../i18n/i18n";
import { orderNumber } from "../orders/order";
import type { Order } from "../orders/order";
import { termLength } from "../paymentTerms/termLength";
import { AnnounceContext } from "../ui/announce";
import { DateInput } from "../ui/DateInput";
import { parseDecimal } from "../ui/decimal";
import { formatAmount, formatPrice, formatStockQuantity } from "../ui/format";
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
import {
  fromInvoiceLine,
  fromOrderLine,
  INVOICES_KEY,
  invoiceNumber,
  PROPOSED_DUE_DATE_KEY,
} from "./invoice";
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
  rates: ManagedVatRate[];
  order: Order | null;
  available: ReadonlyMap<number, string>;
  creditNote: boolean;
  credited: Invoice | null;
  creditable: components["schemas"]["Creditable"] | null;
  onUnsavedChange: (unsaved: boolean) => void;
};

const rules = (
  available: ReadonlyMap<number, string>,
  returnable: ReadonlyMap<number, string>,
): FormValidateInput<InvoiceValues> => ({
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
      const line = values.lines[Number(path.split(".")[1])];
      const source = line?.order_line_id ?? null;
      const limit = source === null ? undefined : available.get(source);
      const quantity = parseDecimal(value, QUANTITY_DECIMALS, i18n.resolvedLanguage ?? "it");
      if (limit !== undefined && Number(quantity) > Number(limit)) {
        return i18n.t("fieldErrors.more_than_remaining");
      }
      const credited = line?.credited_line_id ?? null;
      const left = credited === null ? undefined : returnable.get(credited);
      return line?.returned === true &&
        line.product_id !== null &&
        left !== undefined &&
        Number(quantity) > Number(left)
        ? i18n.t("creditNotes.moreThanReturnable")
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
  creditNote,
  credited,
  creditable,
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

  const returnable = useMemo(
    () =>
      new Map(creditable?.lines.map((line) => [line.invoice_line_id, line.returnable_quantity])),
    [creditable],
  );
  const validate = useMemo(() => rules(available, returnable), [available, returnable]);
  const creditableLines = new Map(creditable?.lines.map((line) => [line.invoice_line_id, line]));
  const proposable =
    order === null
      ? (credited?.lines ?? []).map((line) => {
          const proposal = creditableLines.get(line.id)?.proposal ?? null;
          return {
            quantity: line.quantity,
            values: fromInvoiceLine(line, proposal),
            addable: proposal !== null,
          };
        })
      : order.lines
          .filter((line) => Number(available.get(line.id)) > 0)
          .map((line) => ({
            quantity: available.get(line.id) ?? "0",
            values: fromOrderLine(line, available.get(line.id) ?? "0"),
            addable: true,
          }));
  const errorTexts: FieldTexts = { due_date: { invalid: t("invoicesPage.dueBeforeDate") } };
  if (creditNote) {
    const above = { more_than_remaining: t("creditNotes.aboveRemaining") };
    errorTexts["lines"] = above;
    for (let index = 0; index < MAX_LINES; index += 1) {
      errorTexts[`lines.${String(index)}.quantity`] = above;
      errorTexts[`lines.${String(index)}.net_unit_price`] =
        credited === null ? above : { ...above, out_of_range: t("creditNotes.abovePrice") };
    }
    if (credited !== null) {
      errorTexts["date"] = { out_of_range: t("creditNotes.beforeInvoice") };
    }
  }
  const [issuing, setIssuing] = useState(false);
  const issueTrigger = useRef<Element | null>(null);

  const state = useDocumentForm<InvoiceValues, Invoice>({
    record: invoice,
    query,
    queryKey: ({ id }) => recordKey(INVOICES_KEY, String(id)),
    toValues: (record, keys) =>
      record.id === 0
        ? {
            customer_id: String(order?.customer_id ?? credited?.customer_id ?? preselected),
            date: today(),
            due_date: null,
            notes: "",
            lines:
              order === null && credited === null
                ? [blankLine(rates, FIRST_LINE_KEY)]
                : proposable.filter((item) => item.addable).map((item) => item.values),
          }
        : {
            customer_id: String(record.customer_id),
            date: record.date,
            due_date: creditNote ? null : record.due_date,
            notes: record.notes,
            lines: record.lines.map((line) => ({
              ...fromDocumentLine(line, keys.get(line.id) ?? `line-${String(line.id)}`),
              order_line_id: line.order_line_id,
              credited_line_id: line.credited_line_id,
              returned: line.returned,
            })),
          },
    send: async (values, version) => {
      const body: InvoiceInput = {
        kind: creditNote ? "credit_note" : "invoice",
        credited_invoice_id: credited?.id ?? null,
        order_id: order?.id ?? null,
        customer_id: Number(values.customer_id),
        date: values.date,
        due_date: values.due_date,
        notes: values.notes,
        lines: values.lines.map((line) => ({
          ...toLineInput(line),
          order_line_id: line.order_line_id ?? null,
          credited_line_id: line.credited_line_id ?? null,
          returned: line.product_id !== null && (line.returned ?? false),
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
        void queryClient.invalidateQueries({ queryKey: [...INVOICES_KEY, "creditable"] });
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
    errorTexts,
  });
  const { form, changeLine, addLine, removeLine } = state;
  const totals = useDocumentTotals(form.values.lines);

  useEffect(() => {
    onUnsavedChange(state.changed);
  }, [onUnsavedChange, state.changed]);

  const customerId = form.values.customer_id === "" ? null : Number(form.values.customer_id);
  const untouchedDue = form.values.due_date === null;
  const askable = !creditNote && untouchedDue && customerId !== null && form.values.date !== "";
  const proposal = useQuery({
    queryKey: [...PROPOSED_DUE_DATE_KEY, customerId, form.values.date],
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
      { length: termLength(proposed) },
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
      const original = credited?.lines.find((item) => item.id === line.credited_line_id);
      if (original !== undefined) {
        const invoiced = t("creditNotes.lineInvoiced", {
          quantity: formatStockQuantity(original.quantity, original.unit),
          price: formatPrice(original.net_unit_price),
        });
        const texts = [invoiced];
        const remaining = creditableLines.get(original.id)?.remaining_net_cents;
        if (remaining !== undefined) {
          texts.push(t("creditNotes.lineCreditable", { amount: formatAmount(remaining) }));
        }
        const left = line.product_id === null ? undefined : returnable.get(original.id);
        if (left !== undefined) {
          texts.push(
            t("creditNotes.lineReturnable", {
              quantity: formatStockQuantity(left, original.unit),
            }),
          );
        }
        return [[line.key, texts.join(" · ")]];
      }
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
  const lineErrors = Object.fromEntries(
    Object.entries(form.errors).map(([path, error]) => {
      const line = form.values.lines[Number(path.split(".")[1])];
      const left = creditableLines.get(line?.credited_line_id ?? 0);
      if (error !== t("creditNotes.aboveRemaining") || line === undefined || left === undefined) {
        return [path, error];
      }
      const amount = formatAmount(left.remaining_net_cents);
      return [
        path,
        line.returned === true && line.product_id !== null
          ? t("creditNotes.leftNetAndPieces", {
              amount,
              quantity: formatStockQuantity(left.returnable_quantity, line.unit),
            })
          : t("creditNotes.leftNet", { amount }),
      ];
    }),
  );
  const missing = proposable.filter(
    ({ values }) =>
      !form.values.lines.some((item) =>
        order === null
          ? item.credited_line_id === values.credited_line_id
          : item.order_line_id === values.order_line_id,
      ),
  );

  const remove = async (): Promise<void> => {
    await api.DELETE("/api/v1/invoices/{id}", { params: { path: { id: invoice.id } } });
  };

  let originPath = credited === null ? "/invoices" : `/invoices/${String(credited.id)}`;
  if (order !== null) {
    originPath = `/orders/${String(order.id)}`;
  }
  const leave = async (): Promise<void> => {
    announce(t("invoicesPage.deleted"));
    await navigate(originPath, { replace: true });
    queryClient.removeQueries({ queryKey: recordKey(INVOICES_KEY, String(invoice.id)) });
    refresh();
  };

  let originName: string | null = null;
  if (order !== null) {
    originName = t("ordersPage.name", { number: orderNumber(order) });
  } else if (credited !== null) {
    originName = t("invoicesPage.name", { number: invoiceNumber(credited) });
  }
  const originLink =
    originName === null ? null : (
      <Anchor component={Link} to={originPath}>
        {originName}
      </Anchor>
    );
  const fixedCustomer = order?.customer_name ?? credited?.customer_name;
  let title = creating ? t("invoicesPage.newDraft") : t("invoicesPage.draftName");
  if (creditNote) {
    title = creating ? t("creditNotes.newTitle") : t("creditNotes.draftName");
  }

  return (
    <>
      <PageHeader title={title} />
      <Stack gap="lg">
        {creating ? null : (
          <RecordActions
            state={invoice.status}
            badge={<InvoiceStatusBadge status={invoice.status} />}
            open={
              invoice.actions.includes("issue")
                ? {
                    label: t(creditNote ? "creditNotes.issueAction" : "issueInvoice.action"),
                    onOpen: () => {
                      issueTrigger.current = document.activeElement;
                      setIssuing(true);
                    },
                  }
                : undefined
            }
            actions={
              invoice.actions.includes("delete")
                ? [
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
                  ]
                : []
            }
            unsaved={state.changed || state.saving}
            blockedText={t("archive.blocked")}
            send={remove}
            onDone={leave}
          />
        )}
        {invoice.status === "draft" || state.superseded !== null ? null : (
          <Alert color="orange" role="alert" icon={<IconAlertTriangle aria-hidden />}>
            <Stack gap="sm" align="flex-start">
              <Text size="sm">
                {t(creditNote ? "creditNotes.noLongerDraft" : "invoicesPage.noLongerDraft")}
              </Text>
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
          cancelPath={creating ? originPath : undefined}
          supersededLink={originLink}
          reloadable={!creating}
          ready={creating && originName !== null}
        >
          <TitledCard title={t("documents.details")}>
            <SimpleGrid cols={{ base: 1, md: creditNote ? 2 : 3 }} spacing="md">
              {fixedCustomer === undefined ? (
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
                  <Text>{fixedCustomer}</Text>
                  {originLink}
                  {creditable === null ? null : (
                    <Text size="sm" c="dimmed">
                      {t("creditNotes.remaining", {
                        amount: formatAmount(creditable.remaining_cents),
                      })}
                    </Text>
                  )}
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
              {creditNote ? null : (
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
              )}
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
            errors={lineErrors}
            notes={notes}
            withReturn={creditNote}
            onChange={changeLine}
            {...(credited === null ? { onAdd: addLine } : {})}
            onRemove={removeLine}
          />
          {missing.length === 0 ? null : (
            <TitledCard title={t(order === null ? "creditNotes.missing" : "invoicesPage.missing")}>
              {missing.map(({ quantity, values, addable }) => (
                <Group key={values.key} justify="space-between">
                  <Text>
                    {values.description} ({formatStockQuantity(quantity, values.unit)})
                  </Text>
                  {addable ? (
                    <Button
                      variant="default"
                      aria-label={t("invoicesPage.restoreOf", { description: values.description })}
                      disabled={form.values.lines.length >= MAX_LINES}
                      onClick={() => {
                        restored.current = form.values.lines.length;
                        restorations.current += 1;
                        addLine({
                          ...values,
                          key: `restored-${String(Date.now())}-${String(restorations.current)}`,
                        });
                      }}
                    >
                      {t("invoicesPage.restore")}
                    </Button>
                  ) : null}
                </Group>
              ))}
            </TitledCard>
          )}
          <DocumentTotals
            {...totals}
            {...(creating || state.changed
              ? {}
              : {
                  totals: invoice.totals ?? undefined,
                  incomplete: false,
                  updating: false,
                  failure: null,
                })}
          />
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
              announce(
                t(creditNote ? "creditNotes.issueDone" : "issueInvoice.done", {
                  number: invoiceNumber(issued),
                }),
              );
            }}
          />
        ) : null}
      </Stack>
    </>
  );
};
