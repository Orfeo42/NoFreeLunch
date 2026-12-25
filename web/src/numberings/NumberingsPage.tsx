import { Alert, Button, Group, SegmentedControl, Stack, Text, VisuallyHidden } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { useMutation, useQueryClient } from "@tanstack/react-query";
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
import { invoiceNumber } from "../invoices/invoice";
import classes from "../ui/cells.module.css";
import { ConfirmButton } from "../ui/ConfirmButton";
import { DataTable } from "../ui/DataTable";
import { QueryState } from "../ui/QueryState";
import { StatusBadge } from "../ui/StatusBadge";
import { wideScreen } from "../ui/wideScreen";
import { NumberingDialog } from "./NumberingDialog";
import layout from "./NumberingsPage.module.css";
import { NUMBERING_LIST_KEY } from "./queryKeys";
import { useNumberings } from "./useNumberings";

const ICON_SIZE = 18;
const FILTERS = [
  { value: "active", key: "filterActive" },
  { value: "archived", key: "filterArchived" },
  { value: "all", key: "filterAll" },
] as const;

type Numbering = components["schemas"]["Numbering"];

type Filter = (typeof FILTERS)[number]["value"];

type Action = {
  numbering: Numbering;
  path:
    | "/api/v1/numberings/{id}/archive"
    | "/api/v1/numberings/{id}/restore"
    | "/api/v1/numberings/{id}/default";
};

export const NumberingsPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(
    `${t("settingsPage.tabs.numberings")} · ${t("settingsPage.title")} · ${APP_NAME}`,
  );
  const queryClient = useQueryClient();
  const [filter, setFilter] = useState<Filter>("active");
  const [editing, setEditing] = useState<{ numbering: Numbering | null } | null>(null);
  const [focused, setFocused] = useState<{ id: number | null } | null>(null);
  const add = useRef<HTMLButtonElement>(null);

  const numberings = useNumberings(filter, undefined, 0);
  const nameOf = (numbering: Numbering): string =>
    numbering.mark === "" ? t("numberingsPage.standard") : numbering.mark;

  const refresh = async (id: number | null): Promise<void> => {
    await queryClient.invalidateQueries({ queryKey: NUMBERING_LIST_KEY });
    setFocused({ id });
  };

  const action = useMutation({
    mutationFn: async ({ numbering, path }: Action) => {
      const { data, response } = await api.POST(path, { params: { path: { id: numbering.id } } });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSettled: (_data, _error, { numbering }) => refresh(numbering.id),
  });

  useEffect(() => {
    if (focused === null || document.activeElement?.closest('[role="dialog"]')) {
      return;
    }
    const inRow =
      focused.id === null
        ? null
        : document.querySelector<HTMLButtonElement>(
            `[data-numbering="${String(focused.id)}"] button`,
          );
    (inRow ?? add.current)?.focus();
  }, [focused]);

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
      cellsClassName: layout.actions,
      title: <VisuallyHidden>{t("table.actions")}</VisuallyHidden>,
      textAlign: "right",
      render: (numbering) => {
        const pending = action.isPending && action.variables.numbering.id === numbering.id;
        const name = nameOf(numbering);
        return (
          <Group gap="xs" justify="flex-end" data-numbering={numbering.id}>
            <Button
              variant="default"
              aria-label={t("numberingsPage.editOf", { name })}
              onClick={() => {
                setEditing({ numbering });
              }}
            >
              {t("numberingsPage.edit")}
            </Button>
            {numbering.archived ? (
              <Button
                variant="default"
                loading={pending}
                aria-label={t("numberingsPage.restoreOf", { name })}
                onClick={() => {
                  action.mutate({ numbering, path: "/api/v1/numberings/{id}/restore" });
                }}
              >
                {t("numberingsPage.restore")}
              </Button>
            ) : null}
            {numbering.archived || numbering.default ? null : (
              <Button
                variant="default"
                loading={pending && action.variables.path === "/api/v1/numberings/{id}/default"}
                aria-label={t("numberingsPage.makeDefaultOf", { name })}
                onClick={() => {
                  action.mutate({ numbering, path: "/api/v1/numberings/{id}/default" });
                }}
              >
                {t("numberingsPage.makeDefault")}
              </Button>
            )}
            {numbering.archived || numbering.default ? null : (
              <ConfirmButton
                label={t("numberingsPage.archive")}
                aria-label={t("numberingsPage.archiveOf", { name })}
                title={t("numberingsPage.archiveTitle")}
                message={t("numberingsPage.archiveMessage", { name })}
                loading={pending && action.variables.path === "/api/v1/numberings/{id}/archive"}
                onConfirm={() => {
                  action.mutate({ numbering, path: "/api/v1/numberings/{id}/archive" });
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
          aria-label={t("numberingsPage.filterLabel")}
          data={FILTERS.map(({ value, key }) => ({ value, label: t(`numberingsPage.${key}`) }))}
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
