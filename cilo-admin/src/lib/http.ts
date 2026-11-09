import axios, { type AxiosError, type AxiosRequestConfig } from "axios";
import { useSession } from "@/features/web/hooks/useSession";
import { API_URL } from "@/utils/config/variables";
import type { ApiEnvelope, PaginationMeta } from "@/types";

// Single axios instance for the cilo-api backend.
const http = axios.create({
  baseURL: API_URL,
  timeout: 120000,
});

// Attach the Bearer token from the persisted session store.
http.interceptors.request.use((config) => {
  const token = useSession.getState().token;
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

// On 401 clear the session and force redirect to /login.
http.interceptors.response.use(
  (response) => response,
  (error: AxiosError<ApiEnvelope<unknown>>) => {
    if (error.response?.status === 401 && typeof window !== "undefined") {
      useSession.getState().logout();
      if (!window.location.pathname.startsWith("/login")) {
        window.location.replace("/login");
      }
    }
    return Promise.reject(error);
  }
);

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
