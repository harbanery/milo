import axios, { type AxiosError, type AxiosRequestConfig } from "axios";
import { useSession } from "@/features/web/hooks/useSession";
import { API_URL } from "@/utils/config/variables";
import { logClientAccess } from "@/lib/clientLogger";
import type { ApiEnvelope, PaginationMeta } from "@/types";

// Timestamp attached by the request interceptor so the response interceptor
// can log one access line per call (client-side request/response logger).
declare module "axios" {
  export interface AxiosRequestConfig {
    __startedAt?: number;
  }
}

// Single axios instance for the cilo-api backend.
const http = axios.create({
  baseURL: API_URL,
  timeout: 120000,
});

// Attach the Bearer token from the persisted session store + start the clock.
http.interceptors.request.use((config) => {
  const token = useSession.getState().token;
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  config.__startedAt = Date.now();
  return config;
});

// Log every response (2xx and failures) via the client logger, then clear the
// session on 401 and force redirect to /login.
http.interceptors.response.use(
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
    return response;
  },
  (error: AxiosError<ApiEnvelope<unknown>>) => {
    const config = error.config;
    if (config) {
      logClientAccess({
        method: (config.method ?? "get").toUpperCase(),
        path: requestPath(config),
        status: error.response?.status ?? 0,
        duration_ms: Date.now() - (config.__startedAt ?? Date.now()),
        message:
          error.response?.data?.message ??
          (error.code ? `${error.code}: ${error.message}` : error.message),
      });
    }
    if (error.response?.status === 401 && typeof window !== "undefined") {
      useSession.getState().logout();
      if (!window.location.pathname.startsWith("/login")) {
        window.location.replace("/login");
      }
    }
    return Promise.reject(error);
  }
);

/** Path only (no query, no credentials): "http://host/api/v1/x?q=1" → "/api/v1/x". */
function requestPath(config: { url?: string; baseURL?: string }): string {
  const full = `${config.baseURL ?? ""}${config.url ?? "/"}`;
  try {
    return new URL(full, "http://cilo.invalid").pathname;
  } catch {
    return full;
  }
}

export interface ApiListResult<T> {
  items: T[];
  meta: PaginationMeta | null;
}

// Extract a human readable message from an axios/envelope error.
export function getErrorMessage(error: unknown): string {
  if (axios.isAxiosError(error)) {
    const envelope = error.response?.data as ApiEnvelope<unknown> | undefined;
    if (envelope?.message) return envelope.message;
    return error.message;
  }
  if (error instanceof Error && error.message) return error.message;
  return "Terjadi kesalahan tak terduga. Silakan coba lagi.";
}

// Helpers that unwrap the {success,message,data,meta} envelope.
export async function apiGet<T>(
  url: string,
  params?: AxiosRequestConfig["params"]
): Promise<T> {
  const response = await http.get<ApiEnvelope<T>>(url, { params });
  return response.data.data;
}

export async function apiGetList<T>(
  url: string,
  params?: AxiosRequestConfig["params"]
): Promise<ApiListResult<T>> {
  const response = await http.get<ApiEnvelope<T[]>>(url, { params });
  return { items: response.data.data ?? [], meta: response.data.meta ?? null };
}

export async function apiPost<T>(
  url: string,
  data?: unknown,
  config?: AxiosRequestConfig
): Promise<T> {
  const response = await http.post<ApiEnvelope<T>>(url, data, config);
  return response.data.data;
}

export async function apiPut<T>(url: string, data?: unknown): Promise<T> {
  const response = await http.put<ApiEnvelope<T>>(url, data);
  return response.data.data;
}

export async function apiDelete(url: string): Promise<void> {
  await http.delete<ApiEnvelope<unknown>>(url);
}
