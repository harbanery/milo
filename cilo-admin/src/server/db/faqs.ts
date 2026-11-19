import { escapeLike } from "../http";
import { query } from "../pool";
import type { Faq } from "@/types";

// FAQs module. Since the fullstack split the admin app no longer calls
// Gemini itself: create/update with text changes push a faq_embed job to
// chatbot:worker:ingest and the embedded worker inside cilo-api (which owns every
// Gemini call) fills faqs.embedding + embedded_at.

export async function findAll(filter: {
  search: string;
  status: string;
  page: number;
  pageSize: number;
}): Promise<{ items: (Faq & { category_name: string | null })[]; total: number }> {
  const conditions: string[] = ["f.deleted_at IS NULL"];
  const values: unknown[] = [];

  if (filter.search) {
    values.push(`%${escapeLike(filter.search)}%`);
    conditions.push(`(f.question ILIKE $${values.length} OR f.answer ILIKE $${values.length})`);
  }
  if (filter.status) {
    values.push(filter.status);
    conditions.push(`f.status = $${values.length}`);
  }
  const where = conditions.length ? `WHERE ${conditions.join(" AND ")}` : "";

  const total = await query<{ total: string }>(
    `SELECT COUNT(*) AS total FROM cilo.faqs f ${where}`,
    values
  );
  const rows = await query<Faq & { category_name: string | null }>(
    `SELECT f.*, c.name AS category_name
     FROM cilo.faqs f
     LEFT JOIN cilo.categories c ON c.id = f.category_id
     ${where}
     ORDER BY f.created_at DESC
     LIMIT $${values.length + 1} OFFSET $${values.length + 2}`,
    [...values, filter.pageSize, (filter.page - 1) * filter.pageSize]
  );

  return { items: rows.rows, total: Number(total.rows[0]?.total ?? 0) };
}

export async function findByID(id: string): Promise<Faq | null> {
  const rows = await query<Faq>(`SELECT * FROM cilo.faqs WHERE id = $1::bigint AND deleted_at IS NULL`, [id]);
  return rows.rows[0] ?? null;
}

export interface FaqInput {
  question: string;
  answer: string;
  categoryId: string | null;
  status: string;
  createdBy?: string | null;
  updatedBy?: string | null;
}

export async function createFaq(input: FaqInput): Promise<Faq> {
  const rows = await query<Faq>(
    `INSERT INTO cilo.faqs (question, answer, category_id, status, created_by, updated_by, created_at, updated_at)
     VALUES ($1, $2, $3::bigint, $4, $5::bigint, $6::bigint, NOW(), NOW())
     RETURNING *`,
    [
      input.question,
      input.answer,
      input.categoryId,
      input.status,
      input.createdBy ?? null,
      input.updatedBy ?? input.createdBy ?? null,
    ]
  );
  return rows.rows[0];
}

export async function updateFaq(
  id: string,
  patch: Partial<Pick<Faq, "question" | "answer" | "status">> & {
    categoryId?: string | null;
    reviewedAt?: Date | null;
    updatedBy?: string | null;
  }
): Promise<Faq> {
  const sets: string[] = ["updated_at = NOW()"];
  const values: unknown[] = [];

  const add = (column: string, value: unknown, cast = "") => {
    values.push(value);
    sets.push(`${column} = $${values.length}${cast}`);
  };

  if (patch.question !== undefined) add("question", patch.question);
  if (patch.answer !== undefined) add("answer", patch.answer);
  if (patch.status !== undefined) add("status", patch.status);
  if (patch.categoryId !== undefined) add("category_id", patch.categoryId, "::bigint");
  if (patch.reviewedAt !== undefined) add("reviewed_at", patch.reviewedAt, "::timestamptz");
  if (patch.updatedBy !== undefined) add("updated_by", patch.updatedBy, "::bigint");

  values.push(id);
  const rows = await query<Faq>(
    `UPDATE cilo.faqs SET ${sets.join(", ")} WHERE id = $${values.length}::bigint RETURNING *`,
    values
  );
  return rows.rows[0];
}

/** Soft delete (GORM deleted_at semantics, no hard delete). */
export async function deleteFaq(id: string): Promise<void> {
  await query(`UPDATE cilo.faqs SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1::bigint AND deleted_at IS NULL`, [id]);
}
