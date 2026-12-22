import { query } from "../pool";
import type { AuditLog } from "@/types";

// Audit log reader. Entries are written by recordAudit() in server/audit.ts
// (this app) and by the remaining mutations still served by milo-api.

export interface AuditFilter {
  module: string;
  action: string;
  result: string;
  start: Date | null;
  end: Date | null;
  page: number;
  pageSize: number;
}

export async function findAll(filter: AuditFilter): Promise<{ items: AuditLog[]; total: number }> {
  const conditions: string[] = ["deleted_at IS NULL"];
  const values: unknown[] = [];

  const add = (sql: string, value: unknown) => {
    values.push(value);
    conditions.push(sql.replace("?", `$${values.length}`));
  };

  if (filter.module) add("module = ?", filter.module);
  if (filter.action) add("action = ?", filter.action);
  if (filter.result) add("result = ?", filter.result);
  if (filter.start) add("created_at >= ?::timestamptz", filter.start.toISOString());
  if (filter.end) add("created_at <= ?::timestamptz", filter.end.toISOString());

  const where = conditions.length ? `WHERE ${conditions.join(" AND ")}` : "";
  const total = await query<{ total: string }>(
    `SELECT COUNT(*) AS total FROM milo.audit_logs ${where}`,
    values
  );
  const rows = await query<AuditLog>(
    `SELECT * FROM milo.audit_logs ${where}
     ORDER BY created_at DESC
     LIMIT $${values.length + 1} OFFSET $${values.length + 2}`,
    [...values, filter.pageSize, (filter.page - 1) * filter.pageSize]
  );
  return { items: rows.rows, total: Number(total.rows[0]?.total ?? 0) };
}

/** Parse a start/end filter: RFC3339 or YYYY-MM-DD (end gets end-of-day). */
export function parseTimeParam(value: string, endOfDay = false): Date | null {
  let parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return null;
  if (endOfDay && /^\d{4}-\d{2}-\d{2}$/.test(value.trim())) {
    parsed = new Date(parsed.getTime() + 24 * 3600 * 1000 - 1);
  }
  return parsed;
}
