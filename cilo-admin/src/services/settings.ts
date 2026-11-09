import { apiGet, apiPut } from "@/lib/http";
import type { Setting } from "@/types";

export interface SettingInput {
  key: string;
  value: string;
}

export function getSettings(): Promise<Setting[]> {
  return apiGet<Setting[]>("/admin/settings");
}

export async function updateSettings(
  settings: SettingInput[]
): Promise<void> {
  await apiPut<unknown>("/admin/settings", { settings });
}
