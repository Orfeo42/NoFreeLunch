import { QueryClient } from "@tanstack/react-query";
import { ApiError, NetworkError } from "./client";

const MAX_RETRIES = 2;
const BAD_GATEWAY = 502;
const SERVICE_UNAVAILABLE = 503;
const GATEWAY_TIMEOUT = 504;
const RETRYABLE_STATUSES: readonly number[] = [BAD_GATEWAY, SERVICE_UNAVAILABLE, GATEWAY_TIMEOUT];

export const createQueryClient = (): QueryClient =>
  new QueryClient({
    defaultOptions: {
      mutations: { networkMode: "always" },
      queries: {
        networkMode: "always",
        retry: (failureCount, error) =>
          failureCount < MAX_RETRIES &&
          (error instanceof NetworkError ||
            (error instanceof ApiError && RETRYABLE_STATUSES.includes(error.status))),
      },
    },
  });
