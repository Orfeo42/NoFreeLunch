import { Box } from "@mantine/core";
import { useForm } from "@mantine/form";
import type { JSX } from "react";
import { AddressFields } from "../ui/AddressFields";
import { TitledCard } from "../ui/TitledCard";

export const DemoAddress = (): JSX.Element => {
  const form = useForm({
    initialValues: {
      address: {
        street: "Via di Prova 1",
        postal_code: "00000",
        city: "Città Esempio",
        province: "EE",
        country: "IT",
      },
    },
  });

  return (
    <Box maw="40rem">
      <TitledCard title="Indirizzo di esempio">
        <AddressFields form={form} path="address" postalCodeRequired />
      </TitledCard>
    </Box>
  );
};
