import i18next from "i18next";
import { initReactI18next } from "react-i18next";
import { english } from "./en";
import { italian } from "./it";

export const i18n = i18next.createInstance();

i18n.on("languageChanged", () => {
  document.documentElement.lang = i18n.resolvedLanguage ?? "it";
});

const deviceTag = navigator.languages[0] ?? navigator.language;

void i18n.use(initReactI18next).init({
  resources: { it: { translation: italian }, en: { translation: english } },
  lng: deviceTag.split("-")[0] === "en" ? "en" : "it",
  fallbackLng: "it",
  initAsync: false,
  interpolation: { escapeValue: false },
});
