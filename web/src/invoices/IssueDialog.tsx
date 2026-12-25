import { Alert, Anchor, Button, Group, List, NativeSelect, Stack, Text } from "@mantine/core";
import { useMutation, useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconAlertCircle, IconAlertTriangle } from "@tabler/icons-react";
import { useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import classes from "../documents/DocumentView.module.css";
import { Amount } from "../ui/Amount";
import { DateText } from "../ui/DateText";
import { formatAmount, formatStockQuantity } from "../ui/format";
import { GuardedDialog } from "../ui/GuardedDialog";
import { useNumberings } from "../numberings/useNumberings";
import { parseWholeNumber } from "../ui/wholeNumber";
import { WholeNumberInput } from "../ui/WholeNumberInput";
import { INVOICES_KEY, invoiceNumber } from "./invoice";
import type { Invoice } from "./invoice";
import { loadCreditable } from "./loadCreditable";

const MAX_NUMBER = 999999999;
const YEAR_LENGTH = 4;
const NUMBER_LOCATION = "body.number";
const NUMBERING_LOCATION = "body.numbering_id";
const MUST_CHOOSE = "";
const RELOADING_CODES = ["outdated", "invoice_not_draft"] as const;

const COMPANY_TEXTS = {
  "company.name": "issueInvoice.companyName",
  "company.vat_number": "issueInvoice.companyVatNumber",
  "company.address.street": "issueInvoice.street",
  "company.address.postal_code": "issueInvoice.postalCode",
  "company.address.city": "issueInvoice.city",
  "company.address.country": "issueInvoice.country",
} as const;

const CUSTOMER_TEXTS = {
  "customer.name": "issueInvoice.companyName",
  "customer.address.street": "issueInvoice.street",
  "customer.address.postal_code": "issueInvoice.postalCode",
  "customer.address.city": "issueInvoice.city",
  "customer.address.country": "issueInvoice.country",
  "customer.vat_number": "issueInvoice.customerVatNumber",
  "customer.tax_code": "issueInvoice.customerTaxCode",
} as const;

const DATE_LOCATION = "invoice.date";
const STOCK_LOCATION = /^lines\[(\d+)\]\.quantity$/;
const LINE_LOCATION = /^lines\[(\d+)\]\./;

type Props = {
  invoice: Invoice;
  query: UseQueryResult<Invoice>;
  onClose: () => void;
  onIssued: (issued: Invoice) => Promise<void>;
};

export const IssueDialog = ({ invoice, query, onClose, onIssued }: Props): JSX.Element => {
  const { t } = useTranslation();
  const creditNote = invoice.kind === "credit_note";
  const year = Number(invoice.date.slice(0, YEAR_LENGTH));
  const [choice, setChoice] = useState<string | null>(null);
  const [typed, setTyped] = useState<string | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const [numberingProblem, setNumberingProblem] = useState<string | null>(null);
  const sending = useRef(false);
  const numberInput = useRef<HTMLInputElement>(null);
  const numberings = useNumberings("active", year, Infinity);
  const items = numberings.data?.items ?? [];
  const preselected = items.find((item) => item.default);
  const chosen = choice === null ? preselected : items.find((item) => String(item.id) === choice);
  const mark = chosen?.mark ?? "";
  const shortages = useQuery({
    queryKey: [...INVOICES_KEY, "shortages", invoice.id],
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/invoices/{id}/stock-shortages", {
        params: { path: { id: invoice.id } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    enabled: !creditNote,
    gcTime: 0,
  });
  const text = typed ?? (chosen === undefined ? "" : String(chosen.next_number));

  const ahead =
    typed !== null && chosen !== undefined && (parseWholeNumber(typed) ?? 0) > chosen.next_number;

  const issue = useMutation({
    mutationFn: async ({ number, numberingId }: { number: number; numberingId: number }) => {
      const { data, response } = await api.POST("/api/v1/invoices/{id}/issue", {
        params: { path: { id: invoice.id } },
        body: { number, numbering_id: numberingId, version: invoice.version },
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: onIssued,
    onError: (error, sent) => {
      sending.current = false;
      if (error instanceof ApiError) {
        const refused = error.problem?.errors?.find((item) => item.location === NUMBER_LOCATION);
        if (refused !== undefined) {
          setChoice(String(sent.numberingId));
          setTyped(text);
          setProblem(t(`fieldErrors.${refused.code}`));
          if (refused.code === "already_used") {
            void numberings.refetch();
          }
        }
        if (error.problem?.errors?.some((item) => item.location === NUMBERING_LOCATION)) {
          setChoice(MUST_CHOOSE);
          setNumberingProblem(t("issueInvoice.numberingGone"));
          void numberings.refetch();
        }
      }
    },
  });

  const failure = issue.error instanceof ApiError ? issue.error.problem : null;
  const reloading = RELOADING_CODES.some((code) => code === failure?.code);
  const refusals = failure?.errors ?? [];
  const taken = refusals.some(
    (item) => item.location === NUMBER_LOCATION && item.code === "already_used",
  );
  const suggested =
    taken && !numberings.isFetching && !numberings.isError && String(chosen?.next_number) !== text
      ? chosen?.next_number
      : undefined;
  const missing = refusals.filter(
    (item) => item.location !== NUMBER_LOCATION && item.location !== NUMBERING_LOCATION,
  );
  const company = Object.entries(COMPANY_TEXTS).filter(([location]) =>
    missing.some((item) => item.location === location),
  );
  const customer = Object.entries(CUSTOMER_TEXTS).filter(([location]) =>
    missing.some((item) => item.location === location),
  );
  const lateDate = missing.some((item) => item.location === DATE_LOCATION);
  const short = missing.flatMap((item) => {
    const index = STOCK_LOCATION.exec(item.location)?.[1];
    const line = index === undefined ? undefined : invoice.lines[Number(index)];
    return line === undefined || item.code !== "stock_too_low"
      ? []
      : [{ line, position: Number(index) + 1 }];
  });
  const above = creditNote ? missing.filter((item) => item.code === "more_than_remaining") : [];
  const creditable = useQuery({
    queryKey: [...INVOICES_KEY, "creditable", invoice.credited_invoice?.id ?? null],
    queryFn: ({ signal }) => loadCreditable(invoice.credited_invoice?.id ?? 0, signal),
    enabled: above.length > 0 && invoice.credited_invoice !== null,
    staleTime: 0,
    gcTime: 0,
  });
  const aboveLines = above.flatMap(({ location }) => {
    const index = LINE_LOCATION.exec(location)?.[1];
    const line = index === undefined ? undefined : invoice.lines[Number(index)];
    const left = creditable.data?.lines.find(
      (item) => item.invoice_line_id === line?.credited_line_id,
    );
    if (line === undefined || left === undefined) {
      return [];
    }
    const amount = formatAmount(left.remaining_net_cents);
    const message = line.returned
      ? t("creditNotes.leftNetAndPieces", {
          amount,
          quantity: formatStockQuantity(left.returnable_quantity, line.unit),
        })
      : t("creditNotes.leftNet", { amount });
    return [
      { id: line.id, text: t("documents.lineProblem", { line: Number(index) + 1, message }) },
    ];
  });
  const unknown =
    missing.length >
    company.length + customer.length + short.length + above.length + (lateDate ? 1 : 0);
  const general = issue.isError && !reloading && refusals.length === 0;

  const title = t(creditNote ? "creditNotes.issueTitle" : "issueInvoice.title");
  const action = t(creditNote ? "creditNotes.issueAction" : "issueInvoice.action");
  const origin = invoice.credited_invoice;
  let warning = t("issueInvoice.warning");
  if (creditNote) {
    warning =
      origin === null
        ? t("creditNotes.issueWarningFree")
        : t("creditNotes.issueWarning", { number: invoiceNumber(origin) });
  }

  return (
    <GuardedDialog
      title={title}
      changed={typed !== null || choice !== null}
      busy={issue.isPending}
      onClose={onClose}
    >
      <form
        noValidate
        aria-label={title}
        onSubmit={(event) => {
          event.preventDefault();
          if (sending.current || shortages.isLoading || !numberings.isFetched) {
            return;
          }
          issue.reset();
          const number = parseWholeNumber(text);
          if (text.trim() === "") {
            setProblem(t("fieldErrors.required"));
          } else if (number === null) {
            setProblem(t("fieldErrors.invalid"));
          } else if (number < 1 || number > MAX_NUMBER) {
            setProblem(t("fieldErrors.out_of_range"));
          } else if (chosen !== undefined) {
            setProblem(null);
            sending.current = true;
            issue.mutate({ number, numberingId: chosen.id });
          } else if (numberings.data === undefined) {
            void numberings.refetch();
          } else {
            setNumberingProblem(t("fieldErrors.required"));
          }
        }}
      >
        <Stack>
          <Text size="sm">{warning}</Text>
          <NativeSelect
            label={t("issueInvoice.numbering")}
            data={[
              ...(chosen === undefined && items.length > 0
                ? [{ value: MUST_CHOOSE, label: t("issueInvoice.chooseNumbering"), disabled: true }]
                : []),
              ...items.map((item) => {
                const name = item.mark === "" ? t("numberingsPage.standard") : item.mark;
                return {
                  value: String(item.id),
                  label: item.description === "" ? name : `${name} · ${item.description}`,
                };
              }),
            ]}
            value={chosen === undefined ? MUST_CHOOSE : String(chosen.id)}
            disabled={issue.isPending || numberings.data === undefined}
            error={numberings.isLoadingError ? errorMessage(numberings.error) : numberingProblem}
            onChange={(event) => {
              const { value } = event.currentTarget;
              setChoice(value === String(preselected?.id) ? null : value);
              setTyped(null);
              setProblem(null);
              setNumberingProblem(null);
              issue.reset();
            }}
          />
          <div>
            <WholeNumberInput
              ref={numberInput}
              label={t("invoicesPage.number")}
              value={text}
              onChange={(value) => {
                setTyped(value);
                setProblem(null);
              }}
              unit={mark === "" ? `/ ${String(year)}` : `/ ${mark} / ${String(year)}`}
              error={problem}
              data-autofocus
              required
            />
            <div role="status">
              {ahead ? (
                <Alert color="orange" mt="xs" icon={<IconAlertTriangle aria-hidden />}>
                  {t(creditNote ? "creditNotes.numberAhead" : "issueInvoice.numberAhead")}
                </Alert>
              ) : null}
            </div>
          </div>
          {suggested === undefined ? null : (
            <Group>
              <Button
                variant="default"
                size="xs"
                onClick={() => {
                  setTyped(String(suggested));
                  setProblem(null);
                  numberInput.current?.focus();
                }}
              >
                {t("issueInvoice.nextFree", { number: suggested })}
              </Button>
            </Group>
          )}
          <dl className={classes.details}>
            <div>
              <dt>{t("invoicesPage.date")}</dt>
              <dd>
                <DateText value={invoice.date} />
              </dd>
            </div>
            <div>
              <dt>{t("invoicesPage.customer")}</dt>
              <dd>{invoice.customer_name}</dd>
            </div>
            <div>
              <dt>{t("invoicesPage.total")}</dt>
              <dd>
                <Amount cents={Math.abs(invoice.gross_cents)} />
              </dd>
            </div>
          </dl>
          {creditNote || short.length > 0 ? null : shortages.data === undefined ||
            shortages.data.items.length === 0 ? (
            <Text role="status" size="sm" c="dimmed">
              {shortages.isPending
                ? t("issueInvoice.stockChecking")
                : shortages.isError
                  ? t("issueInvoice.stockUnchecked")
                  : t("issueInvoice.stockEnough")}
            </Text>
          ) : (
            <Alert
              color="orange"
              role="status"
              title={t("issueInvoice.shortageTitle")}
              icon={<IconAlertTriangle aria-hidden />}
            >
              <List size="sm">
                {shortages.data.items.map((item) => (
                  <List.Item key={item.product_id}>
                    <Anchor component={Link} to={`/products/${String(item.product_id)}`} inherit>
                      {item.code} {item.name}
                    </Anchor>
                    :{" "}
                    {t("issueInvoice.shortage", {
                      needed: formatStockQuantity(item.needed, item.unit),
                      onHand: formatStockQuantity(item.on_hand, item.unit),
                    })}
                  </List.Item>
                ))}
              </List>
            </Alert>
          )}
          {missing.length === 0 ? null : (
            <Alert
              color="red"
              role="alert"
              title={t(creditNote ? "creditNotes.missingTitle" : "issueInvoice.missingTitle")}
              icon={<IconAlertCircle aria-hidden />}
            >
              <Stack gap="sm">
                {company.length === 0 ? null : (
                  <div>
                    <Anchor component={Link} to="/settings/company" size="sm">
                      {t("issueInvoice.companyGroup")}
                    </Anchor>
                    <List size="sm">
                      {company.map(([location, key]) => (
                        <List.Item key={location}>{t(key)}</List.Item>
                      ))}
                    </List>
                  </div>
                )}
                {customer.length === 0 ? null : (
                  <div>
                    <Anchor
                      component={Link}
                      to={`/customers/${String(invoice.customer_id)}`}
                      size="sm"
                    >
                      {t("issueInvoice.customerGroup", { name: invoice.customer_name })}
                    </Anchor>
                    <List size="sm">
                      {customer.map(([location, key]) => (
                        <List.Item key={location}>{t(key)}</List.Item>
                      ))}
                    </List>
                  </div>
                )}
                {lateDate ? (
                  <Text size="sm">
                    {t(creditNote ? "creditNotes.lateDate" : "issueInvoice.lateDate")}
                  </Text>
                ) : null}
                {above.length === 0 ? null : (
                  <Text size="sm">{t("creditNotes.aboveRemaining")}</Text>
                )}
                {aboveLines.map((item) => (
                  <Text key={item.id} size="sm">
                    {item.text}
                  </Text>
                ))}
                {short.length === 0 ? null : (
                  <div>
                    <Text size="sm">{t("issueInvoice.stockGroup")}</Text>
                    <List size="sm">
                      {short.map(({ line, position }) => (
                        <List.Item key={line.id}>
                          {line.product_id === null ? (
                            t("issueInvoice.line", { line: position, name: line.description })
                          ) : (
                            <Anchor
                              component={Link}
                              to={`/products/${String(line.product_id)}`}
                              inherit
                            >
                              {t("issueInvoice.line", { line: position, name: line.description })}
                            </Anchor>
                          )}
                        </List.Item>
                      ))}
                    </List>
                  </div>
                )}
                {unknown ? <Text size="sm">{t("issueInvoice.otherMissing")}</Text> : null}
              </Stack>
            </Alert>
          )}
          {reloading ? (
            <Alert color="orange" role="alert" icon={<IconAlertTriangle aria-hidden />}>
              <Stack gap="sm" align="flex-start">
                <Text size="sm">
                  {creditNote && failure?.code === "invoice_not_draft"
                    ? t("creditNotes.noLongerDraft")
                    : errorMessage(issue.error)}
                </Text>
                <Button
                  variant="default"
                  loading={query.isFetching}
                  onClick={() => {
                    void query.refetch().then(({ isError }) => {
                      if (!isError) {
                        onClose();
                      }
                    });
                  }}
                >
                  {t("common.reload")}
                </Button>
              </Stack>
            </Alert>
          ) : null}
          {general ? (
            <Alert color="red" role="alert" icon={<IconAlertCircle aria-hidden />}>
              {errorMessage(issue.error)}
            </Alert>
          ) : null}
          <Group justify="flex-end">
            <Button variant="default" disabled={issue.isPending} onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button
              type="submit"
              loading={issue.isPending}
              disabled={shortages.isLoading || !numberings.isFetched}
            >
              {action}
            </Button>
          </Group>
        </Stack>
      </form>
    </GuardedDialog>
  );
};
