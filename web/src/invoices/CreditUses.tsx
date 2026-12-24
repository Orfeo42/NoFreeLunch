import { Anchor } from "@mantine/core";
import clsx from "clsx";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import cardClasses from "../documents/DocumentCard.module.css";
import { Amount } from "../ui/Amount";
import { ConfirmButton } from "../ui/ConfirmButton";
import { DateText } from "../ui/DateText";
import { formatAmount, formatDate } from "../ui/format";
import { StatusBadge } from "../ui/StatusBadge";
import { businessDay } from "../ui/today";
import { invoiceNumber } from "./invoice";
import type { Invoice } from "./invoice";
import classes from "./Payments.module.css";

type Props = {
  invoice: Invoice;
  reversing: boolean;
  onReverse: (id: number) => void;
};

export const CreditUses = ({ invoice, reversing, onReverse }: Props): JSX.Element => {
  const { t } = useTranslation();

  const target = (use: Invoice["credit_uses"][number]): JSX.Element => {
    if (invoice.kind !== "credit_note") {
      return (
        <Anchor component={Link} to={`/invoices/${String(use.credit_note_id)}`}>
          {t("creditNotes.name", {
            number: invoiceNumber({
              number: use.credit_note_number,
              number_mark: use.credit_note_number_mark,
              year: use.credit_note_year,
            }),
          })}
        </Anchor>
      );
    }
    if (use.invoice_id !== null) {
      return (
        <Anchor component={Link} to={`/invoices/${String(use.invoice_id)}`}>
          {t("invoicesPage.name", {
            number: invoiceNumber({
              number: use.invoice_number,
              number_mark: use.invoice_number_mark,
              year: use.invoice_year,
            }),
          })}
        </Anchor>
      );
    }
    return (
      <span>
        {t("creditNotes.refund")}
        {use.method === null ? null : ` · ${t(`payments.${use.method}`)}`}
      </span>
    );
  };

  return (
    <ul className={cardClasses.list} aria-label={t("creditNotes.uses")}>
      {invoice.credit_uses.map((use) => (
        <li key={use.id} className={cardClasses.row}>
          <DateText value={use.date} />
          {target(use)}
          {use.note === "" ? null : <span className={classes.note}>{use.note}</span>}
          {use.reversed_at === null ? null : (
            <StatusBadge
              tone="neutral"
              label={t("payments.reversedOn", {
                day: formatDate(businessDay(new Date(use.reversed_at))),
              })}
            />
          )}
          <span className={clsx(cardClasses.total, use.reversed_at !== null && classes.reversed)}>
            <Amount cents={use.amount_cents} />
          </span>
          {use.reversed_at !== null ? null : (
            <ConfirmButton
              label={t("payments.reverse")}
              aria-label={t("creditNotes.reverseOf", {
                date: formatDate(use.date),
                amount: formatAmount(use.amount_cents),
              })}
              title={t("creditNotes.reverseTitle")}
              message={t("creditNotes.reverseMessage", {
                amount: formatAmount(use.amount_cents),
              })}
              danger
              loading={reversing}
              onConfirm={() => {
                onReverse(use.id);
              }}
            />
          )}
        </li>
      ))}
    </ul>
  );
};
