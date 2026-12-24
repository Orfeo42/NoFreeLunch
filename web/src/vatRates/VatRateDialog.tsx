import { Button, Group, Modal, Stack, Text, TextInput } from "@mantine/core";
import type { FormValidateInput } from "@mantine/form";
import { useWindowEvent } from "@mantine/hooks";
import { useQuery } from "@tanstack/react-query";
import type { QueryKey } from "@tanstack/react-query";
import { useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { decimalText, parseDecimal } from "../ui/decimal";
import { DecimalInput } from "../ui/DecimalInput";
import { RecordForm } from "../ui/RecordForm";
import { useRecordForm } from "../ui/useRecordForm";
import { VAT_RATE_RECORD_KEY } from "./queryKeys";

const PERCENTAGE_DECIMALS = 2;
const DESCRIPTION_LENGTH = 100;
const REASON_LENGTH = 200;
const PERCENT = "%";

type VatRate = components["schemas"]["VatRate"];

type VatRateValues = Omit<components["schemas"]["VatRateInput"], "version">;

type Props = {
  rate: VatRate | null;
  onClose: (id: number | null) => void;
};

const NEW_RATE: VatRate = {
  id: 0,
  percentage: "",
  description: "",
  exemption_reason: "",
  archived: false,
  version: 0,
};

const language = (): string => i18n.resolvedLanguage ?? "it";

const parsePercentage = (text: string): string | null =>
  parseDecimal(text, PERCENTAGE_DECIMALS, language());

const isZeroRate = (text: string): boolean => /^0(\.0+)?$/.test(parsePercentage(text) ?? "");

const toValues = (rate: VatRate): VatRateValues => ({
  percentage: decimalText(rate.percentage, language()),
  description: rate.description,
  exemption_reason: rate.exemption_reason,
});

const rules = (): FormValidateInput<VatRateValues> => ({
  percentage: (value) => {
    if (value.trim() === "") {
      return i18n.t("fieldErrors.required");
    }
    return parsePercentage(value) === null ? i18n.t("fieldErrors.invalid") : null;
  },
  description: (value) => {
    if (value.trim() === "") {
      return i18n.t("fieldErrors.required");
    }
    return value.length > DESCRIPTION_LENGTH ? i18n.t("fieldErrors.too_long") : null;
  },
  exemption_reason: (value, values) => {
    if (!isZeroRate(values.percentage)) {
      return null;
    }
    if (value.trim() === "") {
      return i18n.t("fieldErrors.required");
    }
    return value.length > REASON_LENGTH ? i18n.t("fieldErrors.too_long") : null;
  },
});

const toInput = (values: VatRateValues, version: number): components["schemas"]["VatRateInput"] => {
  const percentage = parsePercentage(values.percentage);
  if (percentage === null) {
    throw new Error("percentage not validated");
  }
  return {
    percentage,
    description: values.description,
    exemption_reason: isZeroRate(values.percentage) ? values.exemption_reason : "",
    version,
  };
};

const rateKey = ({ id, version }: VatRate): QueryKey => [...VAT_RATE_RECORD_KEY, id, version];

export const VatRateDialog = ({ rate, onClose }: Props): JSX.Element => {
  const { t } = useTranslation();
  const id = rate?.id ?? null;
  const query = useQuery({
    queryKey: rateKey(rate ?? NEW_RATE),
    queryFn: async ({ signal }) => {
      if (id === null) {
        return NEW_RATE;
      }
      const { data, response } = await api.GET("/api/v1/vat-rates/{id}", {
        params: { path: { id } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    initialData: rate ?? NEW_RATE,
    enabled: false,
    gcTime: 0,
  });
  const state = useRecordForm<VatRateValues, VatRate>({
    record: query.data,
    query,
    queryKey: rateKey,
    toValues,
    send: async (values, version) => {
      const body = toInput(values, version);
      const { data, response } =
        id === null
          ? await api.POST("/api/v1/vat-rates", { body })
          : await api.PUT("/api/v1/vat-rates/{id}", { params: { path: { id } }, body });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    validate: rules(),
    onSaved: (saved) => {
      onClose(saved.id);
    },
    errorTexts: { percentage: { in_use: t("vatRatesPage.percentageInUse") } },
  });
  const { form } = state;
  const [confirming, setConfirming] = useState(false);
  const content = useRef<HTMLDivElement>(null);
  const origin = useRef<Element | null>(null);

  const requestClose = (): void => {
    if (state.saving) {
      return;
    }
    if (state.changed) {
      origin.current = document.activeElement;
      setConfirming(true);
    } else {
      onClose(id);
    }
  };

  const stay = (): void => {
    setConfirming(false);
    if (origin.current instanceof HTMLElement) {
      origin.current.focus();
    }
  };

  useWindowEvent(
    "keydown",
    (event) => {
      if (event.key !== "Escape" || !(event.target instanceof Element)) {
        return;
      }
      const dialog = event.target.closest('[role="dialog"]');
      if (dialog === null || dialog.contains(content.current)) {
        requestClose();
      }
    },
    { capture: true },
  );

  const title = t(id === null ? "vatRatesPage.createTitle" : "vatRatesPage.editTitle");

  return (
    <>
      <Modal
        opened
        onClose={requestClose}
        closeOnEscape={false}
        title={title}
        closeButtonProps={{ "aria-label": t("common.close") }}
      >
        <div ref={content}>
          <RecordForm state={state} label={title}>
            <DecimalInput
              {...form.getInputProps("percentage")}
              label={t("vatRatesPage.percentage")}
              value={form.values.percentage}
              onChange={(value) => {
                form.setFieldValue("percentage", value);
              }}
              unit={PERCENT}
              data-autofocus
            />
            <TextInput
              {...form.getInputProps("description")}
              label={t("vatRatesPage.description")}
              required
            />
            {isZeroRate(form.values.percentage) ? (
              <TextInput
                {...form.getInputProps("exemption_reason")}
                label={t("vatRatesPage.exemptionReason")}
                required
              />
            ) : null}
          </RecordForm>
        </div>
      </Modal>
      {confirming ? (
        <Modal
          opened
          onClose={stay}
          title={t("unsavedGuard.title")}
          closeButtonProps={{ "aria-label": t("common.close") }}
        >
          <Stack>
            <Text>{t("vatRatesPage.closeMessage")}</Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={stay}>
                {t("unsavedGuard.stay")}
              </Button>
              <Button
                color="red.9"
                onClick={() => {
                  onClose(id);
                }}
              >
                {t("unsavedGuard.discard")}
              </Button>
            </Group>
          </Stack>
        </Modal>
      ) : null}
    </>
  );
};
