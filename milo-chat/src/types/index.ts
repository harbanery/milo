/**
 * Shared types mirroring the milo-api REST contract (DROID.md schema).
 */

/** Standard API envelope returned by every milo-api endpoint (api-mobile.md):
 *  {"status": "success"|"error", "message", "data"}. */
export interface ApiEnvelope<T> {
  status: "success" | "error";
  message: string;
  data: T;
  meta?: PaginationMeta | null;
}

/** Pagination meta nested inside data on list endpoints (DROID.md fix-list:
 *  kembali ke penamaan page/page_size/total/total_pages). */
export interface PaginationMeta {
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
}

/**
 * Token identity as returned by /v1/auth/sso and /v1/auth/me (DROID.md
 * fix-list: users is ADMIN-only — employees have no users row; nik, email,
 * and fullname ride the decoded JWT, hence no id/timestamps).
 */
export interface User {
  sso_id: string;
  nik: string;
  name: string;
  email?: string;
  unit?: string | null;
  role?: string;
}

export interface SessionPayload {
  token: string;
  user: User;
}

/** Dev-mode SSO login payload (backend SSO_DEV_MODE=true; NIK required). */
export interface SsoDevPayload {
  email: string;
  name: string;
  nik: string;
  unit?: string;
}

export type MessageSender = "USER" | "BOT";

/**
 * DROID.md fix-list: feedback rating of a bot answer is a BOOLEAN —
 * true = puas, false = tidak puas (bukan string enum).
 */
export interface FeedbackPayload {
  message_id: string;
  rating: boolean;
  note?: string;
}

export interface FeedbackResult {
  message_id: string;
  rating: boolean;
  note?: string;
}

export type CitationSourceType = "document" | "faq" | "contact";

export interface Citation {
  source_type: CitationSourceType;
  source_id?: string;
  document_title?: string;
  document_version?: string;
  /** Complete stored file name + short kind (pdf/pptx/txt) of the cited document. */
  document_file_name?: string;
  document_type?: string;
  /**
   * Combined one-line position of the cited source — page, bab, and pasal
   * (ayat+huruf folded in) merged by the backend (DROID.md fix-list
   * !IMPORTANT: "takeout halaman (page_number), bab, pasal, ayat beserta
   * huruf di response & karena sudah menggabungkan jadi satu (namanya
   * location)"). The structured page_number/bab/pasal keys never leave the
   * API — this is the only location carrier.
   */
  location?: string;
  title: string;
  snippet: string;
  url?: string | null;
  score: number;
}

/** SDM/HR contact card carried by the fallback contact bubble. */
export interface ContactCard {
  category_name: string;
  contact_name: string;
  phone: string;
  service_hours: string;
  description: string;
}

/** Ordered response bubble (DROID.md: each part is its own bubble). */
export type BubbleType =
  | "text"
  | "quick_chats"
  | "quick_chat_groups"
  | "contact";

export interface Bubble {
  type: BubbleType;
  text?: string;
  quick_chats?: QuickChat[];
  /** Two-level quick chat (DROID.md item 9): category chips first. */
  quick_chat_groups?: QuickChatGroup[];
  contact?: ContactCard | null;
}

/** Chat message kept in the portal store. */
export interface ChatMessage {
  id: string;
  sender: MessageSender;
  text: string;
  /** Cloudinary URL of the user's image attachment (DROID.md chat upload image). */
  image_url?: string | null;
  source?: string | null;
  confidence?: number;
  unanswered?: boolean;
  /** Marks the synthesized welcome turn the backend prepends when the
   *  transcript window reaches the first stored message (DROID.md
   *  conversations item 2); its id is 0 (bigint ids start at 1). */
  is_welcome?: boolean;
  /** Stored feedback rating of this BOT answer (DROID.md fix-list) — set
   *  (true ATAU false) means already voted, so the prompt must not
   *  re-appear. */
  feedback?: boolean | null;
  bubbles?: Bubble[];
  citations?: Citation[];
  created_at?: string;
}

export interface Conversation {
  id: string;
  code: string;
  status?: string;
  total_messages?: number;
  started_at?: string | null;
  created_at?: string;
}

/** History list item from GET /v1/chat/conversations. */
export interface ConversationSummary {
  id: string;
  code: string;
  /** Quick-chat CATEGORY of the conversation (DROID.md item 11). */
  title: string;
  /** The old title value: opening message text, or the quick-chat name for
   *  shortcut-picked conversations (never "/xxx"). */
  message?: string;
  status: string;
  last_message_at: string;
  message_count: number;
}

/** GET /v1/chat/conversations response (api-mobile.md): the page rows plus
 *  the pagination meta nested inside data. */
export interface ConversationHistory {
  conversations: ConversationSummary[];
  meta: PaginationMeta;
}

/** GET /v1/chat/conversations/:id response (api-mobile.md). */
export interface ConversationDetail {
  conversation: Conversation;
  messages: ChatMessage[];
  meta: PaginationMeta;
}

/** POST /v1/chat and POST /v1/mobile/chat response. */
export interface ChatResponse {
  conversation_id: string;
  message_id: string;
  sender: MessageSender;
  answer: string;
  answered: boolean;
  source: string;
  confidence: number;
  /** Retrieval-side confidence (similarity of the matched context, 0-1). */
  confidence_embedding: number;
  /** Generation-side confidence (LLM-1 self-assessment, 0-1). */
  confidence_answer: number;
  bubbles: Bubble[];
  citations: Citation[];
  contact_card?: ContactCard | null;
  created_at: string;
}

/** milo.quick_chats — active quick prompts for the portal. */
export interface QuickChat {
  id: string;
  category_id?: string | null;
  /** Instant-reply command (starts with "/"), unique when non-empty. */
  shortcut: string;
  /** Chip label. */
  title: string;
  /** Prompt/message sent or served as the instant reply. */
  message: string;
  usage_count?: number;
  status?: string;
}

/**
 * Two-level quick chat (DROID.md item 9): one Master Chat Cepat category
 * with its child quick chats. Chips render the category names first; the
 * quick chats appear after the user picks a category.
 */
export interface QuickChatGroup {
  id: string | null;
  name: string;
  quick_chats: QuickChat[];
}

/** milo.categories rendered as contact cards. */
export interface Contact {
  id: string;
  code: string;
  name: string;
  contact_name: string;
  description: string;
  phone: string;
  service_hours: string;
  color?: string;
  icon?: string;
  is_default?: boolean;
}

export interface PortalConfig {
  app_name: string;
  app_description?: string | null;
}

/** GET /v1/portal/welcome — new-conversation opening messages + chips. */
export interface WelcomeData {
  greeting: string;
  intro: string;
  quick_chats: QuickChat[];
  /** Two-level quick chat (item 9): categories first, chats on click. */
  quick_chat_groups?: QuickChatGroup[];
}
