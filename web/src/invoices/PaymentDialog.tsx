import { Alert, Button, Group, Stack, Text, TextInput } from "@mantine/core";
import { useForm } from "@mantine/form";
import { useMutation } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconAlertCircle, IconAlertTriangle } from "@tabler/icons-react";
import { useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import { formatAmount } from "../ui/format";
import { GuardedDialog } from "../ui/GuardedDialog";
import { today } from "../ui/today";
import type { Invoice } from "./invoice";
import { amountCents, amountError, amountText, NOTE_LENGTH } from "./paymentAmount";
import { AmountInput, MethodSelect, PastDateInput } from "./paymentFields";

type PaymentInput = components["schemas"]["PaymentInput"];

type PaymentValues = {
  date: string;
  amount_cents: string;
  method: PaymentInput["method"];
  note: string;
};

type Props = {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
  onClose: () => void;
  onRecorded: (changed: Invoice) => Promise<void>;
};

export const PaymentDialog = ({ invoice, query, onClose, onRecorded }: Props): JSX.Element => {
  const { t } = useTranslation();
  const sending = useRef(false);
  const [owedChanged, setOwedChanged] = useState(false);
  const form = useForm<PaymentValues>({
    initialValues: {
      date: today(),
      amount_cents: amountText(invoice.owed_cents),
      method: "bank_transfer",
      note: "",
    },
    validate: {
      amount_cents: amountError,
      date: (value) => (value === "" ? t("fieldErrors.required") : null),
      note: (value) => (value.length > NOTE_LENGTH ? t("fieldErrors.too_long") : null),
    },
  });

  const focusFirst = ([first]: string[]): void => {
    if (first !== undefined) {
      form.getInputNode(first)?.focus();
    }
  };

  const save = useMutation({
    mutationFn: async (sent: { body: PaymentInput; owed: number }) => {
      const { data, response } = await api.POST("/api/v1/invoices/{id}/payments", {
        params: { path: { id: invoice.id } },
        body: sent.body,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: onRecorded,
    onError: async (error, sent) => {
      sending.current = false;
      const errors = fieldErrors(error, {
        amount_cents: { more_than_remaining: t("payments.moreThanOwed") },
        date: { out_of_range: t("stockPage.dateOutOfRange") },
      });
      form.setErrors(errors);
      focusFirst(Object.keys(errors));
      if (error instanceof ApiError && error.problem?.code === "invoice_not_issued") {
        return;
      }
      const { data } = await query.refetch();
      setOwedChanged(data !== undefined && data.owed_cents !== sent.owed);
    },
  });

  const code = save.error instanceof ApiError ? save.error.problem?.code : undefined;
  const rejected = Object.keys(fieldErrors(save.error));
  const general =
    save.isError && (rejected.length === 0 || rejected.some((path) => !(path in form.values)));
  const title = t("payments.record");

  return (
    <GuardedDialog title={title} changed={form.isDirty()} busy={save.isPending} onClose={onClose}>
      <form
        noValidate
        aria-label={title}
        onSubmit={(event) => {
          form.onSubmit(
            (values) => {
              const cents = amountCents(values.amount_cents);
              if (cents === null || sending.current) {
                return;
              }
              sending.current = true;
              setOwedChanged(false);
              save.mutate({
                body: { ...values, amount_cents: cents },
                owed: invoice.owed_cents,
              });
            },
            (errors) => {
              focusFirst(Object.keys(errors));
            },
          )(event);
        }}
      >
        <Stack gap="md">
          <Text size="sm">
            {t("payments.stillOwed", { amount: formatAmount(invoice.owed_cents) })}
          </Text>
          {owedChanged ? (
            <Alert color="orange" role="alert" icon={<IconAlertTriangle aria-hidden />}>
              {t("payments.owedChanged")}
            </Alert>
          ) : null}
          <AmountInput
            {...form.getInputProps("amount_cents")}
            label={t("payments.amount")}
            value={form.values.amount_cents}
            onChange={(value) => {
              form.setFieldValue("amount_cents", value);
            }}
            data-autofocus
            required
          />
          {invoice.owed_cents > 0 && form.values.amount_cents !== amountText(invoice.owed_cents) ? (
            <Group>
              <Button
                variant="subtle"
                size="compact-sm"
                onClick={() => {
                  form.setFieldValue("amount_cents", amountText(invoice.owed_cents));
                  form.clearFieldError("amount_cents");
                }}
              >
                {t("payments.settle")}
              </Button>
            </Group>
          ) : null}
          <PastDateInput
            {...form.getInputProps("date")}
            label={t("payments.date")}
            value={form.values.date}
            onChange={(value) => {
              form.setFieldValue("date", value);
            }}
            required
          />
          <MethodSelect
            {...form.getInputProps("method")}
            label={t("payments.method")}
            first="bank_transfer"
          />
          <TextInput {...form.getInputProps("note")} label={t("payments.note")} />
          {general ? (
            <Alert color="red" role="alert" icon={<IconAlertCircle aria-hidden />}>
              <Stack gap="sm" align="flex-start">
                <Text size="sm">{errorMessage(save.error)}</Text>
                {code === "invoice_not_issued" ? (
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
            <Button type="submit" loading={save.isPending}>
              {t("payments.save")}
            </Button>
          </Group>
        </Stack>
      </form>
    </GuardedDialog>
  );
};
