import { Anchor, Stack, Text } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import clsx from "clsx";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api, ApiError } from "../api/client";
import cardClasses from "../documents/DocumentCard.module.css";
import viewClasses from "../documents/DocumentView.module.css";
import { Amount } from "../ui/Amount";
import { DateText } from "../ui/DateText";
import { QueryState } from "../ui/QueryState";
import { TitledCard } from "../ui/TitledCard";
import { INVOICE_LIST_KEY, invoiceNumber } from "./invoice";
import classes from "./Payments.module.css";
import { PaymentStatusBadge } from "./PaymentStatusBadge";

const SHOWN = 5;

export const CustomerBalance = ({ customerId }: { customerId: number }): JSX.Element => {
  const { t } = useTranslation();
  const balance = useQuery({
    queryKey: [...INVOICE_LIST_KEY, "balance", customerId],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/customers/{id}/balance", {
        params: { path: { id: customerId } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
  });
  const unpaid = useQuery({
    queryKey: [...INVOICE_LIST_KEY, "unpaid", customerId],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/invoices", {
        params: {
          query: {
            customer_id: customerId,
            payment_status: "owed",
            sort: "due_date",
            direction: "asc",
            page_size: SHOWN,
          },
        },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
  });

  return (
    <TitledCard title={t("payments.balance")}>
      <QueryState query={balance}>
        {(data) => (
          <dl className={clsx(viewClasses.details, classes.summary)}>
            <div>
              <dt>{t("payments.invoiced")}</dt>
              <dd>
                <Amount cents={data.invoiced_cents} />
              </dd>
            </div>
            <div>
              <dt>{t("payments.paidAmount")}</dt>
              <dd>
                <Amount cents={data.paid_cents} />
              </dd>
            </div>
            <div>
              <dt>{t("payments.owed")}</dt>
              <dd>
                <Amount cents={data.owed_cents} />
              </dd>
            </div>
            <div>
              <dt>{t("payments.overdueAmount")}</dt>
              <dd>
                <Amount cents={data.overdue_cents} />
              </dd>
            </div>
            {data.credit_cents > 0 ? (
              <div>
                <dt>{t("creditNotes.available")}</dt>
                <dd>
                  <Amount cents={data.credit_cents} />
                </dd>
                <dd>
                  <Anchor
                    component={Link}
                    to={`/invoices?customer_id=${String(customerId)}&kind=credit_note&payment_status=credit_left`}
                  >
                    {t("creditNotes.openCredits")}
                  </Anchor>
                </dd>
              </div>
            ) : null}
          </dl>
        )}
      </QueryState>
      <QueryState query={unpaid}>
        {(data) =>
          data.items.length === 0 ? (
            <Text c="dimmed">{t("payments.nothingOwed")}</Text>
          ) : (
            <Stack gap="sm">
              <ul className={cardClasses.list} aria-label={t("payments.unpaidInvoices")}>
                {data.items.map((invoice) => (
                  <li key={invoice.id} className={cardClasses.row}>
                    <Anchor component={Link} to={`/invoices/${String(invoice.id)}`}>
                      {invoiceNumber(invoice)}
                    </Anchor>
                    {invoice.due_date === null ? null : (
                      <span>
                        {t("invoicesPage.dueDate")}: <DateText value={invoice.due_date} />
                      </span>
                    )}
                    {invoice.payment_status === null ? null : (
                      <PaymentStatusBadge status={invoice.payment_status} kind={invoice.kind} />
                    )}
                    <span className={cardClasses.total}>
                      <Amount cents={invoice.owed_cents} />
                    </span>
                  </li>
                ))}
              </ul>
              <Anchor
                component={Link}
                to={`/invoices?customer_id=${String(customerId)}&payment_status=owed&sort=due_date&direction=asc`}
              >
                {t("payments.allUnpaid", { count: data.total })}
              </Anchor>
            </Stack>
          )
        }
      </QueryState>
    </TitledCard>
  );
};
