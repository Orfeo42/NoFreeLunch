import "i18next";
import type { italian } from "./it";

declare module "i18next" {
  interface CustomTypeOptions {
    defaultNS: "translation";
    resources: { translation: typeof italian };
  }
}
