import { KEYS, redis } from "../redis";
import { query } from "../pool";
import type { SystemSettings } from "@/types";

// Settings module: the single system_settings row (id=1). Updates also
// rewrite the no-TTL chatbot:cache:system_settings Redis copy so the setting
// middleware in cilo-api picks the new values up without a DB read
// (DROID.md fix-list: cache hanya berubah ketika settings diubah lagi).

export async function getSettings(): Promise<SystemSettings> {
  const rows = await query<SystemSettings>(
    `SELECT threshold, timeout_seconds, page_size FROM cilo.system_settings WHERE id = 1 AND deleted_at IS NULL`
  );
  if (rows.rows[0]) return rows.rows[0];
  return { threshold: 50, timeout_seconds: 5, page_size: 10 };
}

export async function updateSettings(
  patch: Partial<SystemSettings> & { updatedBy?: string | null }
): Promise<SystemSettings> {
  const sets: string[] = ["updated_at = NOW()"];
  const values: unknown[] = [];
  if (patch.threshold !== undefined) {
    values.push(patch.threshold);
    sets.push(`threshold = $${values.length}`);
  }
  if (patch.timeout_seconds !== undefined) {
    values.push(patch.timeout_seconds);
    sets.push(`timeout_seconds = $${values.length}`);
  }
  if (patch.page_size !== undefined) {
    values.push(patch.page_size);
    sets.push(`page_size = $${values.length}`);
  }
  if (patch.updatedBy !== undefined) {
    values.push(patch.updatedBy);
    sets.push(`updated_by = $${values.length}::bigint`);
  }

  const rows = await query<SystemSettings>(
    `UPDATE cilo.system_settings SET ${sets.join(", ")} WHERE id = 1
     RETURNING threshold, timeout_seconds, page_size`,
    values
  );
  const settings = rows.rows[0] ?? (await getSettings());
  await storeCache(settings);
  return settings;
}

/** Write the sanitized settings copy to Redis (no TTL). */
export async function storeCache(settings: SystemSettings): Promise<void> {
  try {
    await redis.set(
      KEYS.settingsCache,
      JSON.stringify({
        threshold: settings.threshold,
        timeout_seconds: settings.timeout_seconds,
        page_size: settings.page_size,
      })
    );
  } catch (err) {
    console.warn("[settings] cache write failed:", err);
  }
}
