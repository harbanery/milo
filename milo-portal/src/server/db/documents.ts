import { KEYS, redis } from "../redis";
import { escapeLike } from "../http";
import { query } from "../pool";
import type { DocumentItem } from "@/types";

// Documents module (mirrors app/document in milo-api, which this fullstack
// admin replaced). Uploads land in Cloudinary milo/documents, the row starts
// as PERLU_DIPROSES, and the ingest worker inside milo-api consumes the
// chatbot:worker:ingest job (document_id + action ingest|reindex|delete).

export interface DocumentFilter {
  search: string;
  status: string;
  categoryId: string | null;
  page: number;
  pageSize: number;
}

const DOCUMENT_COLUMNS = `d.id, d.title, d.category_id, d.version, d.description,
  d.file_name, d.s3_key, d.file_url, d.mime_type, d.size_bytes,
  d.checksum_sha256, d.status, d.uploaded_by, d.created_at, d.updated_at,
  d.deleted_at, c.name AS category_name`;

export async function findAll(filter: DocumentFilter): Promise<{ items: DocumentItem[]; total: number }> {
  const conditions: string[] = ["d.deleted_at IS NULL"];
  const values: unknown[] = [];

  if (filter.search) {
    values.push(`%${escapeLike(filter.search)}%`);
    const i = values.length;
    conditions.push(`(d.title ILIKE $${i} OR d.description ILIKE $${i} OR d.file_name ILIKE $${i})`);
  }
  if (filter.categoryId) {
    values.push(filter.categoryId);
    conditions.push(`d.category_id = $${values.length}`);
  }
  if (filter.status) {
    values.push(filter.status);
    conditions.push(`d.status = $${values.length}`);
  }

  const where = conditions.join(" AND ");

  const totalResult = await query<{ total: string }>(
    `SELECT COUNT(*) AS total FROM milo.documents d WHERE ${where}`,
    values
  );
  const total = Number(totalResult.rows[0]?.total ?? 0);

  const rows = await query<DocumentItem>(
    `SELECT ${DOCUMENT_COLUMNS}
     FROM milo.documents d
     LEFT JOIN milo.categories c ON c.id = d.category_id
     WHERE ${where}
     ORDER BY d.created_at DESC
     LIMIT $${values.length + 1} OFFSET $${values.length + 2}`,
    [...values, filter.pageSize, (filter.page - 1) * filter.pageSize]
  );

  return { items: rows.rows, total };
}

export async function findByID(id: string): Promise<(DocumentItem & { category_name: string | null }) | null> {
  const rows = await query<DocumentItem & { category_name: string | null }>(
    `SELECT ${DOCUMENT_COLUMNS}
     FROM milo.documents d
     LEFT JOIN milo.categories c ON c.id = d.category_id
     WHERE d.id = $1 AND d.deleted_at IS NULL`,
    [id]
  );
  return rows.rows[0] ?? null;
}

export interface CreateDocumentInput {
  title: string;
  categoryId: string | null;
  version: string;
  description: string;
  fileName: string;
  s3Key: string;
  fileUrl: string;
  mimeType: string;
  sizeBytes: number;
  checksum: string;
  uploadedBy: string | null;
}

export async function createDocument(input: CreateDocumentInput): Promise<DocumentItem> {
  const rows = await query<DocumentItem>(
    `INSERT INTO milo.documents
       (title, category_id, version, description, file_name, s3_key, file_url,
        mime_type, size_bytes, checksum_sha256, status, uploaded_by, created_at, updated_at)
     VALUES ($1, $2::bigint, $3, $4, $5, $6, $7, $8, $9, $10, 'PERLU_DIPROSES', $11::bigint, NOW(), NOW())
     RETURNING *`,
    [
      input.title,
      input.categoryId,
      input.version,
      input.description,
      input.fileName,
      input.s3Key,
      input.fileUrl,
      input.mimeType,
      input.sizeBytes,
      input.checksum,
      input.uploadedBy,
    ]
  );
  return rows.rows[0];
}

/** Soft delete (GORM deleted_at semantics). */
export async function softDelete(id: string): Promise<void> {
  await query(
    `UPDATE milo.documents SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`,
    [id]
  );
}

/** Soft delete the chunks (GORM deleted_at semantics — no hard delete
 *  anywhere; re-ingest recreates fresh rows). */
export async function deleteChunks(id: string): Promise<void> {
  await query(
    `UPDATE milo.document_chunks SET deleted_at = NOW() WHERE document_id = $1 AND deleted_at IS NULL`,
    [id]
  );
}

export async function markPending(id: string): Promise<void> {
  await query(`UPDATE milo.documents SET status = 'PERLU_DIPROSES', updated_at = NOW() WHERE id = $1`, [id]);
}

/** Record an ingest_jobs row (DROID.md Â§2B processing history). */
export async function createIngestJobRow(documentId: string): Promise<void> {
  await query(
    `INSERT INTO milo.ingest_jobs (document_id, status, attempt, error_message, created_at)
     VALUES ($1::bigint, 'ANTRE', 0, '', NOW())`,
    [documentId]
  );
}

/** Push a job to chatbot:worker:ingest (LPUSH, BRPOP-consumed by the Go worker).
 *
 * DROID.md fix-list: "discarding malformed job ... cannot unmarshal number
 * into Go struct field Job.document_id of type string". The worker's Job
 * struct expects {"document_id":"18"} (JSON string), but a row id read back
 * from a `RETURNING *` can be a JS number (the pg bigint parser in pool.ts),
 * which JSON.stringify then emits as `"document_id":18`. Coerce both ids to
 * decimal strings here so the queue payload always matches the contract. */
export async function pushIngestJob(
  payload:
    | { documentId: string | number; action: "ingest" | "reindex" | "delete" }
    | { faqId: string | number; action: "faq_embed" }
): Promise<void> {
  const job =
    "documentId" in payload
      ? { document_id: String(payload.documentId), action: payload.action }
      : { faq_id: String(payload.faqId), action: payload.action };
  await redis.lpush(KEYS.ingestQueue, JSON.stringify(job));
}

export async function categoryExists(id: string): Promise<boolean> {
  const rows = await query<{ total: string }>(
    `SELECT COUNT(*) AS total FROM milo.categories WHERE id = $1::bigint AND deleted_at IS NULL`,
    [id]
  );
  return Number(rows.rows[0]?.total ?? 0) > 0;
}

export async function categoryCountReferences(id: string): Promise<{ documents: number; faqs: number }> {
  const docs = await query<{ total: string }>(
    `SELECT COUNT(*) AS total FROM milo.documents WHERE category_id = $1::bigint AND deleted_at IS NULL`,
    [id]
  );
  const faqs = await query<{ total: string }>(
    `SELECT COUNT(*) AS total FROM milo.faqs WHERE category_id = $1::bigint AND deleted_at IS NULL`,
    [id]
  );
  return {
    documents: Number(docs.rows[0]?.total ?? 0),
    faqs: Number(faqs.rows[0]?.total ?? 0),
  };
}
