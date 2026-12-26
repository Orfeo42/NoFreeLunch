import createClient from "openapi-fetch";
import { italian } from "../i18n/it";
import type { components, paths } from "./schema";
import { sessionEnded } from "./session";

export type Problem = components["schemas"]["Problem"];

export const NOT_FOUND = 404;
const UNAUTHORIZED = 401;

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly problem: Problem | null,
  ) {
    super("api request failed");
    this.name = "ApiError";
  }
}

export class NetworkError extends Error {
  constructor(cause: TypeError) {
    super("server not reachable", { cause });
    this.name = "NetworkError";
  }
}

const isProblem = (body: unknown): body is Problem =>
  typeof body === "object" &&
  body !== null &&
  "title" in body &&
  typeof body.title === "string" &&
  "status" in body &&
  typeof body.status === "number" &&
  "code" in body &&
  typeof body.code === "string" &&
  Object.hasOwn(italian.errors, body.code) &&
  (!("errors" in body) ||
    body.errors === null ||
    (Array.isArray(body.errors) &&
      body.errors.every(
        (item: unknown) =>
          typeof item === "object" &&
          item !== null &&
          "location" in item &&
          typeof item.location === "string" &&
          "code" in item &&
          typeof item.code === "string" &&
          Object.hasOwn(italian.fieldErrors, item.code),
      )));

export const api = createClient<paths>({ baseUrl: "" });

api.use({
  async onResponse({ response }) {
    if (response.ok) {
      return;
    }
    if (response.status === UNAUTHORIZED && (await sessionEnded())) {
      await new Promise<never>(() => undefined);
    }
    const body: unknown = await response.json().catch(() => null);
    throw new ApiError(response.status, isProblem(body) ? body : null);
  },
  onError({ error }) {
    return error instanceof TypeError ? new NetworkError(error) : undefined;
  },
});
