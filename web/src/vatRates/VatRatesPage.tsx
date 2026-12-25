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
import classes from "../ui/cells.module.css";
import type { DefaultableAction, StateFilterValue } from "../ui/defaultable";
import { DefaultableRowActions } from "../ui/DefaultableRowActions";
import { DataTable } from "../ui/DataTable";
import { formatPercentage } from "../ui/format";
import { QueryState } from "../ui/QueryState";
import { StateFilter } from "../ui/StateFilter";
import { StatusBadge } from "../ui/StatusBadge";
import { useRowFocus } from "../ui/useRowFocus";
import { wideScreen } from "../ui/wideScreen";
import { VAT_RATE_LIST_KEY } from "./queryKeys";
import { VatRateDialog } from "./VatRateDialog";
import { useVatRates } from "./useVatRates";
import layout from "../ui/DefaultableList.module.css";

const ICON_SIZE = 18;
type ManagedVatRate = components["schemas"]["ManagedVatRate"];

type Action = {
  rate: ManagedVatRate;
  kind: DefaultableAction;
};

export const VatRatesPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("settingsPage.tabs.vatRates")} · ${t("settingsPage.title")} · ${APP_NAME}`);
  const queryClient = useQueryClient();
  const [filter, setFilter] = useState<StateFilterValue>("active");
  const [editing, setEditing] = useState<{ rate: ManagedVatRate | null } | null>(null);
  const { fallback, focusRow } = useRowFocus();

  const rates = useVatRates(filter);

  const refresh = async (id: number | null): Promise<void> => {
    queryClient.removeQueries({ queryKey: VAT_RATE_LIST_KEY, type: "inactive" });
    await queryClient.invalidateQueries({ queryKey: VAT_RATE_LIST_KEY });
    focusRow(id);
  };

  const action = useMutation({
    mutationFn: async ({ rate, kind }: Action) => {
      const { data, response } = await api.POST(`/api/v1/vat-rates/{id}/${kind}`, {
        params: { path: { id: rate.id } },
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSettled: (_data, _error, { rate }) => refresh(rate.id),
  });

  const badge = (rate: ManagedVatRate): JSX.Element => (
    <StatusBadge
      tone={rate.archived ? "neutral" : "success"}
      label={t(rate.archived ? "vatRatesPage.archived" : "vatRatesPage.active")}
    />
  );

  const columns: DataTableColumn<ManagedVatRate>[] = [
    {
      accessor: "percentage",
      title: t("vatRatesPage.percentage"),
      textAlign: "right",
      render: (rate) => formatPercentage(rate.percentage),
    },
    {
      accessor: "description",
      title: t("vatRatesPage.description"),
      cellsClassName: classes.wrap,
      render: (rate) => (
        <Stack gap={4} align="flex-start">
          <Text size="sm">{rate.description}</Text>
          {rate.default ? <StatusBadge tone="info" label={t("vatRatesPage.default")} /> : null}
          {rate.exemption_reason === "" ? null : (
            <Text size="sm" c="dimmed">
              {rate.exemption_reason}
            </Text>
          )}
          <Text component="div" hiddenFrom="md">
            {badge(rate)}
          </Text>
        </Stack>
      ),
    },
    {
      accessor: "archived",
      title: t("vatRatesPage.status"),
      cellsClassName: layout.status,
      visibleMediaQuery: wideScreen,
      render: badge,
    },
    {
      accessor: "actions",
      cellsClassName: clsx(layout.actions, layout.oneLineWhenLarge),
      title: <VisuallyHidden>{t("table.actions")}</VisuallyHidden>,
      textAlign: "right",
      render: (rate) => (
        <DefaultableRowActions
          namespace="vatRatesPage"
          id={rate.id}
          name={rate.description}
          archived={rate.archived}
          isDefault={rate.default}
          pending={
            action.isPending && action.variables.rate.id === rate.id ? action.variables.kind : null
          }
          onEdit={() => {
            setEditing({ rate });
          }}
          onAction={(kind) => {
            action.mutate({ rate, kind });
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
          namespace="vatRatesPage"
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
            setEditing({ rate: null });
          }}
        >
          {t("vatRatesPage.add")}
        </Button>
      </Group>
      {action.isError ? (
        <Alert
          color="red"
          title={action.variables.rate.description}
          icon={<IconAlertCircle aria-hidden />}
        >
          {refused.length === 0 ? errorMessage(action.error) : refused.join(" ")}
        </Alert>
      ) : null}
      <QueryState query={rates}>
        {(data) => (
          <DataTable
            columns={columns}
            records={data.items}
            loading={rates.isFetching}
            emptyText={t("vatRatesPage.empty")}
          />
        )}
      </QueryState>
      {editing === null ? null : (
        <VatRateDialog
          rate={editing.rate}
          onClose={(id) => {
            setEditing(null);
            void refresh(id);
          }}
        />
      )}
    </Stack>
  );
};
