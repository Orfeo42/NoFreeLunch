import { Alert, Button, Group, Stack, Text, Textarea } from "@mantine/core";
import { useMutation } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconAlertCircle, IconAlertTriangle } from "@tabler/icons-react";
import { useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import { GuardedDialog } from "../ui/GuardedDialog";
import { invoiceNumber } from "./invoice";
import type { Invoice } from "./invoice";

const REASON_LENGTH = 500;
const REASON_ROWS = 3;
const RELOADING_CODES = [
  "outdated",
  "invoice_not_issued",
  "invoice_has_payments",
  "invoice_credited",
  "credit_used",
] as const;

type Props = {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
  onClose: () => void;
  onCancelled: (cancelled: Invoice) => Promise<void>;
};

export const CancelDialog = ({ invoice, query, onClose, onCancelled }: Props): JSX.Element => {
  const { t } = useTranslation();
  const [reason, setReason] = useState("");
  const [problem, setProblem] = useState<string | null>(null);
  const sending = useRef(false);

  const cancel = useMutation({
    mutationFn: async () => {
      const { data, response } = await api.POST("/api/v1/invoices/{id}/cancel", {
        params: { path: { id: invoice.id } },
        body: { reason: reason.trim(), version: invoice.version },
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: onCancelled,
    onError: (error) => {
      sending.current = false;
      setProblem(fieldErrors(error)["reason"] ?? null);
    },
  });

  const code = cancel.error instanceof ApiError ? cancel.error.problem?.code : undefined;
  const reloading = RELOADING_CODES.some((item) => item === code);
  const general = cancel.isError && !reloading && fieldErrors(cancel.error)["reason"] === undefined;

  const creditNote = invoice.kind === "credit_note";
  const title = t(creditNote ? "creditNotes.cancelTitle" : "cancelInvoice.title");
  const origin = invoice.credited_invoice;
  let message = t("cancelInvoice.message");
  if (creditNote) {
    message =
      origin === null
        ? t("creditNotes.cancelMessageFree")
        : t("creditNotes.cancelMessage", { number: invoiceNumber(origin) });
  }

  return (
    <GuardedDialog title={title} changed={reason !== ""} busy={cancel.isPending} onClose={onClose}>
      <form
        noValidate
        aria-label={title}
        onSubmit={(event) => {
          event.preventDefault();
          if (sending.current) {
            return;
          }
          if (reason.trim() === "") {
            setProblem(t("fieldErrors.required"));
          } else {
            setProblem(null);
            sending.current = true;
            cancel.mutate();
          }
        }}
      >
        <Stack>
          <Text size="sm">{message}</Text>
          <Textarea
            label={t("cancelInvoice.reason")}
            value={reason}
            onChange={(event) => {
              setReason(event.currentTarget.value);
              setProblem(null);
            }}
            maxLength={REASON_LENGTH}
            autosize
            minRows={REASON_ROWS}
            error={problem}
            data-autofocus
            required
          />
          {reloading ? (
            <Alert color="orange" role="alert" icon={<IconAlertTriangle aria-hidden />}>
              <Stack gap="sm" align="flex-start">
                <Text size="sm">{errorMessage(cancel.error)}</Text>
                <Button
                  variant="default"
                  loading={query.isFetching}
                  onClick={() => {
                    void query.refetch().then(({ isError }) => {
                      if (!isError) {
                        onClose();
                      }
                    });
                  }}
                >
                  {t("common.reload")}
                </Button>
              </Stack>
            </Alert>
          ) : null}
          {general ? (
            <Alert color="red" role="alert" icon={<IconAlertCircle aria-hidden />}>
              {fieldErrors(cancel.error, {
                lines: { stock_too_low: t("creditNotes.returnedGone") },
              })["lines"] ?? errorMessage(cancel.error)}
            </Alert>
          ) : null}
          <Group justify="flex-end">
            <Button variant="default" disabled={cancel.isPending} onClick={onClose}>
              {t(creditNote ? "creditNotes.keep" : "cancelInvoice.keep")}
            </Button>
            <Button type="submit" color="red.9" loading={cancel.isPending}>
              {t(creditNote ? "creditNotes.cancelAction" : "cancelInvoice.action")}
            </Button>
          </Group>
        </Stack>
      </form>
    </GuardedDialog>
  );
};
