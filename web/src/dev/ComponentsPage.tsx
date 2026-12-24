import { Anchor, Button, Group, Stack, Title } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { IconFileInvoice } from "@tabler/icons-react";
import { useState } from "react";
import type { JSX, ReactNode } from "react";
import { Link } from "react-router";
import { Amount } from "../ui/Amount";
import { ConfirmButton } from "../ui/ConfirmButton";
import { DateText } from "../ui/DateText";
import { parseDecimal } from "../ui/decimal";
import { DecimalInput } from "../ui/DecimalInput";
import { EmptyState } from "../ui/EmptyState";
import { ErrorState } from "../ui/ErrorState";
import { formatPercentage, formatPrice, formatQuantity } from "../ui/format";
import { Loading } from "../ui/Loading";
import { PageHeader } from "../ui/PageHeader";
import { StatusBadge } from "../ui/StatusBadge";
import { DemoAddress } from "./DemoAddress";
import { WholeNumberInput } from "../ui/WholeNumberInput";
import { DemoForm } from "./DemoForm";
import { DemoQueries } from "./DemoQueries";
import { DemoTables } from "./DemoTables";

const ICON_SIZE = 28;
const PRICE_DECIMALS = 4;

const Section = ({ name, children }: { name: string; children: ReactNode }): JSX.Element => (
  <Stack gap="sm">
    <Title order={3}>{name}</Title>
    {children}
  </Stack>
);

export const ComponentsPage = (): JSX.Element => {
  const [confirmed, setConfirmed] = useState(0);
  const [days, setDays] = useState("30");
  const [price, setPrice] = useState("12,50");
  const parsedPrice = parseDecimal(price, PRICE_DECIMALS, "it");
  useDocumentTitle("Componenti");

  return (
    <Stack gap="xl">
      <PageHeader
        title="Componenti condivisi"
        description="Dati inventati, solo in sviluppo."
        actions={
          <>
            <Button variant="default">Azione secondaria</Button>
            <Button>Azione principale</Button>
          </>
        }
      />
      <Anchor component={Link} to="/dev/broken">
        Apri la pagina che va in errore
      </Anchor>
      <Section name="StatusBadge">
        <Group>
          <StatusBadge tone="neutral" label="Bozza" />
          <StatusBadge tone="info" label="Inviata" />
          <StatusBadge tone="success" label="Pagata" />
          <StatusBadge tone="warning" label="In scadenza" />
          <StatusBadge tone="danger" label="Scaduta" />
        </Group>
      </Section>
      <Section name="Amount e DateText">
        <Stack gap={4} w={220}>
          <Amount cents={123456} />
          <Amount cents={-123456} />
          <Amount cents={0} />
        </Stack>
        <Group>
          <DateText value="2026-12-31" />
          <DateText value="2026-12-31T23:30:00Z" withTime />
        </Group>
      </Section>
      <Section name="ConfirmButton">
        <Group>
          <ConfirmButton
            label="Conferma"
            title="Conferma operazione"
            message="Vuoi procedere?"
            onConfirm={() => {
              setConfirmed(confirmed + 1);
            }}
          />
          <ConfirmButton
            danger
            label="Elimina"
            title="Elimina documento"
            message="Il documento di esempio sarà eliminato."
            onConfirm={() => {
              setConfirmed(confirmed + 1);
            }}
          />
          <span>Conferme: {confirmed}</span>
        </Group>
      </Section>
      <Section name="FormActions e UnsavedGuard">
        <DemoForm />
      </Section>
      <Section name="WholeNumberInput">
        <WholeNumberInput label="Numero intero" unit="giorni" value={days} onChange={setDays} />
      </Section>
      <Section name="DecimalInput">
        <DecimalInput
          label="Prezzo unitario"
          unit="€"
          value={price}
          error={parsedPrice === null ? "Valore non valido." : undefined}
          onChange={setPrice}
        />
        <span>Valore inviato: {parsedPrice ?? "nessuno"}</span>
      </Section>
      <Section name="Prezzi, quantità e percentuali">
        <Group>
          <span>{formatPrice("1234.5")}</span>
          <span>{formatPrice("0.0029")}</span>
          <span>{formatQuantity("1234.125")}</span>
          <span>{formatPercentage("22")}</span>
          <span>{formatPercentage("8.25")}</span>
        </Group>
      </Section>
      <Section name="TitledCard e AddressFields">
        <DemoAddress />
      </Section>
      <Section name="Loading">
        <Loading />
      </Section>
      <Section name="ErrorState">
        <ErrorState message="Il server non è raggiungibile." onRetry={() => undefined} />
      </Section>
      <Section name="EmptyState">
        <EmptyState
          icon={<IconFileInvoice size={ICON_SIZE} />}
          title="Nessuna fattura"
          text="Le fatture di esempio compariranno qui."
          action={<Button>Crea fattura</Button>}
        />
      </Section>
      <Section name="QueryState">
        <DemoQueries />
      </Section>
      <Section name="DataTable">
        <DemoTables />
      </Section>
    </Stack>
  );
};
