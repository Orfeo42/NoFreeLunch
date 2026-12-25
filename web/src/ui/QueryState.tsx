import { Alert, Button, Stack, Text } from "@mantine/core";
import type { UseQueryResult } from "@tanstack/react-query";
import { IconAlertTriangle } from "@tabler/icons-react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { errorMessage } from "../api/errorMessage";
import { ErrorState } from "./ErrorState";
import { Loading } from "./Loading";

type Props<T> = {
  query: UseQueryResult<T>;
  fallback?: T;
  fresh?: boolean;
  children: (data: T) => ReactNode;
};

export const QueryState = <T,>({
  query,
  fallback,
  fresh = false,
  children,
}: Props<T>): JSX.Element => {
  const { t } = useTranslation();
  const retry = (): void => {
    void query.refetch();
  };

  if (fresh && !query.isFetchedAfterMount) {
    return <Loading />;
  }

  const data = query.data ?? fallback;
  if (data === undefined) {
    return query.isError ? (
      <ErrorState message={errorMessage(query.error)} onRetry={retry} />
    ) : (
      <Loading />
    );
  }

  return (
    <Stack gap="md">
      {query.isError ? (
        <Alert
          color="orange"
          title={t("queryState.stale")}
          icon={<IconAlertTriangle aria-hidden />}
        >
          <Stack gap="sm" align="flex-start">
            <Text>{errorMessage(query.error)}</Text>
            <Button variant="default" loading={query.isFetching} onClick={retry}>
              {t("common.retry")}
            </Button>
          </Stack>
        </Alert>
      ) : null}
      {children(data)}
    </Stack>
  );
};
