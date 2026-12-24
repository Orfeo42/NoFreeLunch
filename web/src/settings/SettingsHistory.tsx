import { Stack, Title } from "@mantine/core";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { DataTableColumn } from "mantine-datatable";
import { useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { DataTable } from "../ui/DataTable";
import { DateText } from "../ui/DateText";
import { QueryState } from "../ui/QueryState";
import { SETTING_CHANGES_KEY } from "./queryKeys";
import { settingUnit, settingValueText } from "./settingValue";

const PAGE_SIZE = 20;

type SettingChange = components["schemas"]["SettingChange"];

export const SettingsHistory = (): JSX.Element => {
  const { t } = useTranslation();
  const [page, setPage] = useState(1);
  const changes = useQuery({
    queryKey: [...SETTING_CHANGES_KEY, page],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/settings/changes", {
        params: { query: { page, page_size: PAGE_SIZE } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    placeholderData: keepPreviousData,
  });

  const columns: DataTableColumn<SettingChange>[] = [
    {
      accessor: "changed_at",
      title: t("settingsPage.changedAt"),
      render: (change) => <DateText value={change.changed_at} withTime />,
    },
    {
      accessor: "key",
      title: t("settingsPage.setting"),
      render: (change) => t(`settings.${change.key}.name`),
    },
    {
      accessor: "old_value",
      title: t("settingsPage.oldValue"),
      render: (change) => settingValueText(change.old_value, settingUnit(change.key)),
    },
    {
      accessor: "new_value",
      title: t("settingsPage.newValue"),
      render: (change) => settingValueText(change.new_value, settingUnit(change.key)),
    },
  ];

  return (
    <Stack gap="md" mt="xl">
      <Title order={3}>{t("settingsPage.history")}</Title>
      <QueryState query={changes}>
        {(data) => (
          <DataTable
            columns={columns}
            records={data.items}
            total={data.total}
            page={page}
            pageSize={PAGE_SIZE}
            onPageChange={setPage}
            loading={changes.isFetching}
            emptyText={t("settingsPage.noChanges")}
          />
        )}
      </QueryState>
    </Stack>
  );
};
