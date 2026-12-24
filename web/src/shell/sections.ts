import {
  IconBuildingWarehouse,
  IconClipboardList,
  IconFileInvoice,
  IconHome,
  IconPackage,
  IconSettings,
  IconUsers,
} from "@tabler/icons-react";
import type { Icon } from "@tabler/icons-react";
import type { italian } from "../i18n/it";

type Section = {
  key: keyof typeof italian.sections;
  path: string;
  icon: Icon;
  alsoAt?: string;
};

export const SECTIONS: readonly Section[] = [
  { key: "home", path: "/", icon: IconHome },
  { key: "customers", path: "/customers", icon: IconUsers },
  { key: "orders", path: "/orders", icon: IconClipboardList },
  { key: "invoices", path: "/invoices", icon: IconFileInvoice, alsoAt: "/cash-receipts" },
  { key: "products", path: "/products", icon: IconPackage },
  { key: "stock", path: "/stock", icon: IconBuildingWarehouse },
  { key: "settings", path: "/settings", icon: IconSettings },
];
