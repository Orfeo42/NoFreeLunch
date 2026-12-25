import { Alert, Anchor, Stack } from "@mantine/core";
import { useQueryClient } from "@tanstack/react-query";
import { IconAlertTriangle } from "@tabler/icons-react";
import { use } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router";
import { api } from "../api/client";
import { DocumentView } from "../documents/DocumentView";
import { useRefreshDocuments } from "../documents/useRefreshDocuments";
import { AnnounceContext } from "../ui/announce";
import { DateText } from "../ui/DateText";
import { PageHeader } from "../ui/PageHeader";
import { RecordActions } from "../ui/RecordActions";
import { recordKey } from "../ui/recordState";
import { INVOICES_KEY, invoiceNumber } from "./invoice";
import type { Invoice } from "./invoice";
import { InvoiceStatusBadge } from "./InvoiceStatusBadge";

type Props = {
  invoice: Invoice;
  credited: Invoice;
};

export const OrphanCreditDraft = ({ invoice, credited }: Props): JSX.Element => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const refresh = useRefreshDocuments();
  const announce = use(AnnounceContext);
  const originPath = `/invoices/${String(credited.id)}`;

  return (
    <>
      <PageHeader title={t("creditNotes.draftName")} />
      <Stack gap="lg">
        <RecordActions
          state={invoice.status}
          badge={<InvoiceStatusBadge status={invoice.status} />}
          actions={
            invoice.actions.includes("delete")
              ? [
                  {
                    name: "delete" as const,
                    label: t("invoicesPage.delete"),
                    confirm: {
                      title: t("invoicesPage.deleteTitle"),
                      message: t("invoicesPage.deleteFree"),
                      danger: true,
                    },
                  },
                ]
              : []
          }
          unsaved={false}
          blockedText={t("archive.blocked")}
          send={async () => {
            await api.DELETE("/api/v1/invoices/{id}", { params: { path: { id: invoice.id } } });
          }}
          onDone={async () => {
            announce(t("invoicesPage.deleted"));
            await navigate(originPath, { replace: true });
            queryClient.removeQueries({ queryKey: recordKey(INVOICES_KEY, String(invoice.id)) });
            refresh();
          }}
        />
        <Alert color="orange" role="alert" icon={<IconAlertTriangle aria-hidden />}>
          {t("creditNotes.invoiceCancelled")}
        </Alert>
        <DocumentView
          details={[
            { label: t("invoicesPage.customer"), value: invoice.customer_name },
            { label: t("invoicesPage.date"), value: <DateText value={invoice.date} /> },
            {
              label: t("creditNotes.invoice"),
              value: (
                <Anchor component={Link} to={originPath}>
                  {t("invoicesPage.name", { number: invoiceNumber(credited) })}
                </Anchor>
              ),
            },
          ]}
          lines={invoice.lines}
          totals={invoice.totals}
          grossCents={Math.abs(invoice.gross_cents)}
          notes={invoice.notes}
        />
      </Stack>
    </>
  );
};
