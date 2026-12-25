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
import { invoiceNumber } from "../invoices/invoice";
import classes from "../ui/cells.module.css";
import type { DefaultableAction, StateFilterValue } from "../ui/defaultable";
import { DefaultableRowActions } from "../ui/DefaultableRowActions";
import { DataTable } from "../ui/DataTable";
import { QueryState } from "../ui/QueryState";
import { StateFilter } from "../ui/StateFilter";
import { StatusBadge } from "../ui/StatusBadge";
import { useRowFocus } from "../ui/useRowFocus";
import { wideScreen } from "../ui/wideScreen";
import { NumberingDialog } from "./NumberingDialog";
import layout from "../ui/DefaultableList.module.css";
import { NUMBERING_LIST_KEY } from "./queryKeys";
import { useNumberings } from "./useNumberings";

const ICON_SIZE = 18;
type Numbering = components["schemas"]["Numbering"];

type Action = {
  numbering: Numbering;
  kind: DefaultableAction;
};

export const NumberingsPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(
    `${t("settingsPage.tabs.numberings")} · ${t("settingsPage.title")} · ${APP_NAME}`,
  );
  const queryClient = useQueryClient();
  const [filter, setFilter] = useState<StateFilterValue>("active");
  const [editing, setEditing] = useState<{ numbering: Numbering | null } | null>(null);
  const { fallback, focusRow } = useRowFocus();

  const numberings = useNumberings(filter, undefined, 0);
  const nameOf = (numbering: Numbering): string =>
    numbering.mark === "" ? t("numberingsPage.standard") : numbering.mark;

  const refresh = async (id: number | null): Promise<void> => {
    await queryClient.invalidateQueries({ queryKey: NUMBERING_LIST_KEY });
    focusRow(id);
  };

  const action = useMutation({
    mutationFn: async ({ numbering, kind }: Action) => {
      const { data, response } = await api.POST(`/api/v1/numberings/{id}/${kind}`, {
        params: { path: { id: numbering.id } },
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSettled: (_data, _error, { numbering }) => refresh(numbering.id),
  });

  const badge = (numbering: Numbering): JSX.Element => (
    <StatusBadge
      tone={numbering.archived ? "neutral" : "success"}
      label={t(numbering.archived ? "numberingsPage.archived" : "numberingsPage.active")}
    />
  );

  const columns: DataTableColumn<Numbering>[] = [
    {
      accessor: "mark",
      title: t("numberingsPage.mark"),
      cellsClassName: classes.wrap,
      render: (numbering) => (
        <Stack gap={4} align="flex-start">
          <Text size="sm">{nameOf(numbering)}</Text>
          {numbering.default ? (
            <StatusBadge tone="info" label={t("numberingsPage.default")} />
          ) : null}
          {numbering.description === "" ? null : (
            <Text size="sm" c="dimmed" hiddenFrom="md">
              {numbering.description}
            </Text>
          )}
          <Text component="div" hiddenFrom="md">
            {badge(numbering)}
          </Text>
        </Stack>
      ),
    },
    {
      accessor: "description",
      title: t("numberingsPage.description"),
      cellsClassName: classes.wrap,
      visibleMediaQuery: wideScreen,
    },
    {
      accessor: "next_number",
      title: t("numberingsPage.nextNumber", { year: numberings.data?.year }),
      textAlign: "right",
      render: (numbering) =>
        invoiceNumber({
          number: numbering.next_number,
          number_mark: numbering.mark,
          year: numberings.data?.year ?? null,
        }),
    },
    {
      accessor: "archived",
      title: t("numberingsPage.status"),
      cellsClassName: layout.status,
      visibleMediaQuery: wideScreen,
      render: badge,
    },
    {
      accessor: "actions",
      cellsClassName: clsx(layout.actions, layout.oneLine),
      title: <VisuallyHidden>{t("table.actions")}</VisuallyHidden>,
      textAlign: "right",
      render: (numbering) => (
        <DefaultableRowActions
          namespace="numberingsPage"
          id={numbering.id}
          name={nameOf(numbering)}
          archived={numbering.archived}
          isDefault={numbering.default}
          pending={
            action.isPending && action.variables.numbering.id === numbering.id
              ? action.variables.kind
              : null
          }
          onEdit={() => {
            setEditing({ numbering });
          }}
          onAction={(kind) => {
            action.mutate({ numbering, kind });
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
          namespace="numberingsPage"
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
            setEditing({ numbering: null });
          }}
        >
          {t("numberingsPage.add")}
        </Button>
      </Group>
      {action.isError ? (
        <Alert
          color="red"
          title={nameOf(action.variables.numbering)}
          icon={<IconAlertCircle aria-hidden />}
        >
          {refused.length === 0 ? errorMessage(action.error) : refused.join(" ")}
        </Alert>
      ) : null}
      <QueryState query={numberings}>
        {(data) => (
          <DataTable
            columns={columns}
            records={data.items}
            loading={numberings.isFetching}
            emptyText={t("numberingsPage.empty")}
          />
        )}
      </QueryState>
      {editing === null ? null : (
        <NumberingDialog
          numbering={editing.numbering}
          onClose={(id) => {
            setEditing(null);
            void refresh(id);
          }}
        />
      )}
    </Stack>
  );
};
