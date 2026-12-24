import { Alert, Button, Group, SegmentedControl, Stack, Text, VisuallyHidden } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { IconAlertCircle, IconPlus } from "@tabler/icons-react";
import type { DataTableColumn } from "mantine-datatable";
import { useEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import type { components } from "../api/schema";
import { APP_NAME } from "../appName";
import { ConfirmButton } from "../ui/ConfirmButton";
import { DataTable } from "../ui/DataTable";
import { formatPercentage } from "../ui/format";
import { QueryState } from "../ui/QueryState";
import { StatusBadge } from "../ui/StatusBadge";
import { VAT_RATE_LIST_KEY } from "./queryKeys";
import { VatRateDialog } from "./VatRateDialog";
import classes from "./VatRatesPage.module.css";

const ICON_SIZE = 18;
const FILTERS = [
  { value: "active", key: "filterActive" },
  { value: "archived", key: "filterArchived" },
  { value: "all", key: "filterAll" },
] as const;

type VatRate = components["schemas"]["VatRate"];

type Filter = (typeof FILTERS)[number]["value"];

type Action = {
  rate: VatRate;
  path: "/api/v1/vat-rates/{id}/archive" | "/api/v1/vat-rates/{id}/restore";
};

export const VatRatesPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("settingsPage.tabs.vatRates")} · ${t("settingsPage.title")} · ${APP_NAME}`);
  const queryClient = useQueryClient();
  const [filter, setFilter] = useState<Filter>("active");
  const [editing, setEditing] = useState<{ rate: VatRate | null } | null>(null);
  const [focused, setFocused] = useState<{ id: number | null } | null>(null);
  const add = useRef<HTMLButtonElement>(null);

  const rates = useQuery({
    queryKey: [...VAT_RATE_LIST_KEY, filter],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/vat-rates", {
        params: { query: { status: filter } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    placeholderData: keepPreviousData,
  });

  const refresh = async (id: number | null): Promise<void> => {
    await queryClient.invalidateQueries({ queryKey: VAT_RATE_LIST_KEY });
    setFocused({ id });
  };

  const action = useMutation({
    mutationFn: async ({ rate, path }: Action) => {
      const { data, response } = await api.POST(path, { params: { path: { id: rate.id } } });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSettled: (_data, _error, { rate }) => refresh(rate.id),
  });

  useEffect(() => {
    if (focused === null) {
      return;
    }
    const inRow =
      focused.id === null
        ? null
        : document.querySelector<HTMLButtonElement>(`[data-rate="${String(focused.id)}"] button`);
    (inRow ?? add.current)?.focus();
  }, [focused]);

  const badge = (rate: VatRate): JSX.Element => (
    <StatusBadge
      tone={rate.archived ? "neutral" : "success"}
      label={t(rate.archived ? "vatRatesPage.archived" : "vatRatesPage.active")}
    />
  );

  const columns: DataTableColumn<VatRate>[] = [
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
          {rate.exemption_reason === "" ? null : (
            <Text size="sm" c="dimmed" hiddenFrom="md">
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
      accessor: "exemption_reason",
      title: t("vatRatesPage.exemptionReason"),
      cellsClassName: classes.wrap,
      visibleMediaQuery: (theme) => `(min-width: ${theme.breakpoints.md})`,
    },
    {
      accessor: "archived",
      title: t("vatRatesPage.status"),
      cellsClassName: classes.status,
      visibleMediaQuery: (theme) => `(min-width: ${theme.breakpoints.md})`,
      render: badge,
    },
    {
      accessor: "actions",
      cellsClassName: classes.actions,
      title: <VisuallyHidden>{t("table.actions")}</VisuallyHidden>,
      textAlign: "right",
      render: (rate) => {
        const pending = action.isPending && action.variables.rate.id === rate.id;
        return (
          <Group gap="xs" justify="flex-end" data-rate={rate.id}>
            <Button
              variant="default"
              aria-label={t("vatRatesPage.editOf", { description: rate.description })}
              onClick={() => {
                setEditing({ rate });
              }}
            >
              {t("vatRatesPage.edit")}
            </Button>
            {rate.archived ? (
              <Button
                variant="default"
                loading={pending}
                aria-label={t("vatRatesPage.restoreOf", { description: rate.description })}
                onClick={() => {
                  action.mutate({ rate, path: "/api/v1/vat-rates/{id}/restore" });
                }}
              >
                {t("vatRatesPage.restore")}
              </Button>
            ) : (
              <ConfirmButton
                label={t("vatRatesPage.archive")}
                title={t("vatRatesPage.archiveTitle")}
                message={t("vatRatesPage.archiveMessage", { description: rate.description })}
                loading={pending}
                onConfirm={() => {
                  action.mutate({ rate, path: "/api/v1/vat-rates/{id}/archive" });
                }}
              />
            )}
          </Group>
        );
      },
    },
  ];

  const refused = Object.values(fieldErrors(action.error));

  return (
    <Stack gap="md" maw="60rem">
      <Group justify="space-between" gap="sm">
        <SegmentedControl
          aria-label={t("vatRatesPage.filterLabel")}
          data={FILTERS.map(({ value, key }) => ({ value, label: t(`vatRatesPage.${key}`) }))}
          value={filter}
          onChange={(value) => {
            action.reset();
            setFilter(FILTERS.find((item) => item.value === value)?.value ?? filter);
          }}
        />
        <Button
          ref={add}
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
            total={data.items.length}
            page={1}
            pageSize={Math.max(data.items.length, 1)}
            onPageChange={() => undefined}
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
