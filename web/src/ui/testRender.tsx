import { MantineProvider } from "@mantine/core";
import { QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { RenderResult } from "@testing-library/react";
import type { ReactNode } from "react";
import { I18nextProvider } from "react-i18next";
import { createMemoryRouter } from "react-router";
import type { RouteObject } from "react-router";
import { RouterProvider } from "react-router/dom";
import { createQueryClient } from "../api/queryClient";
import { i18n } from "../i18n/i18n";
import { cssVariablesResolver, theme } from "../theme";

export const testRoutes = (
  routes: RouteObject[],
  path = "/",
): RenderResult & { router: ReturnType<typeof createMemoryRouter> } => {
  const router = createMemoryRouter(routes, { initialEntries: [path] });
  const result = render(
    <I18nextProvider i18n={i18n}>
      <MantineProvider theme={theme} cssVariablesResolver={cssVariablesResolver} env="test">
        <QueryClientProvider client={createQueryClient()}>
          <RouterProvider router={router} onError={() => undefined} />
        </QueryClientProvider>
      </MantineProvider>
    </I18nextProvider>,
  );
  return { ...result, router };
};

export const testRender = (ui: ReactNode): ReturnType<typeof testRoutes> =>
  testRoutes([{ path: "*", element: ui }]);
