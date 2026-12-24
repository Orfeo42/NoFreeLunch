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
import { CreditUses } from "./CreditUses";
import { INVOICES_KEY } from "./invoice";
import type { Invoice } from "./invoice";
import { PaymentDialog } from "./PaymentDialog";
import classes from "./Payments.module.css";
import { PaymentStatusBadge } from "./PaymentStatusBadge";
import { UseCreditDialog } from "./UseCreditDialog";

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
  const [using, setUsing] = useState(false);
  const creditNote = invoice.kind === "credit_note";
  const issued = invoice.status === "issued";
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

  const reverseUse = useMutation({
    mutationFn: async (id: number) => {
      const { data, response } = await api.POST("/api/v1/credit-uses/{id}/reverse", {
        params: { path: { id } },
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: async (changed) => {
      await store(changed);
      if (changed.id !== invoice.id) {
        await query.refetch();
      }
      announce(t("creditNotes.reversedDone"));
    },
    onError: () => {
      refresh();
      void query.refetch();
    },
  });
  const failure = reverse.error ?? reverseUse.error;

  return (
    <div ref={element} tabIndex={-1}>
      <TitledCard title={t(creditNote ? "creditNotes.credit" : "payments.title")}>
        {issued ? (
          <Group gap="xl" align="flex-end">
            <dl className={clsx(viewClasses.details, classes.summary)}>
              <div>
                <dt>{t("invoicesPage.total")}</dt>
                <dd>
                  <Amount cents={Math.abs(invoice.gross_cents)} />
                </dd>
              </div>
              {creditNote ? (
                <>
                  <div>
                    <dt>{t("creditNotes.usedAmount")}</dt>
                    <dd>
                      <Amount cents={invoice.credited_cents} />
                    </dd>
                  </div>
                  <div>
                    <dt>{t("creditNotes.leftAmount")}</dt>
                    <dd>
                      <Amount cents={-invoice.owed_cents} />
                    </dd>
                  </div>
                </>
              ) : (
                <>
                  <div>
                    <dt>{t("payments.paidAmount")}</dt>
                    <dd>
                      <Amount cents={invoice.paid_cents} />
                    </dd>
                  </div>
                  {invoice.credit_uses.length === 0 ? null : (
                    <div>
                      <dt>{t("creditNotes.creditedAmount")}</dt>
                      <dd>
                        <Amount cents={invoice.credited_cents} />
                      </dd>
                    </div>
                  )}
                  <div>
                    <dt>{t("payments.owed")}</dt>
                    <dd>
                      <Amount cents={invoice.owed_cents} />
                    </dd>
                  </div>
                </>
              )}
            </dl>
            {invoice.payment_status === null ? null : (
              <PaymentStatusBadge status={invoice.payment_status} kind={invoice.kind} />
            )}
          </Group>
        ) : null}
        {creditNote ? null : invoice.payments.length === 0 ? (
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
        {invoice.credit_uses.length > 0 ? (
          <CreditUses
            invoice={invoice}
            reversing={reverseUse.isPending}
            onReverse={(id) => {
              reverseUse.mutate(id);
            }}
          />
        ) : creditNote ? (
          <Text c="dimmed">{t("creditNotes.noUses")}</Text>
        ) : null}
        {failure === null ? null : (
          <Alert color="red" role="alert" icon={<IconAlertCircle aria-hidden />}>
            {errorMessage(failure)}
          </Alert>
        )}
        {creditNote && issued && invoice.owed_cents < 0 ? (
          <Group>
            <Button
              ref={trigger}
              onClick={() => {
                setUsing(true);
              }}
            >
              {t("creditNotes.useAction")}
            </Button>
          </Group>
        ) : null}
        {!creditNote && issued && invoice.owed_cents > 0 ? (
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
      {using ? (
        <UseCreditDialog
          invoice={invoice}
          query={query}
          onClose={() => {
            setUsing(false);
            focusBack();
          }}
          onUsed={async (changed) => {
            setUsing(false);
            await store(changed);
            announce(t("creditNotes.useDone"));
          }}
        />
      ) : null}
    </div>
  );
};
