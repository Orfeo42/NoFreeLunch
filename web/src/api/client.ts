import createClient from "openapi-fetch";
import { italian } from "../i18n/it";
import type { components, paths } from "./schema";

export type Problem = components["schemas"]["Problem"];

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
  Object.hasOwn(italian.errors, body.code);

export const api = createClient<paths>({ baseUrl: "" });

api.use({
  async onResponse({ response }) {
    if (response.ok) {
      return;
    }
    const body: unknown = await response.json().catch(() => null);
    throw new ApiError(response.status, isProblem(body) ? body : null);
  },
  onError({ error }) {
    return error instanceof TypeError ? new NetworkError(error) : undefined;
  },
});
