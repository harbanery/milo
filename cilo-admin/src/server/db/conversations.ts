import { escapeLike } from "../http";
import { query } from "../pool";
import type { Citation, Conversation, ConversationDetail, Message } from "@/types";

// Conversations module (read-only admin transcript viewer). DROID.md
// fix-list: users is ADMIN-only — employee identity rides the JWT, so rows
// carry nik + the user_name snapshot frozen at creation (no users join);
// citations are grouped per BOT message.

export async function findAll(filter: {
  search: string;
  page: number;
  pageSize: number;
}): Promise<{ items: Conversation[]; total: number }> {
  const conditions: string[] = ["cv.deleted_at IS NULL"];
  const values: unknown[] = [];

  if (filter.search) {
    const like = `%${escapeLike(filter.search)}%`;
    values.push(like, like, like);
    const [a, b, c] = [values.length - 2, values.length - 1, values.length].map((i) => `$${i}`);
    conditions.push(`(cv.user_name ILIKE ${a} OR cv.nik ILIKE ${b} OR cv.code ILIKE ${c})`);
  }
  const where = conditions.length ? `WHERE ${conditions.join(" AND ")}` : "";

  const total = await query<{ total: string }>(
    `SELECT COUNT(*) AS total FROM cilo.conversations cv ${where}`,
    values
  );
  const rows = await query<Conversation>(
    `SELECT cv.*, cv.nik AS user_nik
     FROM cilo.conversations cv
     ${where}
     ORDER BY COALESCE(cv.started_at, cv.created_at) DESC
     LIMIT $${values.length + 1} OFFSET $${values.length + 2}`,
    [...values, filter.pageSize, (filter.page - 1) * filter.pageSize]
  );
  return { items: rows.rows, total: Number(total.rows[0]?.total ?? 0) };
}

export async function findByID(id: string): Promise<Conversation | null> {
  const rows = await query<Conversation>(
    `SELECT cv.*, cv.nik AS user_nik
     FROM cilo.conversations cv
     WHERE cv.id = $1::bigint AND cv.deleted_at IS NULL`,
    [id]
  );
  return rows.rows[0] ?? null;
}

export async function findMessages(conversationId: string): Promise<Message[]> {
  const rows = await query<Message>(
    `SELECT * FROM cilo.messages WHERE conversation_id = $1::bigint AND deleted_at IS NULL ORDER BY created_at ASC`,
    [conversationId]
  );
  return rows.rows;
}

/** Citations of every message in the conversation, position-ordered. */
export async function findCitations(conversationId: string): Promise<(Citation & { message_id: string; chunk_id: string | null; faq_id: string | null })[]> {
  const rows = await query<Citation & { message_id: string; chunk_id: string | null; faq_id: string | null }>(
    `SELECT mc.*
     FROM cilo.message_citations mc
     WHERE mc.deleted_at IS NULL
       AND mc.message_id IN (SELECT id FROM cilo.messages WHERE conversation_id = $1::bigint AND deleted_at IS NULL)
     ORDER BY mc.position ASC`,
    [conversationId]
  );
  return rows.rows;
}

/** Build the {conversation, messages[]} detail with citations attached. */
export async function getDetail(id: string): Promise<ConversationDetail | null> {
  const conversation = await findByID(id);
  if (!conversation) return null;

  const [messages, citations] = await Promise.all([findMessages(id), findCitations(id)]);

  const byMessage = new Map<string, Citation[]>();
  for (const citation of citations) {
    const sourceType = citation.chunk_id ? "document" : "faq";
    const sourceId = citation.chunk_id ?? citation.faq_id ?? "";
    const list = byMessage.get(citation.message_id) ?? [];
    list.push({
      source_type: sourceType,
      source_id: sourceId,
      document_title: citation.document_title,
      document_version: citation.document_version,
      page_number: citation.page_number,
      bab: citation.bab,
      pasal: citation.pasal,
      snippet: citation.snippet,
      position: citation.position,
    });
    byMessage.set(citation.message_id, list);
  }

  return {
    conversation,
    messages: messages.map((message) => ({ ...message, citations: byMessage.get(message.id) ?? [] })),
  };
}
