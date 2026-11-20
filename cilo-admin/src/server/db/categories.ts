import { query } from "../pool";
import type { Category } from "@/types";

// Categories module (Master Kategori): portal contact cards. Mirrors
// app/category in cilo-api — codes auto-increment KAT-001, KAT-002, ... and
// categories referenced by documents/FAQs cannot be deleted (409). Deletes
// are soft (deleted_at); unique fields (name, code) keep their values with
// a "_deleted_on_<epoch>" tombstone suffix so both slots stay immediately
// reusable — code is never nulled or emptied.

export async function findAll(filter: { page: number; pageSize: number }): Promise<{ items: Category[]; total: number }> {
  const total = await query<{ total: string }>(
    `SELECT COUNT(*) AS total FROM cilo.categories WHERE deleted_at IS NULL`
  );
  const rows = await query<Category>(
    `SELECT * FROM cilo.categories
     WHERE deleted_at IS NULL
     ORDER BY name ASC
     LIMIT $1 OFFSET $2`,
    [filter.pageSize, (filter.page - 1) * filter.pageSize]
  );
  return { items: rows.rows, total: Number(total.rows[0]?.total ?? 0) };
}

export async function findByID(id: string): Promise<Category | null> {
  const rows = await query<Category>(
    `SELECT * FROM cilo.categories WHERE id = $1::bigint AND deleted_at IS NULL`,
    [id]
  );
  return rows.rows[0] ?? null;
}

export async function existsByName(name: string, excludeId?: string): Promise<boolean> {
  const values: unknown[] = [name.toLowerCase()];
  let sql = `SELECT COUNT(*) AS total FROM cilo.categories WHERE LOWER(name) = $1 AND deleted_at IS NULL`;
  if (excludeId) {
    values.push(excludeId);
    sql += ` AND id <> $2::bigint`;
  }
  const rows = await query<{ total: string }>(sql, values);
  return Number(rows.rows[0]?.total ?? 0) > 0;
}

export async function existsByCode(code: string, excludeId?: string): Promise<boolean> {
  const values: unknown[] = [code.toLowerCase()];
  let sql = `SELECT COUNT(*) AS total FROM cilo.categories WHERE LOWER(code) = $1 AND deleted_at IS NULL`;
  if (excludeId) {
    values.push(excludeId);
    sql += ` AND id <> $2::bigint`;
  }
  const rows = await query<{ total: string }>(sql, values);
  return Number(rows.rows[0]?.total ?? 0) > 0;
}

/** Next sequential category code: KAT-001, KAT-002, ...
 *  MAX(code)-based: a count-based sequence would collide after a category
 *  is deleted (count shrinks, code repeats against categories_code_unique). */
export async function nextCode(): Promise<string> {
  const rows = await query<{ code: string }>(
    `SELECT COALESCE(MAX(code), '') AS code FROM cilo.categories WHERE code <> '' AND deleted_at IS NULL`
  );
  const last = rows.rows[0]?.code ?? "";
  const seq = Number(last.replace(/^KAT-/, "")) || 0;
  return `KAT-${String(seq + 1).padStart(3, "0")}`;
}

export interface CategoryInput {
  code: string;
  name: string;
  contactName: string;
  phone: string;
  serviceHours: string;
  description: string;
  status: string;
  color: string;
  icon: string;
  isDefault: boolean;
}

export async function createCategory(input: CategoryInput): Promise<Category> {
  const rows = await query<Category>(
    `INSERT INTO cilo.categories
       (code, name, contact_name, phone, service_hours, description, status, color, icon, is_default, created_at, updated_at)
     VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW(), NOW())
     RETURNING *`,
    [
      input.code,
      input.name,
      input.contactName,
      input.phone,
      input.serviceHours,
      input.description,
      input.status,
      input.color,
      input.icon,
      input.isDefault,
    ]
  );
  return rows.rows[0];
}

export async function updateCategory(id: string, patch: Record<string, unknown>): Promise<Category> {
  const sets: string[] = ["updated_at = NOW()"];
  const values: unknown[] = [];
  for (const [key, value] of Object.entries(patch)) {
    if (value === undefined) continue;
    values.push(value);
    sets.push(`${key} = $${values.length}`);
  }
  values.push(id);
  const rows = await query<Category>(
    `UPDATE cilo.categories SET ${sets.join(", ")} WHERE id = $${values.length}::bigint RETURNING *`,
    values
  );
  return rows.rows[0];
}

/** Soft delete (GORM deleted_at semantics, no hard delete): unique fields
 *  (name, code) keep their values and gain the "_deleted_on_<epoch>"
 *  tombstone suffix (DROID.md fix-list terbaru: {value}_deleted_on_{timestamp});
 *  code stays filled — never nulled or emptied. */
export async function deleteCategory(id: string): Promise<void> {
  await query(
    `UPDATE cilo.categories
     SET deleted_at = NOW(), updated_at = NOW(),
         name = name || '_deleted_on_' || (EXTRACT(EPOCH FROM NOW()))::BIGINT::TEXT,
         code = code || '_deleted_on_' || (EXTRACT(EPOCH FROM NOW()))::BIGINT::TEXT
     WHERE id = $1::bigint AND deleted_at IS NULL`,
    [id]
  );
}
