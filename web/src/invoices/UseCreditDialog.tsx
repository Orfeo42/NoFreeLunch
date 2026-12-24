import {
  Alert,
  Button,
  Group,
  Loader,
  NativeSelect,
  Radio,
  Stack,
  Text,
  TextInput,
} from "@mantine/core";
import { useForm } from "@mantine/form";
import { useMutation, useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconAlertCircle, IconAlertTriangle } from "@tabler/icons-react";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import { formatAmount, formatDate } from "../ui/format";
import { GuardedDialog } from "../ui/GuardedDialog";
import { QueryState } from "../ui/QueryState";
import { today } from "../ui/today";
import { INVOICE_LIST_KEY, invoiceNumber } from "./invoice";
import type { Invoice, InvoiceSummary } from "./invoice";
import { amountCents, amountError, amountText, NOTE_LENGTH } from "./paymentAmount";
import { AmountInput, MethodSelect, PastDateInput } from "./paymentFields";
import type { PaymentMethod } from "./paymentFields";

const LISTED = 100;
const RELOADING_CODES = ["invoice_not_issued", "not_a_credit_note", "not_an_invoice"] as const;

type CreditUseInput = components["schemas"]["CreditUseInput"];
type Target = "invoice" | "refund";

type CreditUseValues = {
  target: Target;
  invoice_id: string;
  date: string;
  amount_cents: string;
  method: PaymentMethod;
  note: string;
};

type Props = {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
  onClose: () => void;
  onUsed: (changed: Invoice) => Promise<void>;
};

const largest = (credit: number, items: InvoiceSummary[], id: string): string => {
  const chosen = items.find((item) => String(item.id) === id);
  return amountText(chosen === undefined ? credit : Math.min(credit, chosen.owed_cents));
};

export const UseCreditDialog = ({ invoice, query, onClose, onUsed }: Props): JSX.Element => {
  const { t } = useTranslation();
  const sending = useRef(false);
  const [changed, setChanged] = useState(false);
  const credit = -invoice.owed_cents;
  const owed = useQuery({
    queryKey: [...INVOICE_LIST_KEY, "owed", invoice.customer_id],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/invoices", {
        params: {
          query: {
            customer_id: invoice.customer_id,
            kind: "invoice",
            payment_status: "owed",
            sort: "due_date",
            direction: "asc",
            page_size: LISTED,
          },
        },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    gcTime: 0,
  });
  const items = owed.data?.items ?? [];
  const form = useForm<CreditUseValues>({
    initialValues: {
      target: "invoice",
      invoice_id: "",
      date: today(),
      amount_cents: "",
      method: "bank_transfer",
      note: "",
    },
    validate: {
      amount_cents: amountError,
      date: (value) => (value === "" ? t("fieldErrors.required") : null),
      note: (value) => (value.length > NOTE_LENGTH ? t("fieldErrors.too_long") : null),
    },
  });

  const propose = useEffectEvent((offered: InvoiceSummary[]) => {
    const first =
      offered.find((item) => item.id === invoice.credited_invoice?.id) ?? offered[0] ?? null;
    const id = first === null ? "" : String(first.id);
    form.initialize({
      ...form.getValues(),
      target: first === null ? "refund" : "invoice",
      invoice_id: id,
      amount_cents: largest(credit, offered, id),
    });
  });
  useEffect(() => {
    if (owed.data !== undefined) {
      propose(owed.data.items);
    }
  }, [owed.data]);

  const focusAmount = useEffectEvent(() => {
    form.getInputNode("amount_cents")?.focus();
  });
  useEffect(() => {
    if (form.initialized) {
      focusAmount();
    }
  }, [form.initialized]);

  const choose = (target: Target, id: string): void => {
    form.setFieldValue("target", target);
    form.setFieldValue("invoice_id", id);
    form.setFieldValue("amount_cents", largest(credit, items, target === "refund" ? "" : id));
    form.clearFieldError("amount_cents");
    form.clearFieldError("invoice_id");
  };

  const focusFirst = ([first]: string[]): void => {
    if (first !== undefined) {
      form.getInputNode(first)?.focus();
    }
  };

  const save = useMutation({
    mutationFn: async (sent: { body: CreditUseInput; credit: number; owed: number | null }) => {
      const { data, response } = await api.POST("/api/v1/invoices/{id}/credit-uses", {
        params: { path: { id: invoice.id } },
        body: sent.body,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: onUsed,
    onError: async (error, sent) => {
      sending.current = false;
      const errors = fieldErrors(error, {
        amount_cents: { more_than_remaining: t("creditNotes.moreThanUsable") },
        date: { out_of_range: t("creditNotes.beforeNote") },
      });
      form.setErrors(errors);
      focusFirst(Object.keys(errors));
      const [record, listed] = await Promise.all([query.refetch(), owed.refetch()]);
      const chosen = listed.data?.items.find((item) => item.id === sent.body.invoice_id);
      setChanged(
        (record.data !== undefined && -record.data.owed_cents !== sent.credit) ||
          (sent.owed !== null && listed.data !== undefined && chosen?.owed_cents !== sent.owed),
      );
      if (sent.owed !== null && listed.data !== undefined && chosen === undefined) {
        const next = listed.data.items[0];
        form.setFieldValue("target", next === undefined ? "refund" : "invoice");
        form.setFieldValue("invoice_id", next === undefined ? "" : String(next.id));
      }
    },
  });

  const code = save.error instanceof ApiError ? save.error.problem?.code : undefined;
  const rejected = Object.keys(fieldErrors(save.error));
  const general =
    save.isError && (rejected.length === 0 || rejected.some((path) => !(path in form.values)));
  const title = t("creditNotes.useAction");
  const refunding = form.values.target === "refund";
  const ready = owed.data !== undefined && form.initialized;

  return (
    <GuardedDialog title={title} changed={form.isDirty()} busy={save.isPending} onClose={onClose}>
      <form
        noValidate
        aria-label={title}
        onSubmit={(event) => {
          form.onSubmit(
            (values) => {
              const cents = amountCents(values.amount_cents);
              if (cents === null || sending.current || !ready) {
                return;
              }
              sending.current = true;
              setChanged(false);
              const chosen = refunding
                ? undefined
                : items.find((item) => String(item.id) === values.invoice_id);
              save.mutate({
                body: {
                  invoice_id: chosen?.id ?? null,
                  date: values.date,
                  amount_cents: cents,
                  method: refunding ? values.method : null,
                  note: values.note,
                },
                credit,
                owed: chosen?.owed_cents ?? null,
              });
            },
            (errors) => {
              focusFirst(Object.keys(errors));
            },
          )(event);
        }}
      >
        <Stack gap="md">
          <Text size="sm">{t("creditNotes.creditLeft", { amount: formatAmount(credit) })}</Text>
          {changed ? (
            <Alert color="orange" role="alert" icon={<IconAlertTriangle aria-hidden />}>
              {t("creditNotes.changed")}
            </Alert>
          ) : null}
          <QueryState query={owed}>
            {(data) =>
              !form.initialized ? (
                <Loader />
              ) : (
                <Stack gap="md">
                  <Radio.Group
                    label={t("creditNotes.useHow")}
                    description={data.items.length === 0 ? t("creditNotes.noOwed") : undefined}
                    value={form.values.target}
                    onChange={(value) => {
                      choose(
                        value === "refund" ? "refund" : "invoice",
                        form.values.invoice_id || String(data.items[0]?.id ?? ""),
                      );
                    }}
                  >
                    <Stack gap="xs" mt="xs">
                      <Radio
                        value="invoice"
                        label={t("creditNotes.useOnInvoice")}
                        disabled={data.items.length === 0}
                      />
                      <Radio value="refund" label={t("creditNotes.useRefund")} />
                    </Stack>
                  </Radio.Group>
                  {refunding ? null : (
                    <NativeSelect
                      {...form.getInputProps("invoice_id")}
                      label={t("creditNotes.useInvoice")}
                      description={
                        data.total > data.items.length
                          ? t("creditNotes.firstShown", { count: data.items.length })
                          : undefined
                      }
                      data={data.items.map((item) => ({
                        value: String(item.id),
                        label:
                          item.due_date === null
                            ? t("creditNotes.undatedInvoiceOption", {
                                number: invoiceNumber(item),
                                amount: formatAmount(item.owed_cents),
                              })
                            : t("creditNotes.invoiceOption", {
                                number: invoiceNumber(item),
                                date: formatDate(item.due_date),
                                amount: formatAmount(item.owed_cents),
                              }),
                      }))}
                      onChange={(event) => {
                        choose("invoice", event.currentTarget.value);
                      }}
                    />
                  )}
                  <AmountInput
                    {...form.getInputProps("amount_cents")}
                    label={t("payments.amount")}
                    value={form.values.amount_cents}
                    onChange={(value) => {
                      form.setFieldValue("amount_cents", value);
                    }}
                    required
                  />
                  <PastDateInput
                    {...form.getInputProps("date")}
                    label={t("creditNotes.useDate")}
                    value={form.values.date}
                    onChange={(value) => {
                      form.setFieldValue("date", value);
                    }}
                    required
                  />
                  {refunding ? (
                    <MethodSelect
                      {...form.getInputProps("method")}
                      label={t("payments.method")}
                      first="bank_transfer"
                    />
                  ) : null}
                  <TextInput {...form.getInputProps("note")} label={t("payments.note")} />
                </Stack>
              )
            }
          </QueryState>
          {general ? (
            <Alert color="red" role="alert" icon={<IconAlertCircle aria-hidden />}>
              <Stack gap="sm" align="flex-start">
                <Text size="sm">{errorMessage(save.error)}</Text>
                {RELOADING_CODES.some((item) => item === code) ? (
                  <Button
                    variant="default"
                    onClick={() => {
                      void query.refetch();
                      onClose();
                    }}
                  >
                    {t("common.reload")}
                  </Button>
                ) : null}
              </Stack>
            </Alert>
          ) : null}
          <Group justify="flex-end">
            <Button variant="default" disabled={save.isPending} onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button type="submit" loading={save.isPending} disabled={!ready}>
              {t("creditNotes.useSave")}
            </Button>
          </Group>
        </Stack>
      </form>
    </GuardedDialog>
  );
};
