import { Menu, Text } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { useId } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { NEW_ID, recordKey } from "../ui/recordState";
import { RowActionsMenu } from "../ui/RowActionsMenu";
import classes from "../ui/RowActionsMenu.module.css";
import { RowMenuState } from "../ui/RowMenuState";
import { CANCEL_BLOCKED_TEXTS, INVOICE_LIST_KEY, INVOICES_KEY, invoiceNumber } from "./invoice";
import type { InvoiceSummary } from "./invoice";
import type { InvoiceRowAction } from "./InvoiceRowDialog";
import { loadInvoice } from "./loadInvoice";

const DANGER = "var(--mantine-color-error)";

type Props = {
  invoice: InvoiceSummary;
  onAction: (id: number, action: InvoiceRowAction) => void;
};

const InvoiceMenuItems = ({ invoice: { id, kind }, onAction }: Props): JSX.Element => {
  const { t } = useTranslation();
  const reason = useId();
  const creditNote = kind === "credit_note";
  const query = useQuery({
    queryKey: recordKey(INVOICES_KEY, String(id)),
    queryFn: ({ signal }) => loadInvoice(id, signal),
    refetchOnMount: "always",
  });

  return (
    <RowMenuState query={query} goneText={t(creditNote ? "creditNotes.gone" : "invoicesPage.gone")}>
      {({ actions, cancel_block, status }) => {
        const blocked = !actions.includes("cancel") && cancel_block !== null;
        const cancelLabel = t(creditNote ? "creditNotes.cancelAction" : "cancelInvoice.action");
        return (
          <>
            <Menu.Item component={Link} to={`/invoices/${String(id)}`}>
              {status === "draft" && actions.includes("edit")
                ? t("invoicesPage.editDraft")
                : t("common.open")}
            </Menu.Item>
            {actions.includes("issue") ? (
              <Menu.Item
                onClick={() => {
                  onAction(id, "issue");
                }}
              >
                {t(creditNote ? "creditNotes.issueAction" : "issueInvoice.action")}
              </Menu.Item>
            ) : null}
            {actions.includes("record_payment") ? (
              <Menu.Item
                onClick={() => {
                  onAction(id, "record_payment");
                }}
              >
                {t("payments.record")}
              </Menu.Item>
            ) : null}
            {actions.includes("use_credit") ? (
              <Menu.Item
                onClick={() => {
                  onAction(id, "use_credit");
                }}
              >
                {t("creditNotes.useAction")}
              </Menu.Item>
            ) : null}
            {actions.includes("create_credit_note") ? (
              <Menu.Item component={Link} to={`/invoices/${NEW_ID}?credit=${String(id)}`}>
                {t("creditNotes.create")}
              </Menu.Item>
            ) : null}
            {blocked || actions.includes("cancel") || actions.includes("delete") ? (
              <Menu.Divider />
            ) : null}
            {actions.includes("cancel") ? (
              <Menu.Item
                c={DANGER}
                onClick={() => {
                  onAction(id, "cancel");
                }}
              >
                {cancelLabel}
              </Menu.Item>
            ) : null}
            {blocked ? (
              <Menu.Item
                className={classes.blocked}
                data-disabled
                closeMenuOnClick={false}
                aria-label={cancelLabel}
                aria-describedby={reason}
              >
                {cancelLabel}
                <Text id={reason} size="sm" className={classes.reason}>
                  {t(CANCEL_BLOCKED_TEXTS[cancel_block])}
                </Text>
              </Menu.Item>
            ) : null}
            {actions.includes("delete") ? (
              <Menu.Item
                c={DANGER}
                onClick={() => {
                  onAction(id, "delete");
                }}
              >
                {t("invoicesPage.delete")}
              </Menu.Item>
            ) : null}
          </>
        );
      }}
    </RowMenuState>
  );
};

export const InvoiceActionsMenu = ({ invoice, onAction }: Props): JSX.Element => {
  const { t } = useTranslation();
  const number = invoiceNumber(invoice);
  const creditNote = invoice.kind === "credit_note";
  let label: string;
  if (number === null) {
    label = t(creditNote ? "creditNotes.rowActionsDraft" : "invoicesPage.rowActionsDraft", {
      name: invoice.customer_name,
    });
  } else {
    label = t(creditNote ? "creditNotes.rowActions" : "invoicesPage.rowActions", { number });
  }

  return (
    <RowActionsMenu
      id={invoice.id}
      label={label}
      listKey={INVOICE_LIST_KEY}
      recordQueryKey={recordKey(INVOICES_KEY, String(invoice.id))}
      shown={{ status: invoice.status, payment_status: invoice.payment_status }}
    >
      <InvoiceMenuItems invoice={invoice} onAction={onAction} />
    </RowActionsMenu>
  );
};
