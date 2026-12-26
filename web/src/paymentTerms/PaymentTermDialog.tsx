import { Switch, TextInput } from "@mantine/core";
import type { FormValidateInput } from "@mantine/form";
import { useQuery } from "@tanstack/react-query";
import type { QueryKey } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { GuardedDialog } from "../ui/GuardedDialog";
import { RecordForm } from "../ui/RecordForm";
import { useRecordForm } from "../ui/useRecordForm";
import { parseWholeNumber } from "../ui/wholeNumber";
import { WholeNumberInput } from "../ui/WholeNumberInput";
import { PAYMENT_TERM_RECORD_KEY } from "./queryKeys";

const DESCRIPTION_LENGTH = 100;
const MAX_DAYS = 365;
const DAYS_PER_MONTH = 30;

type PaymentTerm = components["schemas"]["PaymentTerm"];

type PaymentTermValues = {
  description: string;
  days: string;
  end_of_month: boolean;
};

type Props = {
  term: PaymentTerm | null;
  onClose: (id: number | null) => void;
};

const NEW_TERM: PaymentTerm = {
  id: 0,
  description: "",
  days: 0,
  end_of_month: false,
  default: false,
  archived: false,
  version: 0,
};

const toValues = ({ id, description, days, end_of_month }: PaymentTerm): PaymentTermValues => ({
  description,
  days: id === 0 ? "" : String(days),
  end_of_month,
});

const rules = (): FormValidateInput<PaymentTermValues> => ({
  description: (value) => {
    if (value.trim() === "") {
      return i18n.t("fieldErrors.required");
    }
    return value.trim().length > DESCRIPTION_LENGTH ? i18n.t("fieldErrors.too_long") : null;
  },
  days: (value, values) => {
    if (value.trim() === "") {
      return i18n.t("fieldErrors.required");
    }
    const days = parseWholeNumber(value);
    if (days === null) {
      return i18n.t("fieldErrors.invalid");
    }
    if (days < 0 || days > MAX_DAYS) {
      return i18n.t("fieldErrors.out_of_range");
    }
    return values.end_of_month && days % DAYS_PER_MONTH !== 0
      ? i18n.t("paymentTermsPage.notWholeMonths")
      : null;
  },
});

const toInput = (
  values: PaymentTermValues,
  version: number,
): components["schemas"]["PaymentTermInput"] => {
  const days = parseWholeNumber(values.days);
  if (days === null) {
    throw new Error("days not validated");
  }
  return {
    description: values.description.trim(),
    days,
    end_of_month: values.end_of_month,
    version,
  };
};

const termKey = ({ id, version }: PaymentTerm): QueryKey => [
  ...PAYMENT_TERM_RECORD_KEY,
  id,
  version,
];

export const PaymentTermDialog = ({ term, onClose }: Props): JSX.Element => {
  const { t } = useTranslation();
  const id = term?.id ?? null;
  const query = useQuery({
    queryKey: termKey(term ?? NEW_TERM),
    queryFn: async ({ signal }) => {
      if (id === null) {
        return NEW_TERM;
      }
      const { data, response } = await api.GET("/api/v1/payment-terms/{id}", {
        params: { path: { id } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    initialData: term ?? NEW_TERM,
    enabled: false,
    gcTime: 0,
  });
  const state = useRecordForm<PaymentTermValues, PaymentTerm>({
    keepsDraft: false,
    record: query.data,
    query,
    queryKey: termKey,
    toValues,
    send: async (values, version) => {
      const body = toInput(values, version);
      const { data, response } =
        id === null
          ? await api.POST("/api/v1/payment-terms", { body })
          : await api.PUT("/api/v1/payment-terms/{id}", { params: { path: { id } }, body });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    validate: rules(),
    onSaved: (saved) => {
      onClose(saved.id);
    },
  });
  const { form } = state;
  form.watch("end_of_month", () => {
    form.clearFieldError("days");
  });

  const title = t(id === null ? "paymentTermsPage.createTitle" : "paymentTermsPage.editTitle");

  return (
    <GuardedDialog
      title={title}
      changed={state.changed}
      busy={state.saving}
      onClose={() => {
        onClose(id);
      }}
    >
      <RecordForm state={state} label={title}>
        <TextInput
          {...form.getInputProps("description")}
          label={t("paymentTermsPage.description")}
          data-autofocus
          required
        />
        <WholeNumberInput
          label={t("paymentTermsPage.days")}
          description={t("paymentTermsPage.daysHelp")}
          unit={t("paymentTermsPage.daysUnit", {
            count: parseWholeNumber(form.values.days) ?? 0,
          })}
          value={form.values.days}
          error={form.errors.days}
          onChange={(value) => {
            form.setFieldValue("days", value);
          }}
          data-path="days"
          required
        />
        <Switch
          {...form.getInputProps("end_of_month", { type: "checkbox" })}
          label={t("paymentTermsPage.endOfMonth")}
          aria-label={t("paymentTermsPage.endOfMonth")}
          description={t("paymentTermsPage.endOfMonthHelp")}
        />
      </RecordForm>
    </GuardedDialog>
  );
};
