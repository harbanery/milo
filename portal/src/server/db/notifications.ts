import { query } from "../pool";
import type { Notification } from "@/types";

// Notifications module: system notices for admins (nil user_id targets all).

export async function findAll(filter: {
  unreadOnly: boolean;
  page: number;
  pageSize: number;
}): Promise<{ items: Notification[]; total: number }> {
  const where = filter.unreadOnly ? "WHERE is_read = FALSE AND deleted_at IS NULL" : "WHERE deleted_at IS NULL";

  const total = await query<{ total: string }>(
    `SELECT COUNT(*) AS total FROM milo.notifications ${where}`
  );
  const rows = await query<Notification>(
    `SELECT * FROM milo.notifications ${where}
     ORDER BY created_at DESC
     LIMIT $1 OFFSET $2`,
    [filter.pageSize, (filter.page - 1) * filter.pageSize]
  );
  return { items: rows.rows, total: Number(total.rows[0]?.total ?? 0) };
}

export async function countUnread(): Promise<number> {
  const rows = await query<{ total: string }>(
    `SELECT COUNT(*) AS total FROM milo.notifications WHERE is_read = FALSE AND deleted_at IS NULL`
  );
  return Number(rows.rows[0]?.total ?? 0);
}

export async function findByID(id: string): Promise<Notification | null> {
  const rows = await query<Notification>(
    `SELECT * FROM milo.notifications WHERE id = $1::bigint AND deleted_at IS NULL`,
    [id]
  );
  return rows.rows[0] ?? null;
}

export async function markRead(id: string): Promise<void> {
  await query(`UPDATE milo.notifications SET is_read = TRUE, read_at = NOW() WHERE id = $1::bigint`, [id]);
}

export async function markAllRead(): Promise<void> {
  await query(`UPDATE milo.notifications SET is_read = TRUE, read_at = NOW() WHERE is_read = FALSE`);
}
