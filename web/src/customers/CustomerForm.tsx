import { Input, SegmentedControl, SimpleGrid, Stack, Textarea, TextInput } from "@mantine/core";
import { hasLength } from "@mantine/form";
import type { FormValidateInput } from "@mantine/form";
import { useQueryClient } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { useSettings } from "../settings/useSettings";
import { AddressFields } from "../ui/AddressFields";
import { addressRules } from "../ui/addressRules";
import { ArchiveActions } from "../ui/ArchiveActions";
import type { ArchiveAction } from "../ui/ArchiveActions";
import { PageHeader } from "../ui/PageHeader";
import { RecordForm } from "../ui/RecordForm";
import { CREATED_STATE } from "../ui/recordState";
import { TitledCard } from "../ui/TitledCard";
import { useRecordForm } from "../ui/useRecordForm";
import { parseWholeNumber } from "../ui/wholeNumber";
import { WholeNumberInput } from "../ui/WholeNumberInput";
import { CUSTOMERS_KEY, NEW_ID } from "./customer";
import type { Customer } from "./customer";

const NAME_LENGTH = 200;
const VAT_NUMBER_LENGTH = 20;
const TAX_CODE_LENGTH = 20;
const EMAIL_LENGTH = 254;
const PHONE_LENGTH = 50;
const NOTES_LENGTH = 2000;
const MAX_PAYMENT_TERMS_DAYS = 365;
const NOTES_ROWS = 4;

type CustomerInput = components["schemas"]["CustomerInput"];

type CustomerValues = Omit<CustomerInput, "version" | "payment_terms_days"> & {
  payment_terms_days: string;
};

type Props = {
  customer: Customer;
  query: UseQueryResult<Customer>;
};

const daysRule = (value: string): string | null => {
  if (value.trim() === "") {
    return null;
  }
  const days = parseWholeNumber(value);
  if (days === null) {
    return i18n.t("fieldErrors.invalid");
  }
  return days < 0 || days > MAX_PAYMENT_TERMS_DAYS ? i18n.t("fieldErrors.out_of_range") : null;
};

const rules = (): FormValidateInput<CustomerValues> => {
  const tooLong = i18n.t("fieldErrors.too_long");
  const name = hasLength({ max: NAME_LENGTH }, tooLong);
  return {
    name: (value) => (value === "" ? i18n.t("fieldErrors.required") : name(value)),
    vat_number: hasLength({ max: VAT_NUMBER_LENGTH }, tooLong),
    tax_code: hasLength({ max: TAX_CODE_LENGTH }, tooLong),
    address: addressRules(),
    email: hasLength({ max: EMAIL_LENGTH }, tooLong),
    phone: hasLength({ max: PHONE_LENGTH }, tooLong),
    payment_terms_days: daysRule,
    notes: hasLength({ max: NOTES_LENGTH }, tooLong),
  };
};

const toValues = (customer: Customer): CustomerValues => ({
  kind: customer.kind,
  name: customer.name,
  vat_number: customer.vat_number,
  tax_code: customer.tax_code,
  address: { ...customer.address },
  email: customer.email,
  phone: customer.phone,
  payment_terms_days:
    customer.payment_terms_days === null ? "" : String(customer.payment_terms_days),
  notes: customer.notes,
});

export const CustomerForm = ({ customer, query }: Props): JSX.Element => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const creating = customer.id === 0;
  const settings = useSettings();
  const state = useRecordForm<CustomerValues, Customer>({
    record: customer,
    query,
    queryKey: [...CUSTOMERS_KEY, "detail", creating ? NEW_ID : String(customer.id)],
    toValues,
    send: async (values, version) => {
      const body: CustomerInput = {
        ...values,
        payment_terms_days: parseWholeNumber(values.payment_terms_days),
        version,
      };
      const { data, response } = creating
        ? await api.POST("/api/v1/customers", { body })
        : await api.PUT("/api/v1/customers/{id}", {
            params: { path: { id: customer.id } },
            body,
          });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSaved: (saved) => {
      if (creating) {
        queryClient.setQueryData([...CUSTOMERS_KEY, "detail", String(saved.id)], saved);
        void navigate(`/customers/${String(saved.id)}`, { replace: true, state: CREATED_STATE });
      }
    },
    validate: rules(),
  });
  const { form } = state;

  const changeArchive = async (action: ArchiveAction): Promise<Customer> => {
    const options = { params: { path: { id: customer.id } } };
    const { data, response } =
      action === "archive"
        ? await api.POST("/api/v1/customers/{id}/archive", options)
        : await api.POST("/api/v1/customers/{id}/restore", options);
    if (data === undefined) {
      throw new ApiError(response.status, null);
    }
    return data;
  };

  const defaults = new Map(settings.data?.items.map(({ key, value }) => [key, value]));
  const defaultDays = defaults.get("payment_terms_days");
  const days = parseWholeNumber(form.values.payment_terms_days);

  return (
    <>
      <PageHeader title={creating ? t("customersPage.newCustomer") : customer.name} />
      <Stack gap="lg" maw="40rem">
        {creating ? null : (
          <ArchiveActions
            archived={customer.archived}
            unsaved={state.changed || state.saving}
            title={t("customersPage.archiveTitle")}
            message={t("customersPage.archiveMessage")}
            send={changeArchive}
            onDone={state.adopt}
          />
        )}
        <RecordForm
          state={state}
          label={t("customersPage.formLabel")}
          cancelPath={creating ? "/customers" : undefined}
        >
          <TitledCard title={t("customersPage.data")}>
            <Input.Wrapper label={t("customersPage.kind")} labelElement="div">
              <div>
                <SegmentedControl
                  {...form.getInputProps("kind")}
                  aria-label={t("customersPage.kind")}
                  data={[
                    { value: "business", label: t("customersPage.business") },
                    { value: "person", label: t("customersPage.person") },
                  ]}
                />
              </div>
            </Input.Wrapper>
            <TextInput
              {...form.getInputProps("name")}
              label={t(
                form.values.kind === "person"
                  ? "customersPage.personName"
                  : "customersPage.businessName",
              )}
              required
            />
            <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="md">
              <TextInput
                {...form.getInputProps("vat_number")}
                label={t("customersPage.vatNumber")}
                autoCapitalize="characters"
                spellCheck={false}
              />
              <TextInput
                {...form.getInputProps("tax_code")}
                label={t("customersPage.taxCode")}
                autoCapitalize="characters"
                spellCheck={false}
              />
            </SimpleGrid>
          </TitledCard>
          <TitledCard title={t("customersPage.address")}>
            <AddressFields form={form} path="address" />
          </TitledCard>
          <TitledCard title={t("customersPage.contacts")}>
            <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="md">
              <TextInput
                {...form.getInputProps("email")}
                label={t("customersPage.email")}
                type="email"
              />
              <TextInput
                {...form.getInputProps("phone")}
                label={t("customersPage.phone")}
                type="tel"
              />
            </SimpleGrid>
          </TitledCard>
          <TitledCard title={t("customersPage.payment")}>
            <WholeNumberInput
              label={t("customersPage.terms")}
              description={
                typeof defaultDays === "number"
                  ? t("customersPage.termsDefault", { count: defaultDays })
                  : t("customersPage.termsHelp")
              }
              unit={t("customersPage.days", { count: days ?? 0 })}
              value={form.values.payment_terms_days}
              error={form.errors.payment_terms_days}
              onChange={(value) => {
                form.setFieldValue("payment_terms_days", value);
              }}
              path="payment_terms_days"
            />
          </TitledCard>
          <TitledCard title={t("customersPage.notes")}>
            <Textarea
              {...form.getInputProps("notes")}
              aria-label={t("customersPage.notes")}
              autosize
              minRows={NOTES_ROWS}
            />
          </TitledCard>
        </RecordForm>
      </Stack>
    </>
  );
};
