import axios, { AxiosError } from "axios";
import { useSession } from "@/features/web/hooks/useSession";
import type { ApiEnvelope, PaginationMeta } from "@/types";
import { API_URL } from "@/utils/config/variables";

/**
 * Axios instance for the cilo-api REST API.
 * - Request interceptor: attach Bearer token from the persisted session.
 * - Response interceptor: unwrap the envelope body ({success,message,data,meta}).
 * - On 401: clear the session and redirect to /login.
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
  return config;
});

http.interceptors.response.use(
  // Return the envelope body directly; services read `.data` from it.
  (response) => response.data as unknown as typeof response,
  (error: AxiosError<ApiEnvelope<unknown>>) => {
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
