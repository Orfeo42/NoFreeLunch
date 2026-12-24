import { Alert, Button, Group, Text } from "@mantine/core";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconAlertCircle, IconPlus } from "@tabler/icons-react";
import clsx from "clsx";
import { use, useEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import cardClasses from "../documents/DocumentCard.module.css";
import viewClasses from "../documents/DocumentView.module.css";
import { useRefreshDocuments } from "../documents/useRefreshDocuments";
import { Amount } from "../ui/Amount";
import { AnnounceContext } from "../ui/announce";
import { ConfirmButton } from "../ui/ConfirmButton";
import { DateText } from "../ui/DateText";
import { formatAmount, formatDate } from "../ui/format";
import { recordKey } from "../ui/recordState";
import { StatusBadge } from "../ui/StatusBadge";
import { TitledCard } from "../ui/TitledCard";
import { businessDay } from "../ui/today";
import { INVOICES_KEY } from "./invoice";
import type { Invoice } from "./invoice";
import { PaymentDialog } from "./PaymentDialog";
import classes from "./Payments.module.css";
import { PaymentStatusBadge } from "./PaymentStatusBadge";

const ICON_SIZE = 18;

type Props = {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
};

export const Payments = ({ invoice, query }: Props): JSX.Element => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const refresh = useRefreshDocuments();
  const announce = use(AnnounceContext);
  const [recording, setRecording] = useState(false);
  const element = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const acted = useRef(false);

  const focusBack = (): void => {
    (trigger.current ?? element.current)?.focus();
  };

  useEffect(() => {
    if (acted.current) {
      acted.current = false;
      (trigger.current ?? element.current)?.focus();
    }
  }, [invoice]);

  const store = async (changed: Invoice): Promise<void> => {
    acted.current = true;
    const queryKey = recordKey(INVOICES_KEY, String(changed.id));
    await queryClient.cancelQueries({ queryKey });
    queryClient.setQueryData(queryKey, changed);
    refresh();
  };

  const reverse = useMutation({
    mutationFn: async (id: number) => {
      const { data, response } = await api.POST("/api/v1/payments/{id}/reverse", {
        params: { path: { id } },
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: async (changed) => {
      await store(changed);
      announce(t("payments.reversedDone"));
    },
    onError: () => {
      refresh();
      void query.refetch();
    },
  });

  return (
    <div ref={element} tabIndex={-1}>
      <TitledCard title={t("payments.title")}>
        {invoice.status === "issued" ? (
          <Group gap="xl" align="flex-end">
            <dl className={clsx(viewClasses.details, classes.summary)}>
              <div>
                <dt>{t("invoicesPage.total")}</dt>
                <dd>
                  <Amount cents={invoice.totals.gross_cents} />
                </dd>
              </div>
              <div>
                <dt>{t("payments.paidAmount")}</dt>
                <dd>
                  <Amount cents={invoice.paid_cents} />
                </dd>
              </div>
              <div>
                <dt>{t("payments.owed")}</dt>
                <dd>
                  <Amount cents={invoice.owed_cents} />
                </dd>
              </div>
            </dl>
            {invoice.payment_status === null ? null : (
              <PaymentStatusBadge status={invoice.payment_status} />
            )}
          </Group>
        ) : null}
        {invoice.payments.length === 0 ? (
          <Text c="dimmed">{t("payments.none")}</Text>
        ) : (
          <ul className={cardClasses.list}>
            {invoice.payments.map((payment) => (
              <li key={payment.id} className={cardClasses.row}>
                <DateText value={payment.date} />
                <span>{t(`payments.${payment.method}`)}</span>
                {payment.note === "" ? null : <span className={classes.note}>{payment.note}</span>}
                {payment.reversed_at === null ? null : (
                  <StatusBadge
                    tone="neutral"
                    label={t("payments.reversedOn", {
                      day: formatDate(businessDay(new Date(payment.reversed_at))),
                    })}
                  />
                )}
                <span
                  className={clsx(
                    cardClasses.total,
                    payment.reversed_at !== null && classes.reversed,
                  )}
                >
                  <Amount cents={payment.amount_cents} />
                </span>
                {payment.reversed_at !== null ? null : (
                  <ConfirmButton
                    label={t("payments.reverse")}
                    aria-label={t("payments.reverseOf", {
                      date: formatDate(payment.date),
                      amount: formatAmount(payment.amount_cents),
                    })}
                    title={t("payments.reverseTitle")}
                    message={t("payments.reverseMessage", {
                      amount: formatAmount(payment.amount_cents),
                    })}
                    danger
                    loading={reverse.isPending}
                    onConfirm={() => {
                      reverse.mutate(payment.id);
                    }}
                  />
                )}
              </li>
            ))}
          </ul>
        )}
        {reverse.isError ? (
          <Alert color="red" role="alert" icon={<IconAlertCircle aria-hidden />}>
            {errorMessage(reverse.error)}
          </Alert>
        ) : null}
        {invoice.status === "issued" && invoice.owed_cents > 0 ? (
          <Group>
            <Button
              ref={trigger}
              leftSection={<IconPlus size={ICON_SIZE} aria-hidden />}
              onClick={() => {
                setRecording(true);
              }}
            >
              {t("payments.record")}
            </Button>
          </Group>
        ) : null}
      </TitledCard>
      {recording ? (
        <PaymentDialog
          invoice={invoice}
          query={query}
          onClose={() => {
            setRecording(false);
            focusBack();
          }}
          onRecorded={async (changed) => {
            setRecording(false);
            await store(changed);
            announce(t("payments.recorded"));
          }}
        />
      ) : null}
    </div>
  );
};
