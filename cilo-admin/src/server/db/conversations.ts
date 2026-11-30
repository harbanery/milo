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

/** Feedback rating row of a rated BOT message (feedbacks.message_id is
 *  unique, so one row max per message). */
type FeedbackRow = {
  message_id: string;
  rating: boolean;
  note: string | null;
};

/** Feedbacks of the conversation's messages, keyed by message id (DROID.md
 *  fix-list terbaru: "untuk detail conversation tampilkan feedback yang
 *  diisi, jika di message tidak ada, maka tidak tampilkan di response") —
 *  unrated messages simply stay out of the map. */
export async function findFeedbacks(conversationId: string): Promise<Map<string, FeedbackRow>> {
  const rows = await query<FeedbackRow>(
    `SELECT f.message_id, f.rating, f.note
     FROM cilo.feedbacks f
     WHERE f.deleted_at IS NULL
       AND f.message_id IN (SELECT id FROM cilo.messages WHERE conversation_id = $1::bigint AND deleted_at IS NULL)`,
    [conversationId]
  );
  return new Map(rows.rows.map((row) => [row.message_id, row]));
}

/** Raw message_citations row joined with its live document metadata. The
 *  structured page_number/bab/pasal columns ride here (DROID.md fix-list
 *  !IMPORTANT: they are merged into the combined `location` and never
 *  leave the API as separate keys). */
type CitationRow = Omit<
  Citation,
  "document_file_name" | "document_type" | "location"
> & {
  message_id: string;
  chunk_id: string | null;
  faq_id: string | null;
  document_file_name: string | null;
  document_mime: string | null;
  page_number: number;
  bab: string | null;
  pasal: string | null;
};

/** Citations of every message in the conversation, position-ordered. */
export async function findCitations(conversationId: string): Promise<CitationRow[]> {
  const rows = await query<CitationRow>(
    `SELECT mc.*, d.file_name AS document_file_name, d.mime_type AS document_mime
     FROM cilo.message_citations mc
     LEFT JOIN cilo.document_chunks c ON c.id = mc.chunk_id
     LEFT JOIN cilo.documents d ON d.id = c.document_id AND d.deleted_at IS NULL
     WHERE mc.deleted_at IS NULL
       AND mc.message_id IN (SELECT id FROM cilo.messages WHERE conversation_id = $1::bigint AND deleted_at IS NULL)
     ORDER BY mc.position ASC`,
    [conversationId]
  );
  return rows.rows;
}

/** Mime -> short document kind (mirrors helper.DocumentTypeLabel in cilo-api). */
const DOCUMENT_TYPE_BY_MIME: Record<string, string> = {
  "application/pdf": "pdf",
  "application/vnd.openxmlformats-officedocument.presentationml.presentation": "pptx",
  "application/vnd.openxmlformats-officedocument.wordprocessingml.document": "docx",
  "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": "xlsx",
  "application/vnd.ms-excel": "xls",
  "application/msword": "doc",
  "text/plain": "txt",
};

/** Resolve the citation document kind from the mime, falling back to the file extension. */
function documentType(mime: string | null, fileName: string | null): string {
  const byMime = DOCUMENT_TYPE_BY_MIME[(mime ?? "").trim().toLowerCase()];
  if (byMime) return byMime;
  const ext = (fileName ?? "").trim().toLowerCase().split(".").pop() ?? "";
  return ["pdf", "pptx", "docx", "xlsx", "xls", "doc", "txt"].includes(ext) ? ext : "";
}

/**
 * Combined one-line citation position (DROID.md fix-list !IMPORTANT:
 * "takeout halaman (page_number), bab, pasal, ayat beserta huruf di
 * response & karena sudah menggabungkan jadi satu (namanya location)") —
 * a TS mirror of citationToData/citationLocationLine in cilo-api so the
 * admin transcript shows the exact string the portal/mobile bubbles
 * carry: the page leads as "Hal. N", the bab follows, then the pasal
 * label(s). Merged file-request rows already store the joined pasal list
 * in the pasal column, so the same call reproduces their combined value.
 */
function citationLocation(pageNumber: number, bab: string | null, pasal: string | null): string {
  const lead: string[] = [];
  if (pageNumber > 0) lead.push(`Hal. ${pageNumber}`);
  const trimmedBab = (bab ?? "").trim();
  if (trimmedBab) lead.push(trimmedBab);
  const trimmedPasal = (pasal ?? "").trim();
  if (lead.length === 0) return trimmedPasal;
  if (!trimmedPasal) return lead.join(" ");
  return `${lead.join(" ")} ${trimmedPasal}`;
}

/** Build the {conversation, messages[]} detail with citations attached. */
export async function getDetail(id: string): Promise<ConversationDetail | null> {
  const conversation = await findByID(id);
  if (!conversation) return null;

  const [messages, citations, feedbacks] = await Promise.all([
    findMessages(id),
    findCitations(id),
    findFeedbacks(id),
  ]);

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
      // DROID.md fix-list: sitasi membawa nama file lengkap + tipe dokumen
      // (pdf/pptx/txt) — diresolve live dari dokumen chunk-nya.
      document_file_name: citation.document_file_name ?? undefined,
      document_type: sourceType === "document" ? documentType(citation.document_mime, citation.document_file_name) || undefined : undefined,
      // DROID.md fix-list !IMPORTANT: structured page/bab/pasal are taken
      // out of the response — only the combined location leaves the API.
      location: citationLocation(citation.page_number, citation.bab, citation.pasal) || undefined,
      snippet: citation.snippet,
      position: citation.position,
    });
    byMessage.set(citation.message_id, list);
  }

  return {
    conversation,
    messages: messages.map((message) => {
      // DROID.md fix-list terbaru: feedback hanya tampil bila diisi —
      // unrated messages carry no feedback key at all.
      const feedback = feedbacks.get(message.id);
      return {
        ...message,
        citations: byMessage.get(message.id) ?? [],
        ...(feedback ? { feedback: feedback.rating, feedback_note: feedback.note ?? undefined } : {}),
      };
    }),
  };
}
