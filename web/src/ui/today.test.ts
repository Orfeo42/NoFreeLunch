import { afterEach, describe, expect, it, vi } from "vitest";
import { today } from "./today";

describe("today", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("is the date in Rome, not the one of the device", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-03-01T23:30:00Z"));

    expect(today()).toBe("2026-03-02");
  });

  it("follows summer time", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-07-31T22:15:00Z"));

    expect(today()).toBe("2026-08-01");
  });
});
