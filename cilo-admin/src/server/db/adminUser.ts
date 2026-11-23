import { query } from "../pool";

// Admin identity: the users row whose sso_id equals the configured
// ADMIN_EMAIL. cilo-api's ensureAdminUser bootstrap creates the row at
// startup, so it exists by the time an admin logs in here; if it does not
// (fresh DB, API never started), login recreates it the same way.

export interface AdminUserRow {
  id: string;
  sso_id: string;
  name: string;
  role: string;
}

// Lookup by the UNIQUE key (sso_id) alone, never by (role, sso_id): a legacy
// row whose role drifted from ADMIN (e.g. SUPERADMIN) would otherwise be
// missed, and the fallback INSERT below would then collide with the unique
// index idx_cilo_users_sso_id (SQLSTATE 23505). Mirrors ensureAdminUser in
// cilo-api/config/gorm.go.
export async function findAdminUser(ssoId: string): Promise<AdminUserRow | null> {
  const rows = await query<AdminUserRow>(
    `SELECT id, sso_id, name, role FROM cilo.users
     WHERE sso_id = $1 AND deleted_at IS NULL`,
    [ssoId]
  );
  return rows.rows[0] ?? null;
}

/** Ensure the Super Admin row exists on login (mirrors ensureAdminUser in Go:
 * users.nik is NOT NULL + unique, so the fallback row gets the same
 * "admin:<email>" value the Go bootstrap seeds). The INSERT is ON CONFLICT
 * (sso_id) DO NOTHING + re-select so a concurrent creator or a legacy row
 * never turns login into a 23505; a drifted role is normalized to ADMIN. */
export async function ensureAdminUser(ssoId: string): Promise<AdminUserRow> {
  const existing = await findAdminUser(ssoId);
  if (existing) {
    if (existing.role !== "ADMIN") {
      const repaired = await query<AdminUserRow>(
        `UPDATE cilo.users SET role = 'ADMIN', updated_at = NOW()
         WHERE id = $1
         RETURNING id, sso_id, name, role`,
        [existing.id]
      );
      return repaired.rows[0] ?? { ...existing, role: "ADMIN" };
    }
    return existing;
  }

  const rows = await query<AdminUserRow>(
    `INSERT INTO cilo.users (sso_id, nik, name, role, is_active, created_at, updated_at)
     VALUES ($1, 'admin:' || $1, 'Super Admin', 'ADMIN', TRUE, NOW(), NOW())
     ON CONFLICT (sso_id) DO NOTHING
     RETURNING id, sso_id, name, role`,
    [ssoId]
  );
  if (rows.rows[0]) return rows.rows[0];

  // Conflict: the row was created concurrently (or exists soft-deleted, which
  // the full unique index still reserves). Load it and normalize its role.
  const fallback = await query<AdminUserRow>(
    `UPDATE cilo.users SET role = 'ADMIN', deleted_at = NULL, updated_at = NOW()
     WHERE sso_id = $1
     RETURNING id, sso_id, name, role`,
    [ssoId]
  );
  return fallback.rows[0];
}
