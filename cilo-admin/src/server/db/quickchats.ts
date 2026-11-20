import { query } from "../pool";
import type { QuickChat, QuickChatCategory } from "@/types";

// Quick chats module (Master Chat Cepat). Instant-reply "/" commands with an
// optional tag category; the portal reads them through cilo-api's public
// /v1/portal/quick-chats, this module is the admin side. Deletes are soft
// (deleted_at, no hard delete): a deleted chip's shortcut and a deleted
// tag's name keep their values with a "_deleted_on_<epoch>" tombstone suffix
// (DROID.md fix-list terbaru: {value}_deleted_on_{timestamp}) so the unique
// slots are immediately reusable.

export async function findAll(): Promise<(QuickChat & { category: QuickChatCategory | null })[]> {
  const rows = await query<QuickChat & { category: QuickChatCategory | null }>(
    `SELECT q.*, row_to_json(qc.*) AS category
     FROM cilo.quick_chats q
     LEFT JOIN cilo.quick_chat_categories qc ON qc.id = q.category_id AND qc.deleted_at IS NULL
     WHERE q.deleted_at IS NULL
     ORDER BY q.created_at ASC`
  );
  return rows.rows;
}

export async function findByID(id: string): Promise<QuickChat | null> {
  const rows = await query<QuickChat>(
    `SELECT * FROM cilo.quick_chats WHERE id = $1::bigint AND deleted_at IS NULL`,
    [id]
  );
  return rows.rows[0] ?? null;
}

export async function shortcutTaken(shortcut: string, excludeId?: string): Promise<boolean> {
  const values: unknown[] = [shortcut.toLowerCase()];
  let sql = `SELECT COUNT(*) AS total FROM cilo.quick_chats WHERE LOWER(shortcut) = $1 AND deleted_at IS NULL`;
  if (excludeId) {
    values.push(excludeId);
    sql += ` AND id <> $2::bigint`;
  }
  const rows = await query<{ total: string }>(sql, values);
  return Number(rows.rows[0]?.total ?? 0) > 0;
}

export interface QuickChatInput {
  categoryId: string | null;
  shortcut: string;
  title: string;
  message: string;
  status: string;
}

export async function createQuickChat(input: QuickChatInput): Promise<QuickChat> {
  const rows = await query<QuickChat>(
    `INSERT INTO cilo.quick_chats (category_id, shortcut, title, message, status, created_at, updated_at)
     VALUES ($1::bigint, $2, $3, $4, $5, NOW(), NOW())
     RETURNING *`,
    [input.categoryId, input.shortcut, input.title, input.message, input.status]
  );
  return rows.rows[0];
}

export async function updateQuickChat(
  id: string,
  patch: Partial<Pick<QuickChat, "shortcut" | "title" | "message" | "status">> & {
    categoryId?: string | null;
    usageCount?: number;
  }
): Promise<QuickChat> {
  const sets: string[] = ["updated_at = NOW()"];
  const values: unknown[] = [];

  const add = (column: string, value: unknown, cast = "") => {
    values.push(value);
    sets.push(`${column} = $${values.length}${cast}`);
  };

  if (patch.categoryId !== undefined) add("category_id", patch.categoryId, "::bigint");
  if (patch.shortcut !== undefined) add("shortcut", patch.shortcut);
  if (patch.title !== undefined) add("title", patch.title);
  if (patch.message !== undefined) add("message", patch.message);
  if (patch.status !== undefined) add("status", patch.status);
  if (patch.usageCount !== undefined) add("usage_count", patch.usageCount);

  values.push(id);
  const rows = await query<QuickChat>(
    `UPDATE cilo.quick_chats SET ${sets.join(", ")} WHERE id = $${values.length}::bigint RETURNING *`,
    values
  );
  return rows.rows[0];
}

/** Soft delete (GORM deleted_at semantics, no hard delete): the unique
 *  shortcut keeps its value and gains the "_deleted_on_<epoch>" tombstone
 *  suffix (DROID.md fix-list terbaru: {value}_deleted_on_{timestamp}) so the
 *  "/" command can be reused. */
export async function deleteQuickChat(id: string): Promise<void> {
  await query(
    `UPDATE cilo.quick_chats
     SET deleted_at = NOW(), updated_at = NOW(),
         shortcut = shortcut || '_deleted_on_' || (EXTRACT(EPOCH FROM NOW()))::BIGINT::TEXT
     WHERE id = $1::bigint AND deleted_at IS NULL`,
    [id]
  );
}

// --- Quick chat categories (tag filter groups) -------------------------------

export async function findAllCategories(): Promise<QuickChatCategory[]> {
  const rows = await query<QuickChatCategory>(
    `SELECT * FROM cilo.quick_chat_categories WHERE deleted_at IS NULL ORDER BY sort_order ASC`
  );
  return rows.rows;
}

export async function findCategoryByID(id: string): Promise<QuickChatCategory | null> {
  const rows = await query<QuickChatCategory>(
    `SELECT * FROM cilo.quick_chat_categories WHERE id = $1::bigint AND deleted_at IS NULL`,
    [id]
  );
  return rows.rows[0] ?? null;
}

export async function categoryNameTaken(name: string, excludeId?: string): Promise<boolean> {
  const values: unknown[] = [name.toLowerCase()];
  let sql = `SELECT COUNT(*) AS total FROM cilo.quick_chat_categories WHERE LOWER(name) = $1 AND deleted_at IS NULL`;
  if (excludeId) {
    values.push(excludeId);
    sql += ` AND id <> $2::bigint`;
  }
  const rows = await query<{ total: string }>(sql, values);
  return Number(rows.rows[0]?.total ?? 0) > 0;
}

export async function createQuickChatCategory(input: { name: string; sortOrder: number }): Promise<QuickChatCategory> {
  const rows = await query<QuickChatCategory>(
    `INSERT INTO cilo.quick_chat_categories (name, sort_order, created_at)
     VALUES ($1, $2, NOW()) RETURNING *`,
    [input.name, input.sortOrder]
  );
  return rows.rows[0];
}

export async function updateQuickChatCategory(
  id: string,
  patch: { name?: string; sortOrder?: number }
): Promise<QuickChatCategory> {
  const sets: string[] = [];
  const values: unknown[] = [];
  if (patch.name !== undefined) {
    values.push(patch.name);
    sets.push(`name = $${values.length}`);
  }
  if (patch.sortOrder !== undefined) {
    values.push(patch.sortOrder);
    sets.push(`sort_order = $${values.length}`);
  }
  values.push(id);
  const rows = await query<QuickChatCategory>(
    `UPDATE cilo.quick_chat_categories SET ${sets.join(", ")} WHERE id = $${values.length}::bigint RETURNING *`,
    values
  );
  return rows.rows[0];
}

/** Soft delete (GORM deleted_at semantics, no hard delete). The FK to
 *  quick_chats never fires now — chips keep their category_id, but the tag
 *  disappears from every deleted_at-filtered list; the unique name keeps its
 *  value and gains the "_deleted_on_<epoch>" tombstone suffix (DROID.md
 *  fix-list terbaru: {value}_deleted_on_{timestamp}), freeing the slot so
 *  the tag name can be reused. */
export async function deleteQuickChatCategory(id: string): Promise<void> {
  await query(
    `UPDATE cilo.quick_chat_categories
     SET deleted_at = NOW(), name = name || '_deleted_on_' || (EXTRACT(EPOCH FROM NOW()))::BIGINT::TEXT
     WHERE id = $1::bigint AND deleted_at IS NULL`,
    [id]
  );
}
