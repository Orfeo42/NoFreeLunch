import { onlineManager } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { i18n } from "../i18n/i18n";
import { api, ApiError, NetworkError } from "./client";
import { errorMessage } from "./errorMessage";
import { createQueryClient } from "./queryClient";

const NOT_FOUND = 404;
const SERVICE_UNAVAILABLE = 503;
const ATTEMPTS_WITH_RETRIES = 3;

const answer = (status: number, body: unknown): void => {
  vi.mocked(fetch).mockImplementation(() => Promise.resolve(Response.json(body, { status })));
};

const failure = (): Promise<unknown> =>
  api.GET("/api/v1/version").then(
    () => null,
    (error: unknown) => error,
  );

const attempts = async (): Promise<number> => {
  await createQueryClient()
    .query({
      queryKey: ["attempts"],
      queryFn: () => api.GET("/api/v1/version"),
      retryDelay: 0,
    })
    .catch(() => undefined);
  return vi.mocked(fetch).mock.calls.length;
};

describe("api errors", () => {
  it("turns a problem answer into a typed error with a translated message", async () => {
    answer(NOT_FOUND, { title: "Not Found", status: NOT_FOUND, code: "not_found" });

    const error = await failure();

    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: NOT_FOUND, problem: { code: "not_found" } });
    expect(errorMessage(error)).toBe("L'elemento richiesto non esiste.");
    await i18n.changeLanguage("en");
    expect(errorMessage(error)).toBe("The requested item does not exist.");
  });

  it.each([{ html: true }, { title: "x", status: NOT_FOUND, code: "unheard_of" }])(
    "gives a generic message for the body %o",
    async (body) => {
      answer(NOT_FOUND, body);

      const error = await failure();

      expect(error).toMatchObject({ status: NOT_FOUND, problem: null });
      expect(errorMessage(error)).toBe("Si è verificato un errore imprevisto.");
    },
  );

  it.each([null, [{ location: "body.values[0].value", code: "required" }]])(
    "keeps a problem with the field errors %o",
    async (errors) => {
      const problem = { title: "x", status: NOT_FOUND, code: "validation_failed", errors };
      answer(NOT_FOUND, problem);

      expect(await failure()).toMatchObject({ problem });
    },
  );

  it.each(["text", [null], [{ location: "body" }], [{ location: "body", code: "unheard_of" }]])(
    "refuses a problem with the field errors %o",
    async (errors) => {
      answer(NOT_FOUND, { title: "x", status: NOT_FOUND, code: "validation_failed", errors });

      expect(await failure()).toMatchObject({ problem: null });
    },
  );

  it("says the server cannot be reached on a network failure", async () => {
    vi.mocked(fetch).mockRejectedValue(new TypeError("failed to fetch"));

    const error = await failure();

    expect(error).toBeInstanceOf(NetworkError);
    expect(errorMessage(error)).toBe("Il server non è raggiungibile.");
  });

  it("gives a generic message for an unknown error", () => {
    expect(errorMessage(new Error("boom"))).toBe("Si è verificato un errore imprevisto.");
    expect(errorMessage(undefined)).toBe("Si è verificato un errore imprevisto.");
  });
});

describe("query retries", () => {
  it("retries twice when the server is unavailable", async () => {
    answer(SERVICE_UNAVAILABLE, {});

    expect(await attempts()).toBe(ATTEMPTS_WITH_RETRIES);
  });

  it("retries twice on a network failure", async () => {
    vi.mocked(fetch).mockRejectedValue(new TypeError("failed to fetch"));

    expect(await attempts()).toBe(ATTEMPTS_WITH_RETRIES);
  });

  it("does not retry another error", async () => {
    answer(NOT_FOUND, {});

    expect(await attempts()).toBe(1);
  });
});

describe("offline browser", () => {
  afterEach(() => {
    onlineManager.setOnline(true);
  });

  it("still sends queries, so they fail instead of waiting", async () => {
    onlineManager.setOnline(false);
    vi.mocked(fetch).mockRejectedValue(new TypeError("failed to fetch"));

    expect(await attempts()).toBe(ATTEMPTS_WITH_RETRIES);
  });

  it("still sends mutations, so they fail instead of waiting", async () => {
    onlineManager.setOnline(false);
    vi.mocked(fetch).mockRejectedValue(new TypeError("failed to fetch"));
    const client = createQueryClient();
    const mutation = client
      .getMutationCache()
      .build(client, { mutationFn: () => api.GET("/api/v1/version") });

    await expect(mutation.execute(undefined)).rejects.toBeInstanceOf(NetworkError);
  });
});
