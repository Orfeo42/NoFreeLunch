import { describe, expect, it } from "vitest";
import { countries } from "./countries";

const ISO_COUNTRY_COUNT = 249;

describe("countries", () => {
  it("lists every ISO code once, named in the language, Italy first and then by name", () => {
    const list = countries("it");

    expect(list).toHaveLength(ISO_COUNTRY_COUNT);
    expect(new Set(list.map(({ value }) => value)).size).toBe(ISO_COUNTRY_COUNT);
    expect(list[0]).toEqual({ value: "IT", label: "Italia" });
    expect(list[1]).toEqual({ value: "AF", label: "Afghanistan" });
    const names = list.slice(1).map(({ label }) => label);
    expect(names).toEqual([...names].sort(new Intl.Collator("it").compare));
  });

  it("names and sorts them in another language", () => {
    const list = countries("en");

    expect(list[0]).toEqual({ value: "IT", label: "Italy" });
    expect(list.find(({ value }) => value === "DE")?.label).toBe("Germany");
  });
});
