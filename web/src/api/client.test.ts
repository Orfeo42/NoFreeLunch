import { onlineManager } from "@tanstack/react-query";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { i18n } from "../i18n/i18n";
import { api, ApiError, NetworkError } from "./client";
import { errorMessage } from "./errorMessage";
import { createQueryClient } from "./queryClient";
import { UNAUTHORIZED } from "./session";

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

describe("session end", () => {
  const ACCEPTED = 202;
  const LONG_AGO_MS = 11_000;
  const RELOAD_KEY = "nofreelunch:session-reload";
  const reload = vi.fn<() => void>();

  const proxy = (probe: () => Promise<Response>): void => {
    vi.mocked(fetch).mockImplementation((input) =>
      typeof input === "string" && input === "/oauth2/auth"
        ? probe()
        : Promise.resolve(new Response("Unauthorized", { status: UNAUTHORIZED })),
    );
  };
  const status = (code: number) => (): Promise<Response> =>
    Promise.resolve(new Response(null, { status: code }));
  const probes = (): number =>
    vi.mocked(fetch).mock.calls.filter(([input]) => input === "/oauth2/auth").length;

  const fresh = async () => {
    vi.resetModules();
    const client = await import("./client");
    const session = await import("./session");
    const queries = await import("./queryClient");
    return { ...client, ...session, ...queries };
  };

  beforeEach(() => {
    window.sessionStorage.clear();
    reload.mockReset();
    vi.stubGlobal("location", {
      origin: window.location.origin,
      pathname: "/customers/3",
      search: "?tab=1",
      reload,
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    window.sessionStorage.clear();
  });

  it("probes once and reloads once for parallel failures, leaving the calls pending", async () => {
    proxy(status(UNAUTHORIZED));
    const session = await fresh();
    const settled = vi.fn<() => void>();

    void session.api.GET("/api/v1/version").then(settled, settled);
    void session.api.GET("/api/v1/version").then(settled, settled);
    await vi.waitFor(() => {
      expect(reload).toHaveBeenCalled();
    });
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(reload).toHaveBeenCalledTimes(1);
    expect(probes()).toBe(1);
    expect(settled).not.toHaveBeenCalled();
    expect(session.draftsKept()).toBe(true);
    expect(window.sessionStorage.getItem(RELOAD_KEY)).not.toBeNull();
    expect(vi.mocked(fetch).mock.calls.at(-1)).toEqual(["/oauth2/auth", { cache: "no-store" }]);
  });

  it("does not make react-query retry", async () => {
    proxy(status(UNAUTHORIZED));
    const session = await fresh();
    const settled = vi.fn<() => void>();

    void session
      .createQueryClient()
      .query({
        queryKey: ["ended"],
        queryFn: () => session.api.GET("/api/v1/version"),
        retryDelay: 0,
      })
      .then(settled, settled);
    await vi.waitFor(() => {
      expect(reload).toHaveBeenCalled();
    });
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(vi.mocked(fetch).mock.calls).toHaveLength(2);
    expect(settled).not.toHaveBeenCalled();
  });

  it.each([
    ["answers 202", status(ACCEPTED)],
    ["answers 404", status(NOT_FOUND)],
    ["fails", () => Promise.reject(new TypeError("failed to fetch"))],
  ])("keeps the error as before when the probe %s", async (_, probe) => {
    proxy(probe);
    const session = await fresh();

    for (const attempt of [1, 2]) {
      await expect(session.api.GET("/api/v1/version")).rejects.toMatchObject({
        name: "ApiError",
        status: UNAUTHORIZED,
        problem: null,
      });
      expect(probes()).toBe(attempt);
    }
    expect(reload).not.toHaveBeenCalled();
  });

  it("does not reload again within ten seconds", async () => {
    proxy(status(UNAUTHORIZED));
    window.sessionStorage.setItem(RELOAD_KEY, String(Date.now()));
    const session = await fresh();

    await expect(session.api.GET("/api/v1/version")).rejects.toBeInstanceOf(session.ApiError);
    expect(reload).not.toHaveBeenCalled();
  });

  it("reloads again after ten seconds", async () => {
    proxy(status(UNAUTHORIZED));
    window.sessionStorage.setItem(RELOAD_KEY, String(Date.now() - LONG_AGO_MS));
    const session = await fresh();

    void session.api.GET("/api/v1/version");

    await vi.waitFor(() => {
      expect(reload).toHaveBeenCalledTimes(1);
    });
  });

  it("reloads with the warning, fails the held call and probes again when storage fails", async () => {
    proxy(status(UNAUTHORIZED));
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("full", "QuotaExceededError");
    });
    const session = await fresh();

    for (const attempt of [1, 2]) {
      await expect(session.api.GET("/api/v1/version")).rejects.toMatchObject({
        name: "ApiError",
        status: UNAUTHORIZED,
      });
      expect(probes()).toBe(attempt);
      expect(reload).toHaveBeenCalledTimes(attempt);
    }
    expect(session.draftsKept()).toBe(false);
  });

  it("probes only when a hidden tab becomes visible", async () => {
    proxy(status(ACCEPTED));
    const visibility = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
    const session = await fresh();

    const call = expect(session.api.GET("/api/v1/version")).rejects.toMatchObject({
      status: UNAUTHORIZED,
    });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(probes()).toBe(0);
    visibility.mockReturnValue("visible");
    document.dispatchEvent(new Event("visibilitychange"));

    await call;
    expect(probes()).toBe(1);
    expect(reload).not.toHaveBeenCalled();
  });
});
