import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { use } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { useRefreshDocuments } from "../documents/useRefreshDocuments";
import { useStoreDocument } from "../documents/useStoreDocument";
import { AnnounceContext } from "../ui/announce";
import { ConfirmDialog } from "../ui/ConfirmDialog";
import { recordKey } from "../ui/recordState";
import { CancelDialog } from "./CancelDialog";
import { INVOICES_KEY, invoiceNumber } from "./invoice";
import type { Invoice } from "./invoice";
import { IssueDialog } from "./IssueDialog";
import { loadInvoice } from "./loadInvoice";
import { PaymentDialog } from "./PaymentDialog";
import { UseCreditDialog } from "./UseCreditDialog";

export type InvoiceRowAction = "issue" | "record_payment" | "use_credit" | "cancel" | "delete";

type Props = {
  id: number;
  action: InvoiceRowAction;
  onClose: () => void;
};

export const InvoiceRowDialog = ({ id, action, onClose }: Props): JSX.Element | null => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const refresh = useRefreshDocuments();
  const store = useStoreDocument(INVOICES_KEY);
  const announce = use(AnnounceContext);
  const queryKey = recordKey(INVOICES_KEY, String(id));
  const query = useQuery({
    queryKey,
    queryFn: ({ signal }) => loadInvoice(id, signal),
    refetchOnMount: false,
  });
  const remove = useMutation({
    mutationFn: async () => {
      await api.DELETE("/api/v1/invoices/{id}", { params: { path: { id } } });
    },
    onSuccess: () => {
      onClose();
      queryClient.removeQueries({ queryKey });
      refresh();
      announce(t("invoicesPage.deleted"));
    },
    onError: refresh,
  });

  const invoice = query.data;
  if (invoice === undefined) {
    return null;
  }

  const creditNote = invoice.kind === "credit_note";
  const dismiss = (): void => {
    refresh();
    onClose();
  };
  const done = async (changed: Invoice, message: string): Promise<void> => {
    onClose();
    await store(changed);
    announce(message);
  };

  switch (action) {
    case "issue":
      return (
        <IssueDialog
          invoice={invoice}
          query={query}
          onClose={dismiss}
          onIssued={(issued) =>
            done(
              issued,
              t(creditNote ? "creditNotes.issueDone" : "issueInvoice.done", {
                number: invoiceNumber(issued),
              }),
            )
          }
        />
      );
    case "record_payment":
      return (
        <PaymentDialog
          invoice={invoice}
          query={query}
          onClose={dismiss}
          onRecorded={(changed) => done(changed, t("payments.recorded"))}
        />
      );
    case "use_credit":
      return (
        <UseCreditDialog
          invoice={invoice}
          query={query}
          onClose={dismiss}
          onUsed={(changed) => done(changed, t("creditNotes.useDone"))}
        />
      );
    case "cancel":
      return (
        <CancelDialog
          invoice={invoice}
          query={query}
          onClose={dismiss}
          onCancelled={(cancelled) =>
            done(
              cancelled,
              t(creditNote ? "creditNotes.cancelDone" : "cancelInvoice.done", {
                number: invoiceNumber(cancelled),
              }),
            )
          }
        />
      );
    case "delete":
      return (
        <ConfirmDialog
          title={t("invoicesPage.deleteTitle")}
          message={t(
            invoice.order_id === null ? "invoicesPage.deleteFree" : "invoicesPage.deleteMessage",
          )}
          confirmLabel={t("invoicesPage.delete")}
          danger
          busy={remove.isPending}
          failure={remove.error === null ? null : errorMessage(remove.error)}
          onClose={onClose}
          onConfirm={() => {
            remove.mutate();
          }}
        />
      );
  }
};
