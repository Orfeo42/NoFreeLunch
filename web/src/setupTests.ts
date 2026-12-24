import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { afterEach, beforeEach, expect, vi } from "vitest";
import { i18n } from "./i18n/i18n";

const LAZY_PAGE_TIMEOUT_MS = 5000;

configure({ asyncUtilTimeout: LAZY_PAGE_TIMEOUT_MS });

const computedStyle = window.getComputedStyle.bind(window);
window.getComputedStyle = (element) => computedStyle(element);
window.HTMLElement.prototype.scrollIntoView = () => undefined;
window.HTMLElement.prototype.scrollTo = () => undefined;
window.scrollTo = () => undefined;

Object.defineProperty(window, "matchMedia", {
  writable: true,
  value: (query: string) => ({
    matches: query === "",
    media: query,
    onchange: null,
    addListener: () => undefined,
    removeListener: () => undefined,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    dispatchEvent: () => false,
  }),
});

Object.defineProperty(document, "fonts", {
  writable: true,
  value: {
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  },
});

class ResizeObserverStub {
  observe(): void {
    return;
  }

  unobserve(): void {
    return;
  }

  disconnect(): void {
    return;
  }
}

window.ResizeObserver = ResizeObserverStub;

const NativeRequest = globalThis.Request;

globalThis.Request = class extends NativeRequest {
  constructor(input: RequestInfo | URL, init?: RequestInit) {
    super(typeof input === "string" ? new URL(input, window.location.origin) : input, init);
  }
};

globalThis.fetch = vi.fn<typeof fetch>();

beforeEach(async () => {
  vi.mocked(fetch).mockReset();
  vi.mocked(fetch).mockImplementation(() => Promise.resolve(Response.json({ version: "1.2.3" })));
  vi.spyOn(console, "error");
  vi.spyOn(console, "warn");
  await i18n.changeLanguage("it");
});

afterEach(() => {
  cleanup();
  expect(console.error).not.toHaveBeenCalled();
  expect(console.warn).not.toHaveBeenCalled();
  vi.restoreAllMocks();
});
