import { describe, expect, it, vi } from "vitest";
import { i18n } from "./i18n";

const useDevice = (languages: string[]): void => {
  vi.spyOn(navigator, "languages", "get").mockReturnValue(languages);
  vi.spyOn(navigator, "language", "get").mockReturnValue(languages[0] ?? "");
};

describe("language", () => {
  it.each([
    { languages: ["it"], expected: "it", title: "Pagina non trovata" },
    { languages: ["it-CH"], expected: "it", title: "Pagina non trovata" },
    { languages: ["en-US"], expected: "en", title: "Page not found" },
    { languages: ["en-US", "it"], expected: "en", title: "Page not found" },
    { languages: ["fr"], expected: "it", title: "Pagina non trovata" },
    { languages: ["fr", "en"], expected: "en", title: "Page not found" },
  ])("follows the device for $languages", async ({ languages, expected, title }) => {
    useDevice(languages);

    await i18n.changeLanguage();

    expect(i18n.t("notFound.title")).toBe(title);
    expect(document.documentElement.lang).toBe(expected);
  });
});
