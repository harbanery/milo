import { query } from "../pool";

// Admin identity: the users row with role=ADMIN whose sso_id equals the
// configured ADMIN_EMAIL. cilo-api's ensureAdminUser bootstrap creates the
// row at startup, so it exists by the time an admin logs in here; if it does
// not (fresh DB, API never started), login recreates it the same way.

export interface AdminUserRow {
  id: string;
  sso_id: string;
  name: string;
  role: string;
}

export async function findAdminUser(ssoId: string): Promise<AdminUserRow | null> {
  const rows = await query<AdminUserRow>(
    `SELECT id, sso_id, name, role FROM cilo.users
     WHERE sso_id = $1 AND role = 'ADMIN' AND deleted_at IS NULL`,
    [ssoId]
  );
  return rows.rows[0] ?? null;
}

/** Create the Super Admin row on first login (mirrors ensureAdminUser in Go:
 * users.nik is NOT NULL + unique, so the fallback row gets the same
 * "admin:<email>" value the Go bootstrap seeds). */
export async function ensureAdminUser(ssoId: string): Promise<AdminUserRow> {
  const existing = await findAdminUser(ssoId);
  if (existing) return existing;

  const rows = await query<AdminUserRow>(
    `INSERT INTO cilo.users (sso_id, nik, name, role, is_active, created_at, updated_at)
     VALUES ($1, 'admin:' || $1, 'Super Admin', 'ADMIN', TRUE, NOW(), NOW())
     RETURNING id, sso_id, name, role`,
    [ssoId]
  );
  return rows.rows[0];
}
