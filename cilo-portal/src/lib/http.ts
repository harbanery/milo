import axios, { AxiosError } from "axios";
import { useSession } from "@/features/web/hooks/useSession";
import type { ApiEnvelope, PaginationMeta } from "@/types";
import { API_URL } from "@/utils/config/variables";
import { logClientAccess } from "@/lib/clientLogger";

// Timestamp attached by the request interceptor so the response interceptor
// can log one access line per call (client-side request/response logger).
declare module "axios" {
  export interface AxiosRequestConfig {
    __startedAt?: number;
  }
}

/**
 * Axios instance for the cilo-api REST API.
 * - Request interceptor: attach Bearer token from the persisted session.
 * - Response interceptor: log the access line, then unwrap the envelope body
 *   ({success,message,data,meta}); on 401 clear the session and redirect.
 */
export const http = axios.create({
  baseURL: API_URL,
  timeout: 60_000,
  headers: { "Content-Type": "application/json" },
});

http.interceptors.request.use((config) => {
  const token = useSession.getState().token;
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  if (config.data instanceof FormData) {
    // Drop the instance-wide JSON header so axios/browser sets the
    // multipart/form-data boundary (chat image upload).
    config.headers.delete("Content-Type");
  }
  config.__startedAt = Date.now();
  return config;
});

http.interceptors.response.use(
  // Log the access line, then return the envelope body directly; services
  // read `.data` from it.
  (response) => {
    const header: unknown = response.headers?.["x-request-id"];
    logClientAccess({
      method: (response.config.method ?? "get").toUpperCase(),
      path: requestPath(response.config),
      status: response.status,
      duration_ms: Date.now() - (response.config.__startedAt ?? Date.now()),
      request_id: typeof header === "string" ? header : undefined,
      message:
        response.status >= 400
          ? (response.data as ApiEnvelope<unknown> | undefined)?.message
          : undefined,
    });
    return response.data as unknown as typeof response;
  },
  (error: AxiosError<ApiEnvelope<unknown>>) => {
    const config = error.config;
    if (config) {
      logClientAccess({
        method: (config.method ?? "get").toUpperCase(),
        path: requestPath(config),
        status: error.response?.status ?? 0,
        duration_ms: Date.now() - (config.__startedAt ?? Date.now()),
        message: `${baseErrorMessage(error)}${networkHint(error)}`,
      });
    }
    if (error.response?.status === 401) {
      useSession.getState().logout();
      if (
        typeof window !== "undefined" &&
        !window.location.pathname.startsWith("/login")
      ) {
        // Full reload on 401 is intentional: it clears all client state.
        // This runs in an axios interceptor outside React, where no router
        // instance exists, so window.location is the only option.
        // eslint-disable-next-line @next/next/no-location-assign-relative-destination
        window.location.href = "/login";
      }
    }
    return Promise.reject(error);
  },
);

/** Path only (no query, no credentials): "http://host/v1/portal/config?q=1" → "/v1/portal/config". */
function requestPath(config: { url?: string; baseURL?: string }): string {
  const full = `${config.baseURL ?? ""}${config.url ?? "/"}`;
  try {
    return new URL(full, "http://cilo.invalid").pathname;
  } catch {
    return full;
  }
}

/** Envelope message, axios code, or plain message — whichever exists first. */
function baseErrorMessage(error: AxiosError<ApiEnvelope<unknown>>): string {
  return (
    error.response?.data?.message ??
    (error.code ? `${error.code}: ${error.message}` : error.message)
  );
}

/**
 * Actionable suffix when the backend URL points at localhost and nothing is
 * listening there (ERR_CONNECTION_REFUSED/ERR_NETWORK, no response object):
 * in local dev that means cilo-api is simply not running yet.
 */
function networkHint(error: AxiosError<ApiEnvelope<unknown>>): string {
  if (error.response || !API_URL.includes("localhost")) return "";
  return " — cilo-api lokal tidak berjalan di " + API_URL +
    "; jalankan `docker compose up -d` lalu `go run .` di cilo-api, atau set NEXT_PUBLIC_API_URL ke API remote";
}

/**
 * Await an axios call (already unwrapped to the envelope) and return its
 * `data` payload, matching the API envelope contract.
 */
export async function unwrap<T>(request: Promise<ApiEnvelope<T>>): Promise<T> {
  const envelope = await request;
  return envelope.data;
}

/**
 * Await an axios call and return both the `data` payload and the pagination
 * `meta` — used by infinite-scroll lists (DROID.md paginated history).
 */
export async function unwrapWithMeta<T>(
  request: Promise<ApiEnvelope<T>>,
): Promise<{ data: T; meta: PaginationMeta | null }> {
  const envelope = await request;
  return { data: envelope.data, meta: envelope.meta ?? null };
}

/** Extract a human-readable error message from an API/axios error. */
export function getApiErrorMessage(
  error: unknown,
  fallback = "Terjadi kesalahan. Silakan coba lagi.",
): string {
  if (axios.isAxiosError(error)) {
    const envelope = error.response?.data as ApiEnvelope<unknown> | undefined;
    if (envelope?.message) return envelope.message;
    if (error.code === "ECONNABORTED") {
      return "Waktu permintaan habis. Silakan coba lagi.";
    }
    if (!error.response) {
      return "Tidak dapat terhubung ke server. Periksa koneksi Anda.";
    }
  }
  return fallback;
}
