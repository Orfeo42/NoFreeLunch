import type { RouteObject } from "react-router";
import { NotFoundPage } from "./shell/NotFoundPage";
import { RouteError } from "./shell/RouteError";
import { Shell } from "./shell/Shell";
import { Loading } from "./ui/Loading";

const developmentRoutes: RouteObject[] = import.meta.env.DEV
  ? [
      {
        path: "dev/components",
        lazy: async (): Promise<Pick<RouteObject, "Component">> => {
          const module = await import("./dev/ComponentsPage");
          return { Component: module.ComponentsPage };
        },
      },
      {
        path: "dev/broken",
        lazy: async (): Promise<Pick<RouteObject, "Component">> => {
          const module = await import("./dev/BrokenPage");
          return { Component: module.BrokenPage };
        },
      },
    ]
  : [];

export const routes: RouteObject[] = [
  {
    path: "/",
    Component: Shell,
    children: [
      {
        ErrorBoundary: RouteError,
        HydrateFallback: Loading,
        children: [
          {
            index: true,
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./home/HomePage");
              return { Component: module.HomePage };
            },
          },
          {
            path: "customers",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./customers/CustomersPage");
              return { Component: module.CustomersPage };
            },
          },
          {
            path: "customers/:id",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./customers/CustomerPage");
              return { Component: module.CustomerPage };
            },
          },
          {
            path: "orders",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./orders/OrdersPage");
              return { Component: module.OrdersPage };
            },
          },
          {
            path: "orders/:id",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./orders/OrderPage");
              return { Component: module.OrderPage };
            },
          },
          {
            path: "invoices",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./invoices/InvoicesPage");
              return { Component: module.InvoicesPage };
            },
          },
          {
            path: "invoices/:id",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./invoices/InvoicePage");
              return { Component: module.InvoicePage };
            },
          },
          {
            path: "cash-receipts",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./cashReceipts/CashReceiptsPage");
              return { Component: module.CashReceiptsPage };
            },
          },
          {
            path: "products",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./products/ProductsPage");
              return { Component: module.ProductsPage };
            },
          },
          {
            path: "products/:id",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./products/ProductPage");
              return { Component: module.ProductPage };
            },
          },
          {
            path: "stock",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./stock/StockPage");
              return { Component: module.StockPage };
            },
          },
          {
            path: "settings",
            lazy: async (): Promise<Pick<RouteObject, "Component">> => {
              const module = await import("./settings/SettingsLayout");
              return { Component: module.SettingsLayout };
            },
            children: [
              {
                index: true,
                lazy: async (): Promise<Pick<RouteObject, "Component">> => {
                  const module = await import("./settings/SettingsPage");
                  return { Component: module.SettingsPage };
                },
              },
              {
                path: "company",
                lazy: async (): Promise<Pick<RouteObject, "Component">> => {
                  const module = await import("./company/CompanyPage");
                  return { Component: module.CompanyPage };
                },
              },
              {
                path: "vat-rates",
                lazy: async (): Promise<Pick<RouteObject, "Component">> => {
                  const module = await import("./vatRates/VatRatesPage");
                  return { Component: module.VatRatesPage };
                },
              },
              {
                path: "payment-terms",
                lazy: async (): Promise<Pick<RouteObject, "Component">> => {
                  const module = await import("./paymentTerms/PaymentTermsPage");
                  return { Component: module.PaymentTermsPage };
                },
              },
              {
                path: "numberings",
                lazy: async (): Promise<Pick<RouteObject, "Component">> => {
                  const module = await import("./numberings/NumberingsPage");
                  return { Component: module.NumberingsPage };
                },
              },
            ],
          },
          ...developmentRoutes,
          { path: "*", Component: NotFoundPage },
        ],
      },
    ],
  },
];
