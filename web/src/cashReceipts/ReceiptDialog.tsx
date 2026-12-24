import { Alert, Button, Group, Stack, Text, Textarea } from "@mantine/core";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { IconAlertCircle, IconAlertTriangle } from "@tabler/icons-react";
import { use, useEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import details from "../documents/DocumentView.module.css";
import { AnnounceContext } from "../ui/announce";
import { DateText } from "../ui/DateText";
import { formatAmount, formatDate, formatPercentage } from "../ui/format";
import { GuardedDialog } from "../ui/GuardedDialog";
import { StatusBadge } from "../ui/StatusBadge";
import { businessDay } from "../ui/today";
import { CASH_RECEIPT_KEY } from "./cashReceipt";
import type { CashReceipt } from "./cashReceipt";

const REASON_LENGTH = 500;
const REASON_ROWS = 3;
const LOOKUP_SIZE = 100;

type Props = {
  receipt: CashReceipt;
  onClose: () => void;
};

export const ReceiptDialog = ({ receipt: opened, onClose }: Props): JSX.Element => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const announce = use(AnnounceContext);
  const [cancelling, setCancelling] = useState<boolean | null>(null);
  const [reason, setReason] = useState("");
  const [problem, setProblem] = useState<string | null>(null);
  const sending = useRef(false);
  const reasonField = useRef<HTMLTextAreaElement>(null);
  const cancelButton = useRef<HTMLButtonElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);

  const cancel = useMutation({
    mutationFn: async () => {
      const { data, response } = await api.POST("/api/v1/cash-receipts/{id}/cancel", {
        params: { path: { id: opened.id } },
        body: { reason: reason.trim() },
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: async () => {
      setReason("");
      announce(t("cashReceipts.cancelDone"));
      await queryClient.invalidateQueries({ queryKey: CASH_RECEIPT_KEY });
    },
    onError: async (error) => {
      sending.current = false;
      setProblem(fieldErrors(error)["reason"] ?? null);
      if (error instanceof ApiError && error.problem?.code === "receipt_cancelled") {
        setReason("");
        await queryClient.invalidateQueries({ queryKey: CASH_RECEIPT_KEY });
      }
    },
  });

  const code = cancel.error instanceof ApiError ? cancel.error.problem?.code : undefined;
  const elsewhere = code === "receipt_cancelled";
  const current = useQuery({
    queryKey: [...CASH_RECEIPT_KEY, "cancelled", opened.id],
    enabled: elsewhere,
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/cash-receipts", {
        params: {
          query: {
            status: "cancelled",
            from: opened.date,
            to: opened.date,
            page_size: LOOKUP_SIZE,
          },
        },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data.items.find((item) => item.id === opened.id) ?? null;
    },
  });

  const receipt = cancel.data ?? current.data ?? opened;
  const cancelled = receipt.cancelled_at !== null;
  const finished = cancel.isSuccess || elsewhere;
  const general = cancel.isError && !elsewhere && fieldErrors(cancel.error)["reason"] === undefined;

  useEffect(() => {
    if (cancelling === true) {
      reasonField.current?.focus();
    } else if (cancelling === false) {
      cancelButton.current?.focus();
    }
  }, [cancelling]);
  useEffect(() => {
    if (finished) {
      closeButton.current?.focus();
    }
  }, [finished]);

  return (
    <GuardedDialog
      title={t("cashReceipts.details", { date: formatDate(receipt.date) })}
      changed={reason !== ""}
      busy={cancel.isPending}
      onClose={onClose}
    >
      <Stack gap="md">
        {elsewhere ? (
          <Alert color="orange" role="alert" icon={<IconAlertTriangle aria-hidden />}>
            {errorMessage(cancel.error)}
          </Alert>
        ) : null}
        {current.isError ? (
          <Alert color="red" role="alert" icon={<IconAlertCircle aria-hidden />}>
            {errorMessage(current.error)}
          </Alert>
        ) : null}
        {cancelled ? (
          <Group>
            <StatusBadge label={t("cashReceipts.cancelled")} tone="neutral" />
          </Group>
        ) : null}
        <dl className={details.details}>
          <div>
            <dt>{t("cashReceipts.date")}</dt>
            <dd>
              <DateText value={receipt.date} />
            </dd>
          </div>
          <div>
            <dt>{t("cashReceipts.amount")}</dt>
            <dd>{formatAmount(receipt.gross_cents)}</dd>
          </div>
          <div>
            <dt>{t("payments.method")}</dt>
            <dd>{t(`payments.${receipt.method}`)}</dd>
          </div>
          <div>
            <dt>{t("cashReceipts.vatRate")}</dt>
            <dd>
              {receipt.vat_rate === null
                ? t("cashReceipts.noRate")
                : t("productsPage.rateOption", {
                    percentage: formatPercentage(receipt.vat_rate.percentage),
                    description: receipt.vat_rate.description,
                  })}
            </dd>
          </div>
          {receipt.net_cents === null || receipt.vat_cents === null ? null : (
            <>
              <div>
                <dt>{t("cashReceipts.net")}</dt>
                <dd>{formatAmount(receipt.net_cents)}</dd>
              </div>
              <div>
                <dt>{t("cashReceipts.vat")}</dt>
                <dd>{formatAmount(receipt.vat_cents)}</dd>
              </div>
            </>
          )}
          {receipt.note === "" ? null : (
            <div>
              <dt>{t("payments.note")}</dt>
              <dd className={details.text}>{receipt.note}</dd>
            </div>
          )}
          <div>
            <dt>{t("cashReceipts.recordedAt")}</dt>
            <dd>
              <DateText value={receipt.recorded_at} withTime />
            </dd>
          </div>
          {receipt.cancelled_at === null ? null : (
            <>
              <div>
                <dt>{t("cashReceipts.cancelledOn")}</dt>
                <dd>
                  <DateText value={businessDay(new Date(receipt.cancelled_at))} />
                </dd>
              </div>
              <div>
                <dt>{t("cancelInvoice.reason")}</dt>
                <dd className={details.text}>{receipt.cancel_reason}</dd>
              </div>
            </>
          )}
        </dl>
        {cancelling === true && !cancelled && !elsewhere ? (
          <form
            noValidate
            aria-label={t("cashReceipts.cancel")}
            onSubmit={(event) => {
              event.preventDefault();
              if (sending.current) {
                return;
              }
              if (reason.trim() === "") {
                setProblem(t("fieldErrors.required"));
                reasonField.current?.focus();
              } else {
                setProblem(null);
                sending.current = true;
                cancel.mutate();
              }
            }}
          >
            <Stack gap="md">
              <Text size="sm">{t("cashReceipts.cancelMessage")}</Text>
              <Textarea
                ref={reasonField}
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
                required
              />
              {general ? (
                <Alert color="red" role="alert" icon={<IconAlertCircle aria-hidden />}>
                  {errorMessage(cancel.error)}
                </Alert>
              ) : null}
              <Group justify="flex-end">
                <Button
                  variant="default"
                  disabled={cancel.isPending}
                  onClick={() => {
                    setReason("");
                    setProblem(null);
                    cancel.reset();
                    setCancelling(false);
                  }}
                >
                  {t("cashReceipts.keep")}
                </Button>
                <Button type="submit" color="red.9" loading={cancel.isPending}>
                  {t("cashReceipts.cancel")}
                </Button>
              </Group>
            </Stack>
          </form>
        ) : (
          <Group justify="flex-end">
            {cancelled || elsewhere ? null : (
              <Button
                ref={cancelButton}
                variant="default"
                onClick={() => {
                  setCancelling(true);
                }}
              >
                {t("cashReceipts.cancel")}
              </Button>
            )}
            <Button ref={closeButton} variant="default" onClick={onClose}>
              {t("common.close")}
            </Button>
          </Group>
        )}
      </Stack>
    </GuardedDialog>
  );
};
