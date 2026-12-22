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
    `SELECT COUNT(*) AS total FROM milo.conversations cv ${where}`,
    values
  );
  const rows = await query<Conversation>(
    `SELECT cv.*, cv.nik AS user_nik
     FROM milo.conversations cv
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
     FROM milo.conversations cv
     WHERE cv.id = $1::bigint AND cv.deleted_at IS NULL`,
    [id]
  );
  return rows.rows[0] ?? null;
}

export async function findMessages(conversationId: string): Promise<Message[]> {
  const rows = await query<Message>(
    `SELECT * FROM milo.messages WHERE conversation_id = $1::bigint AND deleted_at IS NULL ORDER BY created_at ASC`,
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
     FROM milo.feedbacks f
     WHERE f.deleted_at IS NULL
       AND f.message_id IN (SELECT id FROM milo.messages WHERE conversation_id = $1::bigint AND deleted_at IS NULL)`,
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
     FROM milo.message_citations mc
     LEFT JOIN milo.document_chunks c ON c.id = mc.chunk_id
     LEFT JOIN milo.documents d ON d.id = c.document_id AND d.deleted_at IS NULL
     WHERE mc.deleted_at IS NULL
       AND mc.message_id IN (SELECT id FROM milo.messages WHERE conversation_id = $1::bigint AND deleted_at IS NULL)
     ORDER BY mc.position ASC`,
    [conversationId]
  );
  return rows.rows;
}

/** Mime -> short document kind (mirrors helper.DocumentTypeLabel in milo-api). */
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
 * a TS mirror of citationToData/citationLocationLine in milo-api so the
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

  // Raw rows per message first — the same-document merge runs per message.
  const rowsByMessage = new Map<string, CitationRow[]>();
  for (const citation of citations) {
    const list = rowsByMessage.get(citation.message_id) ?? [];
    list.push(citation);
    rowsByMessage.set(citation.message_id, list);
  }

  return {
    conversation,
    messages: messages.map((message) => {
      // DROID.md fix-list terbaru: feedback hanya tampil bila diisi —
      // unrated messages carry no feedback key at all.
      const feedback = feedbacks.get(message.id);
      return {
        ...message,
        citations: mergeMessageCitations(rowsByMessage.get(message.id) ?? []),
        ...(feedback ? { feedback: feedback.rating, feedback_note: feedback.note ?? undefined } : {}),
      };
    }),
  };
}

/** Keep the first occurrence of every non-empty trimmed value, preserving order. */
function distinctTrimmed(values: (string | null)[]): string[] {
  const distinct: string[] = [];
  const seen = new Set<string>();
  for (const value of values) {
    const trimmed = (value ?? "").trim();
    if (!trimmed) continue;
    const key = trimmed.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    distinct.push(trimmed);
  }
  return distinct;
}

/** Indonesian list join: "a dan b" for two, "a, b, dan c" from three on. */
function joinIndonesianList(items: string[]): string {
  if (items.length === 0) return "";
  if (items.length === 1) return items[0];
  if (items.length === 2) return `${items[0]} dan ${items[1]}`;
  return `${items.slice(0, -1).join(", ")}, dan ${items[items.length - 1]}`;
}

/** Shape one citation row for the transcript (the pre-merge single chip). */
function citationFromRow(citation: CitationRow): Citation {
  const sourceType = citation.chunk_id ? "document" : "faq";
  return {
    source_type: sourceType,
    source_id: citation.chunk_id ?? citation.faq_id ?? "",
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
  };
}

/**
 * Combined one-line position of a MERGED same-document chip (mirror of
 * citationLocationLine in milo-api): every distinct page as
 * "Hal. 2 dan 6", then the distinct babs, then the distinct pasal labels
 * — "Hal. 3 dan 12 Bab IV Pasal 14 ayat (1), Pasal 15".
 */
function mergedCitationLocation(rows: CitationRow[]): string {
  const pages: number[] = [];
  for (const row of rows) {
    if (row.page_number > 0 && !pages.includes(row.page_number)) pages.push(row.page_number);
  }
  const babs = distinctTrimmed(rows.map((row) => row.bab));
  const pasals = distinctTrimmed(rows.map((row) => row.pasal));
  const lead: string[] = [];
  if (pages.length > 0) lead.push(`Hal. ${joinIndonesianList(pages.map((page) => String(page)))}`);
  if (babs.length > 0) lead.push(babs.join(", "));
  if (lead.length === 0) return pasals.join(", ");
  if (pasals.length === 0) return lead.join(" ");
  return `${lead.join(" ")} ${pasals.join(", ")}`;
}

/**
 * The merged chip's flat snippet: the GABUNGAN of every row's quote
 * (DROID.md fix-list terbaru: "untuk snippet lebih baik gabungan antar
 * masing-masing data snippets") — empty quotes and duplicates fall away,
 * order is kept, and the ellipsis separator marks each position boundary.
 */
function joinCitationSnippets(rows: CitationRow[]): string {
  const parts: string[] = [];
  const seen = new Set<string>();
  for (const row of rows) {
    const text = (row.snippet ?? "").trim();
    if (!text) continue;
    const key = text.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    parts.push(text);
  }
  return parts.join(" … ");
}

/**
 * DROID.md fix-list terbaru ("untuk detail chat, sitasinya masih terpisah
 * ... apabila dokumen sama maka digabung dan menggunakan snippets kemudian
 * untuk snippet lebih baik gabungan antar masing-masing data snippets
 * (sama seperti send message)"): message_citations stores ONE ROW PER
 * position, so the raw transcript used to show the same document as
 * several separate chips. Rows of the SAME document now merge into ONE
 * chip — a TS mirror of mergeCitationsByDocument in milo-api so the admin
 * transcript shows the exact chips the chat API (send message) sends:
 * the combined location lists every cited position, snippets[] carries
 * each row's quote with its own page and pasal label, and the flat
 * snippet is the combination of those quotes. Untitled rows stay verbatim.
 * The grouping key is title + version (docs/my_concern_sitasi.md Langkah
 * 4): two ACTIVE versions of one title stay TWO chips, mirroring the
 * Go-side rule — never one mixed chip whose location blends both
 * versions' pages.
 */
function mergeMessageCitations(rows: CitationRow[]): Citation[] {
  const groups: { base: CitationRow; rows: CitationRow[] }[] = [];
  const index = new Map<string, number>();
  let untitled = 0;
  for (const row of rows) {
    let key = (row.document_title ?? "").trim().toLowerCase();
    if (!key) key = `\u0000${untitled++}`; // untitled rows cannot be grouped
    else key += `\u0000${(row.document_version ?? "").trim().toLowerCase()}`;
    const existing = index.get(key);
    if (existing === undefined) {
      index.set(key, groups.length);
      groups.push({ base: row, rows: [row] });
      continue;
    }
    groups[existing].rows.push(row);
  }
  return groups.map((group) => {
    const chip = citationFromRow(group.base);
    if (group.rows.length < 2) return chip;
    return {
      ...chip,
      location: mergedCitationLocation(group.rows) || undefined,
      snippet: joinCitationSnippets(group.rows),
      snippets: group.rows.map((row) => ({
        text: row.snippet ?? "",
        page: row.page_number > 0 ? row.page_number : undefined,
        label: (row.pasal ?? "").trim() || undefined,
      })),
    };
  });
}
