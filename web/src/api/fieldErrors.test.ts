import { describe, expect, it } from "vitest";
import { i18n } from "../i18n/i18n";
import { ApiError, NetworkError } from "./client";
import { fieldErrors } from "./fieldErrors";

const UNPROCESSABLE = 422;

const rejection = new ApiError(UNPROCESSABLE, {
  title: "Unprocessable Entity",
  status: UNPROCESSABLE,
  code: "validation_failed",
  errors: [
    { location: "body.values[0].value", code: "out_of_range" },
    { location: "body.values[12].key", code: "invalid" },
    { location: "body", code: "required" },
  ],
});

describe("fieldErrors", () => {
  it("turns locations into form paths with translated texts", () => {
    expect(fieldErrors(rejection)).toEqual({
      "values.0.value": "Valore fuori dai limiti ammessi.",
      "values.12.key": "Valore non valido.",
      body: "Campo obbligatorio.",
    });
  });

  it("says in neutral words that a value is in use, unless the field has its own text", () => {
    const used = new ApiError(UNPROCESSABLE, {
      title: "x",
      status: UNPROCESSABLE,
      code: "validation_failed",
      errors: [
        { location: "body.unit", code: "in_use" },
        { location: "body.percentage", code: "in_use" },
      ],
    });

    expect(fieldErrors(used, { percentage: { in_use: "Percentuale bloccata." } })).toEqual({
      unit: "Valore in uso: non si può modificare.",
      percentage: "Percentuale bloccata.",
    });
  });

  it("follows the language", async () => {
    await i18n.changeLanguage("en");

    expect(fieldErrors(rejection)["values.0.value"]).toBe(
      "The value is outside the allowed range.",
    );
  });

  it.each([
    new ApiError(UNPROCESSABLE, null),
    new ApiError(UNPROCESSABLE, { title: "x", status: UNPROCESSABLE, code: "conflict" }),
    new NetworkError(new TypeError("failed")),
    null,
  ])("finds no field error in %o", (error) => {
    expect(fieldErrors(error)).toEqual({});
  });
});
