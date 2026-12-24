import { Skeleton, Stack } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { useQuery } from "@tanstack/react-query";
import { lazy, Suspense } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import { PageHeader } from "../ui/PageHeader";
import { QueryState } from "../ui/QueryState";
import { TitledCard } from "../ui/TitledCard";
import { AttentionLists } from "./AttentionLists";
import { FirstSteps } from "./FirstSteps";
import { CHART_HEIGHT, OVERVIEW_KEY } from "./overview";
import { OverviewFigures } from "./OverviewFigures";

const SWITCH_HEIGHT = 24;

const OverviewChart = lazy(async () => {
  const module = await import("./OverviewChart");
  return { default: module.OverviewChart };
});

export const HomePage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("home.title")} · ${APP_NAME}`);
  const overview = useQuery({
    queryKey: OVERVIEW_KEY,
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/overview", { signal });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
  });

  return (
    <>
      <PageHeader title={t("home.title")} />
      <QueryState query={overview}>
        {(data) => {
          const { setup } = data;
          const recorded = setup.figures;
          return (
            <Stack gap="md">
              {setup.company && recorded ? null : <FirstSteps setup={setup} />}
              {recorded || setup.orders || setup.products ? (
                <AttentionLists overview={data} />
              ) : null}
              {recorded ? <OverviewFigures overview={data} /> : null}
              {recorded ? (
                <Suspense
                  fallback={
                    <TitledCard title={t("home.chart")}>
                      <Skeleton h={CHART_HEIGHT} />
                      <Skeleton h={SWITCH_HEIGHT} />
                    </TitledCard>
                  }
                >
                  <OverviewChart months={data.months} />
                </Suspense>
              ) : null}
            </Stack>
          );
        }}
      </QueryState>
    </>
  );
};
