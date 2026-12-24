import { Alert, Button, Stack, Text } from "@mantine/core";
import { IconAlertCircle } from "@tabler/icons-react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import { Amount } from "../ui/Amount";
import { formatAmount, formatPercentage } from "../ui/format";
import { TitledCard } from "../ui/TitledCard";
import classes from "./DocumentTotals.module.css";
import type { DocumentTotalsState, Totals } from "./useDocumentTotals";

export const TotalsList = ({ totals }: { totals: Totals }): JSX.Element => {
  const { t } = useTranslation();

  return (
    <dl className={classes.list}>
      <div className={classes.row}>
        <dt>{t("documents.net")}</dt>
        <dd>
          <Amount cents={totals.net_cents} />
        </dd>
      </div>
      {totals.vat_summary.map((rate) => (
        <div key={rate.vat_rate_id} className={classes.row}>
          <dt>
            {t("documents.vatOf", {
              percentage: formatPercentage(rate.percentage),
              description: rate.description,
              taxable: formatAmount(rate.taxable_cents),
            })}
          </dt>
          <dd>
            <Amount cents={rate.vat_cents} />
          </dd>
        </div>
      ))}
      <div className={classes.total}>
        <dt>{t("documents.total")}</dt>
        <dd>
          <Amount cents={totals.gross_cents} />
        </dd>
      </div>
    </dl>
  );
};

export const DocumentTotals = ({
  totals,
  incomplete,
  updating,
  failure,
  retry,
}: DocumentTotalsState): JSX.Element => {
  const { t } = useTranslation();
  const rejected = Object.entries(fieldErrors(failure));
  const notice = (): string | null => {
    if (incomplete) {
      return t("documents.incomplete");
    }
    if (!updating) {
      return null;
    }
    return totals === undefined ? t("documents.calculating") : t("documents.updating");
  };

  return (
    <TitledCard title={t("documents.totals")}>
      <Text role="status" size="sm" c="dimmed">
        {notice()}
      </Text>
      {failure === null ? null : (
        <Alert color="red" icon={<IconAlertCircle aria-hidden />}>
          <Stack gap="sm" align="flex-start">
            {rejected.length === 0 ? <Text size="sm">{errorMessage(failure)}</Text> : null}
            {rejected.map(([path, message]) => (
              <Text key={path} size="sm">
                {t("documents.lineProblem", {
                  line: Number(path.split(".")[1]) + 1,
                  message,
                })}
              </Text>
            ))}
            <Button variant="default" onClick={retry}>
              {t("common.retry")}
            </Button>
          </Stack>
        </Alert>
      )}
      {totals === undefined ? null : (
        <div className={updating ? classes.stale : undefined}>
          <TotalsList totals={totals} />
        </div>
      )}
    </TitledCard>
  );
};
