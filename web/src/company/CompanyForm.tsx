import { SimpleGrid, Text, TextInput } from "@mantine/core";
import { hasLength } from "@mantine/form";
import type { FormValidateInput } from "@mantine/form";
import type { UseQueryResult } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { AddressFields } from "../ui/AddressFields";
import { addressRules } from "../ui/addressRules";
import { CARD_COLUMNS } from "../ui/cardColumns";
import { CardGrid } from "../ui/CardGrid";
import { RecordForm } from "../ui/RecordForm";
import { TitledCard } from "../ui/TitledCard";
import { useRecordForm } from "../ui/useRecordForm";
import { COMPANY_KEY } from "./queryKeys";

const NAME_LENGTH = 200;
const VAT_NUMBER_LENGTH = 20;
const TAX_CODE_LENGTH = 20;
const EMAIL_LENGTH = 254;
const PHONE_LENGTH = 50;
const WEBSITE_LENGTH = 200;
const BANK_NAME_LENGTH = 100;
const IBAN_LENGTH = 42;

type Company = components["schemas"]["Company"];

type CompanyValues = Omit<components["schemas"]["CompanyInput"], "version">;

type Props = {
  company: Company;
  query: UseQueryResult<Company>;
};

const rules = (): FormValidateInput<CompanyValues> => {
  const tooLong = i18n.t("fieldErrors.too_long");
  const name = hasLength({ max: NAME_LENGTH }, tooLong);
  const vatNumber = hasLength({ max: VAT_NUMBER_LENGTH }, tooLong);
  return {
    name: (value) => (value.trim() === "" ? i18n.t("fieldErrors.required") : name(value)),
    vat_number: (value) =>
      value.trim() === "" ? i18n.t("fieldErrors.required") : vatNumber(value),
    tax_code: hasLength({ max: TAX_CODE_LENGTH }, tooLong),
    address: addressRules("always"),
    email: hasLength({ max: EMAIL_LENGTH }, tooLong),
    certified_email: hasLength({ max: EMAIL_LENGTH }, tooLong),
    phone: hasLength({ max: PHONE_LENGTH }, tooLong),
    website: hasLength({ max: WEBSITE_LENGTH }, tooLong),
    bank_name: hasLength({ max: BANK_NAME_LENGTH }, tooLong),
    iban: hasLength({ max: IBAN_LENGTH }, tooLong),
  };
};

const toValues = (company: Company): CompanyValues => ({
  name: company.name,
  vat_number: company.vat_number,
  tax_code: company.tax_code,
  address: { ...company.address },
  email: company.email,
  certified_email: company.certified_email,
  phone: company.phone,
  website: company.website,
  bank_name: company.bank_name,
  iban: company.iban,
});

const send = async (values: CompanyValues, version: number): Promise<Company> => {
  const { data, response } = await api.PUT("/api/v1/company", { body: { ...values, version } });
  if (data === undefined) {
    throw new ApiError(response.status, null);
  }
  return data;
};

export const CompanyForm = ({ company, query }: Props): JSX.Element => {
  const { t } = useTranslation();
  const state = useRecordForm<CompanyValues, Company>({
    record: company,
    query,
    queryKey: () => COMPANY_KEY,
    toValues,
    send,
    validate: rules(),
  });
  const { form } = state;

  return (
    <RecordForm state={state} label={t("companyPage.formLabel")}>
      <Text size="sm" c="dimmed">
        {t("recordForm.requiredHint")}
      </Text>
      <CardGrid>
        <TitledCard title={t("companyPage.data")}>
          <TextInput {...form.getInputProps("name")} label={t("companyPage.name")} required />
          <SimpleGrid type="container" cols={CARD_COLUMNS} spacing="md">
            <TextInput
              {...form.getInputProps("vat_number")}
              label={t("companyPage.vatNumber")}
              required
              autoCapitalize="characters"
              spellCheck={false}
            />
            <TextInput
              {...form.getInputProps("tax_code")}
              label={t("companyPage.taxCode")}
              autoCapitalize="characters"
              spellCheck={false}
            />
          </SimpleGrid>
        </TitledCard>
        <TitledCard title={t("companyPage.address")}>
          <AddressFields form={form} path="address" postalCodeRequired />
        </TitledCard>
        <TitledCard title={t("companyPage.contacts")}>
          <TextInput {...form.getInputProps("email")} label={t("companyPage.email")} type="email" />
          <TextInput
            {...form.getInputProps("certified_email")}
            label={t("companyPage.certifiedEmail")}
            type="email"
          />
          <TextInput {...form.getInputProps("phone")} label={t("companyPage.phone")} type="tel" />
          <TextInput
            {...form.getInputProps("website")}
            label={t("companyPage.website")}
            type="url"
          />
        </TitledCard>
        <TitledCard title={t("companyPage.bank")}>
          <TextInput {...form.getInputProps("bank_name")} label={t("companyPage.bankName")} />
          <TextInput
            {...form.getInputProps("iban")}
            label={t("companyPage.iban")}
            autoCapitalize="characters"
            spellCheck={false}
          />
        </TitledCard>
      </CardGrid>
    </RecordForm>
  );
};
