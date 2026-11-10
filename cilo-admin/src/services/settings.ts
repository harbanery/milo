import { apiGet, apiPut } from "@/lib/http";
import type { SystemSettings } from "@/types";

/** Mirrors setting.UpdateSettingsRequest — every field is optional. */
export interface SystemSettingsInput {
  threshold?: number;
  timeout_seconds?: number;
  page_size?: number;
}

export function getSettings(): Promise<SystemSettings> {
  return apiGet<SystemSettings>("/admin/settings");
}

export function updateSettings(
  payload: SystemSettingsInput
): Promise<SystemSettings> {
  return apiPut<SystemSettings>("/admin/settings", payload);
}
