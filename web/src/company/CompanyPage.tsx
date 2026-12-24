import { useDocumentTitle } from "@mantine/hooks";
import { useQuery } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import { CardGrid } from "../ui/CardGrid";
import { QueryState } from "../ui/QueryState";
import { CompanyForm } from "./CompanyForm";
import { LogoCard } from "./LogoCard";
import { COMPANY_KEY } from "./queryKeys";

export const CompanyPage = (): JSX.Element => {
  const { t } = useTranslation();
  useDocumentTitle(`${t("settingsPage.tabs.company")} · ${t("settingsPage.title")} · ${APP_NAME}`);
  const company = useQuery({
    queryKey: COMPANY_KEY,
    queryFn: async ({ signal }) => {
      const { data, response } = await api.GET("/api/v1/company", { signal });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
  });

  return (
    <QueryState query={company}>
      {(data) => (
        <CardGrid>
          <div data-wide>
            <CompanyForm company={data} query={company} />
          </div>
          <div>
            <LogoCard logoVersion={data.logo_version} />
          </div>
        </CardGrid>
      )}
    </QueryState>
  );
};
