import { Stack, Table, Text } from "@mantine/core";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Amount } from "../ui/Amount";
import { formatPercentage, formatPrice, formatStockQuantity } from "../ui/format";
import { TitledCard } from "../ui/TitledCard";
import type { DocumentLine } from "./documentLine";
import { TotalsList } from "./DocumentTotals";
import classes from "./DocumentView.module.css";
import type { Totals } from "./useDocumentTotals";

type Props = {
  details: { label: string; value: ReactNode }[];
  lines: DocumentLine[];
  totals: Totals;
  notes: string;
  lineNotes?: ReadonlyMap<number, string>;
  grossOnly?: boolean;
};

export const DocumentView = ({
  details,
  lines,
  totals,
  notes,
  lineNotes,
  grossOnly = false,
}: Props): JSX.Element => {
  const { t } = useTranslation();

  return (
    <>
      <TitledCard title={t("documents.details")}>
        <dl className={classes.details}>
          {details.map((detail) => (
            <div key={detail.label}>
              <dt>{detail.label}</dt>
              <dd>{detail.value}</dd>
            </div>
          ))}
        </dl>
      </TitledCard>
      {grossOnly ? (
        <TitledCard title={t("documents.total")}>
          <Stack gap={0} align="flex-start">
            <Text size="xl" fw={700}>
              <Amount cents={totals.gross_cents} />
            </Text>
            <Text size="sm" c="dimmed">
              {t("documents.vatUnspecified")}
            </Text>
          </Stack>
        </TitledCard>
      ) : (
        <>
          <TitledCard title={t("documents.lines")}>
            <div className={classes.container}>
              <Table className={classes.table} aria-label={t("documents.lines")}>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t("documents.product")}</Table.Th>
                    <Table.Th>{t("documents.description")}</Table.Th>
                    <Table.Th className={classes.right}>{t("documents.quantity")}</Table.Th>
                    <Table.Th className={classes.right}>{t("documents.price")}</Table.Th>
                    <Table.Th className={classes.right}>{t("documents.vat")}</Table.Th>
                    <Table.Th className={classes.right}>{t("documents.amount")}</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {lines.map((line) => (
                    <Table.Tr key={line.id}>
                      <Table.Td data-label={t("documents.product")}>{line.product_code}</Table.Td>
                      <Table.Td data-label={t("documents.description")} className={classes.text}>
                        {line.description}
                        {lineNotes?.has(line.id) === true ? (
                          <Text size="sm" c="dimmed">
                            {lineNotes.get(line.id)}
                          </Text>
                        ) : null}
                      </Table.Td>
                      <Table.Td data-label={t("documents.quantity")} className={classes.right}>
                        {formatStockQuantity(line.quantity, line.unit)}
                      </Table.Td>
                      <Table.Td data-label={t("documents.price")} className={classes.right}>
                        {formatPrice(line.net_unit_price)}
                      </Table.Td>
                      <Table.Td data-label={t("documents.vat")} className={classes.right}>
                        {formatPercentage(line.vat_rate.percentage)}
                      </Table.Td>
                      <Table.Td data-label={t("documents.amount")} className={classes.right}>
                        <Amount cents={line.net_cents} />
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </div>
          </TitledCard>
          <TitledCard title={t("documents.totals")}>
            <TotalsList totals={totals} />
          </TitledCard>
        </>
      )}
      {notes === "" ? null : (
        <TitledCard title={t("documents.notes")}>
          <Text className={classes.text}>{notes}</Text>
        </TitledCard>
      )}
    </>
  );
};
