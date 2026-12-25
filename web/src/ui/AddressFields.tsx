import { NativeSelect, SimpleGrid, Stack, TextInput } from "@mantine/core";
import type { UseFormReturnType } from "@mantine/form";
import { useMemo } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { CARD_COLUMNS } from "./cardColumns";
import { countries } from "./countries";

type Props<Values> = {
  form: UseFormReturnType<Values>;
  path: string;
  postalCodeRequired: boolean;
};

export const AddressFields = <Values,>({
  form,
  path,
  postalCodeRequired,
}: Props<Values>): JSX.Element => {
  const { t, i18n } = useTranslation();
  const options = useMemo(() => countries(i18n.language), [i18n.language]);
  const { value, ...country } = form.getInputProps(`${path}.country`) as { value: string };
  const listed = options.some((option) => option.value === value);

  return (
    <Stack gap="md">
      <TextInput {...form.getInputProps(`${path}.street`)} label={t("address.street")} required />
      <SimpleGrid type="container" cols={CARD_COLUMNS} spacing="md">
        <TextInput
          {...form.getInputProps(`${path}.postal_code`)}
          label={t("address.postalCode")}
          required={postalCodeRequired}
        />
        <TextInput {...form.getInputProps(`${path}.city`)} label={t("address.city")} required />
        <TextInput {...form.getInputProps(`${path}.province`)} label={t("address.province")} />
        <NativeSelect
          {...country}
          value={value}
          label={t("address.country")}
          data={listed ? options : [{ value, label: value }, ...options]}
          required
        />
      </SimpleGrid>
    </Stack>
  );
};
