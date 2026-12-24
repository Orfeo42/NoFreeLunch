import { Text } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api } from "../api/client";

export const VersionLine = (): JSX.Element | null => {
  const { t } = useTranslation();
  const { data } = useQuery({
    queryKey: ["version"],
    queryFn: async ({ signal }) => {
      const answer = await api.GET("/api/v1/version", { signal });
      return answer.data?.version ?? null;
    },
  });

  if (data === undefined || data === null) {
    return null;
  }

  return (
    <Text size="sm" c="dimmed" mt="sm" ta="center">
      {t("shell.version", { version: data })}
    </Text>
  );
};
