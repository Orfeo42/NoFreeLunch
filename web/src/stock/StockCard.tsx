import { Alert, Anchor, Button, Group, Stack, Text, Title } from "@mantine/core";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { IconAlertOctagon, IconPlus } from "@tabler/icons-react";
import type { DataTableColumn } from "mantine-datatable";
import { useEffect, useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { invoiceNumber } from "../invoices/invoice";
import classes from "../ui/cells.module.css";
import { DataTable } from "../ui/DataTable";
import { DateText } from "../ui/DateText";
import { formatDateTime, formatQuantity, formatStockQuantity } from "../ui/format";
import { QueryState } from "../ui/QueryState";
import { StatusBadge } from "../ui/StatusBadge";
import { TitledCard } from "../ui/TitledCard";
import { wideScreen } from "../ui/wideScreen";
import { MovementDialog } from "./MovementDialog";
import { STOCK_KEY } from "./queryKeys";

const PAGE_SIZE = 20;
const ICON_SIZE = 18;

type StockMovement = components["schemas"]["StockMovement"];

const RETURN_KINDS: ReadonlySet<StockMovement["kind"]> = new Set(["return", "return_cancelled"]);

type Props = {
  productId: number;
  onUnsavedChange: (unsaved: boolean) => void;
};

export const StockCard = ({ productId, onUnsavedChange }: Props): JSX.Element => {
  const { t } = useTranslation();
  const [page, setPage] = useState(1);
  const [adding, setAdding] = useState(false);
  const [closed, setClosed] = useState<{ saved: boolean } | null>(null);
  const add = useRef<HTMLButtonElement>(null);

  const level = useQuery({
    queryKey: [...STOCK_KEY, "level", productId],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/products/{id}/stock", {
        params: { path: { id: productId } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
  });
  const movements = useQuery({
    queryKey: [...STOCK_KEY, "movements", productId, page],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/products/{id}/stock-movements", {
        params: { path: { id: productId }, query: { page, page_size: PAGE_SIZE } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    placeholderData: keepPreviousData,
  });

  useEffect(() => {
    if (closed !== null) {
      add.current?.focus();
    }
  }, [closed]);

  const columns: DataTableColumn<StockMovement>[] = [
    {
      accessor: "date",
      title: t("stockPage.date"),
      render: (movement) => (
        <Stack gap={4}>
          <DateText value={movement.date} />
          <Text size="xs" c="dimmed">
            {t("stockPage.recordedAt", { when: formatDateTime(movement.recorded_at) })}
          </Text>
        </Stack>
      ),
    },
    {
      accessor: "kind",
      title: t("stockPage.kind"),
      cellsClassName: classes.wrap,
      render: (movement) => (
        <Stack gap={4}>
          <Text size="sm">{t(`stockPage.${movement.kind}`)}</Text>
          {movement.invoice_id === null ||
          movement.invoice_number === null ||
          movement.invoice_year === null ? null : (
            <Anchor component={Link} to={`/invoices/${String(movement.invoice_id)}`} size="sm">
              {t(RETURN_KINDS.has(movement.kind) ? "creditNotes.name" : "invoicesPage.name", {
                number: invoiceNumber({
                  number: movement.invoice_number,
                  number_mark: movement.invoice_number_mark,
                  year: movement.invoice_year,
                }),
              })}
            </Anchor>
          )}
          {movement.reason === "" ? null : (
            <Text size="sm" c="dimmed" hiddenFrom="md">
              {movement.reason}
            </Text>
          )}
        </Stack>
      ),
    },
    {
      accessor: "quantity",
      title: t("stockPage.quantity"),
      textAlign: "right",
      noWrap: true,
      render: (movement) => formatQuantity(movement.quantity),
    },
    {
      accessor: "reason",
      title: t("stockPage.reason"),
      cellsClassName: classes.wrap,
      visibleMediaQuery: wideScreen,
    },
  ];

  return (
    <TitledCard title={t("stockPage.title")}>
      <QueryState query={level}>
        {(data) => (
          <Stack gap="sm">
            <Group gap="sm">
              <Text>
                {t("stockPage.onHand")}:{" "}
                <Text span fw={700}>
                  {formatStockQuantity(data.on_hand, data.unit)}
                </Text>
              </Text>
              {data.below_minimum ? (
                <StatusBadge tone="warning" label={t("stockPage.belowMinimum")} />
              ) : null}
            </Group>
            {Number(data.promised) === 0 ? null : (
              <Group gap="lg">
                <Text>
                  {t("stockPage.promised")}: {formatStockQuantity(data.promised, data.unit)}
                </Text>
                <Text>
                  {t("stockPage.available")}: {formatStockQuantity(data.available, data.unit)}
                </Text>
              </Group>
            )}
            {data.minimum_quantity === null ? null : (
              <Text size="sm" c="dimmed">
                {t("stockPage.minimumQuantity")}:{" "}
                {formatStockQuantity(data.minimum_quantity, data.unit)}
              </Text>
            )}
            {data.below_zero ? (
              <Alert color="red" icon={<IconAlertOctagon aria-hidden />}>
                {t("stockPage.negativeAlert")}
              </Alert>
            ) : null}
          </Stack>
        )}
      </QueryState>
      <Group gap="sm">
        <Button
          ref={add}
          leftSection={<IconPlus size={ICON_SIZE} aria-hidden />}
          disabled={level.data === undefined}
          onClick={() => {
            setClosed(null);
            setAdding(true);
          }}
        >
          {t("stockPage.newMovement")}
        </Button>
        <Text role="status" c="dimmed">
          {closed?.saved === true ? t("stockPage.movementSaved") : null}
        </Text>
      </Group>
      <Title order={4}>{t("stockPage.history")}</Title>
      <QueryState query={movements}>
        {(data) => (
          <DataTable
            columns={columns}
            records={data.items}
            total={data.total}
            page={page}
            pageSize={PAGE_SIZE}
            onPageChange={setPage}
            loading={movements.isFetching}
            emptyText={t("stockPage.noMovements")}
          />
        )}
      </QueryState>
      {adding && level.data !== undefined ? (
        <MovementDialog
          productId={productId}
          unit={level.data.unit}
          onUnsavedChange={onUnsavedChange}
          onClose={() => {
            setAdding(false);
            setClosed({ saved: false });
          }}
          onSaved={() => {
            setPage(1);
            setAdding(false);
            setClosed({ saved: true });
          }}
        />
      ) : null}
    </TitledCard>
  );
};
