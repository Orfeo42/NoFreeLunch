import { describe, expect, it, vi } from "vitest";

describe("language", () => {
  it.each([
    { languages: ["fr-FR", "fr", "en-US", "en"], expected: "it" },
    { languages: ["de-DE", "de", "en-US", "en"], expected: "it" },
    { languages: ["pt-BR", "pt", "en-US", "en"], expected: "it" },
    { languages: ["es-ES", "es"], expected: "it" },
    { languages: ["it-IT", "it", "en-US", "en"], expected: "it" },
    { languages: ["it-CH"], expected: "it" },
    { languages: ["en-US", "en"], expected: "en" },
    { languages: ["en-GB", "en-US", "en"], expected: "en" },
    { languages: [], fallback: "en-US", expected: "en" },
    { languages: [], fallback: "de-DE", expected: "it" },
  ])("follows the first device language of $languages", async (device) => {
    vi.spyOn(navigator, "languages", "get").mockReturnValue(device.languages);
    vi.spyOn(navigator, "language", "get").mockReturnValue(
      device.languages[0] ?? device.fallback ?? "",
    );
    vi.resetModules();

    const { i18n } = await import("./i18n");

    expect(i18n.t("notFound.title")).toBe(
      device.expected === "it" ? "Pagina non trovata" : "Page not found",
    );
    expect(document.documentElement.lang).toBe(device.expected);
  });
});
