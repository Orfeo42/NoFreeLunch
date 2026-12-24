import { Stack, Text } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import type { JSX } from "react";
import { QueryState } from "../ui/QueryState";

const fail = (): Promise<string> => Promise.reject(new Error("demo failure"));
const show = (data: string): JSX.Element => <Text>{data}</Text>;

export const DemoQueries = (): JSX.Element => {
  const pending = useQuery({
    queryKey: ["demo", "pending"],
    queryFn: () => new Promise<string>(() => undefined),
  });
  const failed = useQuery({ queryKey: ["demo", "failed"], queryFn: fail });
  const stale = useQuery({ queryKey: ["demo", "stale"], queryFn: fail, initialData: "Dati" });
  const ready = useQuery({
    queryKey: ["demo", "ready"],
    queryFn: () => Promise.resolve("Dati caricati"),
  });

  return (
    <Stack gap="md">
      <QueryState query={pending}>{show}</QueryState>
      <QueryState query={failed}>{show}</QueryState>
      <QueryState query={stale}>{show}</QueryState>
      <QueryState query={ready}>{show}</QueryState>
    </Stack>
  );
};
