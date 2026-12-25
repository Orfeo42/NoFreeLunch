import { Alert, Button, Group, NativeSelect, Stack, Text, TextInput } from "@mantine/core";
import { useForm } from "@mantine/form";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { IconAlertCircle } from "@tabler/icons-react";
import { use, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import { amountCents, amountError, NOTE_LENGTH } from "../invoices/paymentAmount";
import { AmountInput, MethodSelect, PastDateInput } from "../invoices/paymentFields";
import type { PaymentMethod } from "../invoices/paymentFields";
import { AnnounceContext } from "../ui/announce";
import { formatPercentage } from "../ui/format";
import { GuardedDialog } from "../ui/GuardedDialog";
import { today } from "../ui/today";
import { useVatRates } from "../vatRates/useVatRates";
import { CASH_RECEIPT_KEY } from "./cashReceipt";

type CashReceiptInput = components["schemas"]["CashReceiptInput"];
type VatRate = components["schemas"]["VatRate"];

type ReceiptValues = {
  date: string;
  gross_cents: string;
  vat_rate_id: string;
  method: PaymentMethod;
  note: string;
};

type Props = {
  onClose: () => void;
};

export const RecordDialog = ({ onClose }: Props): JSX.Element => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const announce = use(AnnounceContext);
  const rates = useVatRates("active");
  const sending = useRef(false);
  const [picked, setPicked] = useState<VatRate | null>(null);
  const form = useForm<ReceiptValues>({
    initialValues: {
      date: today(),
      gross_cents: "",
      vat_rate_id: "",
      method: "cash",
      note: "",
    },
    validate: {
      gross_cents: amountError,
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
    mutationFn: async (body: CashReceiptInput) => {
      const { data, response } = await api.POST("/api/v1/cash-receipts", { body });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: CASH_RECEIPT_KEY });
      announce(t("cashReceipts.recorded"));
      onClose();
    },
    onError: async (error) => {
      sending.current = false;
      const errors = fieldErrors(error, {
        date: { out_of_range: t("stockPage.dateOutOfRange") },
        vat_rate_id: { invalid: t("cashReceipts.rateGone") },
      });
      form.setErrors(errors);
      focusFirst(Object.keys(errors));
      if (errors["vat_rate_id"] !== undefined) {
        await rates.refetch();
      }
    },
  });

  const active: VatRate[] = rates.data?.items ?? [];
  const offered =
    picked === null || active.some((rate) => rate.id === picked.id) ? active : [...active, picked];
  const rejected = Object.keys(fieldErrors(save.error));
  const general =
    save.isError && (rejected.length === 0 || rejected.some((path) => !(path in form.values)));
  const title = t("cashReceipts.record");

  return (
    <GuardedDialog title={title} changed={form.isDirty()} busy={save.isPending} onClose={onClose}>
      <form
        noValidate
        aria-label={title}
        onSubmit={(event) => {
          form.onSubmit(
            (values) => {
              const cents = amountCents(values.gross_cents);
              if (cents === null || sending.current) {
                return;
              }
              sending.current = true;
              save.mutate({
                ...values,
                gross_cents: cents,
                vat_rate_id: values.vat_rate_id === "" ? null : Number(values.vat_rate_id),
              });
            },
            (errors) => {
              focusFirst(Object.keys(errors));
            },
          )(event);
        }}
      >
        <Stack gap="md">
          <Text size="sm">{t("cashReceipts.explanation")}</Text>
          <PastDateInput
            {...form.getInputProps("date")}
            label={t("cashReceipts.date")}
            value={form.values.date}
            onChange={(value) => {
              form.setFieldValue("date", value);
            }}
            required
          />
          <AmountInput
            {...form.getInputProps("gross_cents")}
            label={t("cashReceipts.amount")}
            value={form.values.gross_cents}
            onChange={(value) => {
              form.setFieldValue("gross_cents", value);
            }}
            data-autofocus
            required
          />
          <NativeSelect
            {...form.getInputProps("vat_rate_id")}
            label={t("cashReceipts.vatRate")}
            {...(rates.isError ? { error: t("cashReceipts.ratesUnread") } : {})}
            onChange={(event) => {
              const { value } = event.currentTarget;
              form.setFieldValue("vat_rate_id", value);
              setPicked(offered.find((rate) => String(rate.id) === value) ?? null);
            }}
            data={[
              { value: "", label: t("cashReceipts.noRate") },
              ...offered.map((rate) => ({
                value: String(rate.id),
                label: t(
                  active.includes(rate)
                    ? "productsPage.rateOption"
                    : "productsPage.archivedRateOption",
                  {
                    percentage: formatPercentage(rate.percentage),
                    description: rate.description,
                  },
                ),
              })),
            ]}
          />
          <MethodSelect
            {...form.getInputProps("method")}
            label={t("payments.method")}
            first="cash"
          />
          <TextInput {...form.getInputProps("note")} label={t("payments.note")} />
          {general ? (
            <Alert color="red" role="alert" icon={<IconAlertCircle aria-hidden />}>
              {errorMessage(save.error)}
            </Alert>
          ) : null}
          <Text size="sm" c="dimmed">
            {t("cashReceipts.final")}
          </Text>
          <Group justify="flex-end">
            <Button variant="default" disabled={save.isPending} onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button type="submit" loading={save.isPending}>
              {t("cashReceipts.save")}
            </Button>
          </Group>
        </Stack>
      </form>
    </GuardedDialog>
  );
};
