import { Alert, Button, Group, Stack, Text, VisuallyHidden } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { IconAlertCircle, IconPlus } from "@tabler/icons-react";
import { clsx } from "clsx";
import type { DataTableColumn } from "mantine-datatable";
import { useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import type { components } from "../api/schema";
import { APP_NAME } from "../appName";
import { PROPOSED_DUE_DATE_KEY } from "../invoices/invoice";
import classes from "../ui/cells.module.css";
import type { DefaultableAction, StateFilterValue } from "../ui/defaultable";
import { DefaultableRowActions } from "../ui/DefaultableRowActions";
import { DataTable } from "../ui/DataTable";
import { QueryState } from "../ui/QueryState";
import { StateFilter } from "../ui/StateFilter";
import { StatusBadge } from "../ui/StatusBadge";
import { useRowFocus } from "../ui/useRowFocus";
import { wideScreen } from "../ui/wideScreen";
import { PaymentTermDialog } from "./PaymentTermDialog";
import { PAYMENT_TERM_LIST_KEY } from "./queryKeys";
import { termLength } from "./termLength";
import { usePaymentTerms } from "./usePaymentTerms";
import layout from "../ui/DefaultableList.module.css";

const ICON_SIZE = 18;
type PaymentTerm = components["schemas"]["PaymentTerm"];

type Action = {
  term: PaymentTerm;
  kind: DefaultableAction;
};

export const PaymentTermsPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(
    `${t("settingsPage.tabs.paymentTerms")} · ${t("settingsPage.title")} · ${APP_NAME}`,
  );
  const queryClient = useQueryClient();
  const [filter, setFilter] = useState<StateFilterValue>("active");
  const [editing, setEditing] = useState<{ term: PaymentTerm | null } | null>(null);
  const { fallback, focusRow } = useRowFocus();

  const terms = usePaymentTerms(filter);

  const refresh = async (id: number | null): Promise<void> => {
    queryClient.removeQueries({ queryKey: PAYMENT_TERM_LIST_KEY, type: "inactive" });
    queryClient.removeQueries({ queryKey: PROPOSED_DUE_DATE_KEY });
    await queryClient.invalidateQueries({ queryKey: PAYMENT_TERM_LIST_KEY });
    focusRow(id);
  };

  const action = useMutation({
    mutationFn: async ({ term, kind }: Action) => {
      const { data, response } = await api.POST(`/api/v1/payment-terms/{id}/${kind}`, {
        params: { path: { id: term.id } },
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSettled: (_data, _error, { term }) => refresh(term.id),
  });

  const badge = (term: PaymentTerm): JSX.Element => (
    <StatusBadge
      tone={term.archived ? "neutral" : "success"}
      label={t(term.archived ? "paymentTermsPage.archived" : "paymentTermsPage.active")}
    />
  );

  const columns: DataTableColumn<PaymentTerm>[] = [
    {
      accessor: "description",
      title: t("paymentTermsPage.description"),
      cellsClassName: classes.wrap,
      render: (term) => (
        <Stack gap={4} align="flex-start">
          <Text size="sm">{term.description}</Text>
          {term.default ? <StatusBadge tone="info" label={t("paymentTermsPage.default")} /> : null}
          <Text component="div" hiddenFrom="md">
            {badge(term)}
          </Text>
        </Stack>
      ),
    },
    {
      accessor: "days",
      title: t("paymentTermsPage.due"),
      render: termLength,
    },
    {
      accessor: "archived",
      title: t("paymentTermsPage.status"),
      cellsClassName: layout.status,
      visibleMediaQuery: wideScreen,
      render: badge,
    },
    {
      accessor: "actions",
      cellsClassName: clsx(layout.actions, layout.oneLineWhenLarge),
      title: <VisuallyHidden>{t("table.actions")}</VisuallyHidden>,
      textAlign: "right",
      render: (term) => (
        <DefaultableRowActions
          namespace="paymentTermsPage"
          id={term.id}
          name={term.description}
          archived={term.archived}
          isDefault={term.default}
          pending={
            action.isPending && action.variables.term.id === term.id ? action.variables.kind : null
          }
          onEdit={() => {
            setEditing({ term });
          }}
          onAction={(kind) => {
            action.mutate({ term, kind });
          }}
        />
      ),
    },
  ];

  const refused = Object.values(fieldErrors(action.error));

  return (
    <Stack gap="md" maw="60rem">
      <Group justify="space-between" gap="sm">
        <StateFilter
          namespace="paymentTermsPage"
          value={filter}
          onChange={(value) => {
            action.reset();
            setFilter(value);
          }}
        />
        <Button
          ref={fallback}
          leftSection={<IconPlus size={ICON_SIZE} aria-hidden />}
          onClick={() => {
            setEditing({ term: null });
          }}
        >
          {t("paymentTermsPage.add")}
        </Button>
      </Group>
      {action.isError ? (
        <Alert
          color="red"
          title={action.variables.term.description}
          icon={<IconAlertCircle aria-hidden />}
        >
          {refused.length === 0 ? errorMessage(action.error) : refused.join(" ")}
        </Alert>
      ) : null}
      <QueryState query={terms}>
        {(data) => (
          <DataTable
            columns={columns}
            records={data.items}
            loading={terms.isFetching}
            emptyText={t("paymentTermsPage.empty")}
          />
        )}
      </QueryState>
      {editing === null ? null : (
        <PaymentTermDialog
          term={editing.term}
          onClose={(id) => {
            setEditing(null);
            void refresh(id);
          }}
        />
      )}
    </Stack>
  );
};
