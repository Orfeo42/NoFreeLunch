import "@mantine/charts/styles.css";
import { Stack } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { useQuery } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import { PageHeader } from "../ui/PageHeader";
import { QueryState } from "../ui/QueryState";
import { AttentionLists } from "./AttentionLists";
import { FirstSteps } from "./FirstSteps";
import { OVERVIEW_KEY } from "./overview";
import { OverviewChart } from "./OverviewChart";
import { OverviewFigures } from "./OverviewFigures";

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
              {recorded ? <OverviewChart months={data.months} /> : null}
            </Stack>
          );
        }}
      </QueryState>
    </>
  );
};
