import i18next from "i18next";
import LanguageDetector from "i18next-browser-languagedetector";
import { initReactI18next } from "react-i18next";
import { english } from "./en";
import { italian } from "./it";

export const i18n = i18next.createInstance();

i18n.on("languageChanged", () => {
  document.documentElement.lang = i18n.resolvedLanguage ?? "it";
});

void i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources: { it: { translation: italian }, en: { translation: english } },
    supportedLngs: ["it", "en"],
    nonExplicitSupportedLngs: true,
    load: "languageOnly",
    fallbackLng: "it",
    initAsync: false,
    detection: { order: ["navigator"], caches: [] },
    interpolation: { escapeValue: false },
  });
