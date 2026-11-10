/**
 * Shared types mirroring the cilo-api REST contract (docs/SPEC.md section 3).
 */

/** Standard API envelope returned by every cilo-api endpoint. */
export interface ApiEnvelope<T> {
  success: boolean;
  message: string;
  data: T;
  meta?: PaginationMeta | null;
}

export interface PaginationMeta {
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
}

/** cilo.users row as returned by /v1/auth/sso and /v1/auth/me. */
export interface User {
  id: string;
  sso_id?: string;
  email: string;
  name: string;
  department?: string | null;
  position?: string | null;
  is_active?: boolean;
  last_seen_at?: string | null;
  created_at?: string;
  updated_at?: string;
}

export interface SessionPayload {
  token: string;
  user: User;
}

/** Dev-mode SSO login payload (backend SSO_DEV_MODE=true). */
export interface SsoDevPayload {
  email: string;
  name: string;
  department?: string;
  position?: string;
}

export type MessageRole = "user" | "assistant";

export type FeedbackRating = "up" | "down";

export type CitationSourceType = "document" | "faq" | "contact";

export interface Citation {
  id?: string;
  source_type: CitationSourceType;
  source_id?: string;
  title: string;
  snippet: string;
  url?: string | null;
  score: number;
  created_at?: string;
}

/** Chat message, extended with citations/feedback used by the portal UI. */
export interface ChatMessage {
  id: string;
  conversation_id?: string;
  role: MessageRole;
  content: string;
  answered?: boolean;
  source?: string | null;
  citations?: Citation[];
  feedback?: FeedbackRating | null;
  fallback?: FallbackData | null;
  created_at?: string;
}

export interface Conversation {
  id: string;
  title: string;
  category?: string | null;
  message_count?: number;
  status?: string;
  last_message_at?: string;
  created_at?: string;
  updated_at?: string;
}

/** History list item from GET /v1/chat/conversations. */
export interface ConversationSummary {
  id: string;
  title: string;
  last_message_at: string;
  message_count: number;
}

/** GET /v1/chat/conversations/:id response. */
export interface ConversationDetail {
  conversation: Conversation;
  messages: ChatMessage[];
}

/** POST /v1/chat response. */
export interface ChatResponse {
  conversation_id: string;
  message_id: string;
  answer: string;
  answered: boolean;
  source?: string;
  citations: Citation[];
  fallback?: FallbackData | null;
}

/** Structured unanswered bubble served by the backend (DROID.md): apology
 *  quoting the question, quick-chat hint, the quick chats, and the SDM
 *  contact/ticket hint. */
export interface FallbackData {
  apology: string;
  quick_chat_hint: string;
  contact_hint: string;
  quick_chats: QuickChat[];
  contact?: FallbackContact | null;
}

/** SDM/HR contact card inside the fallback bubble. */
export interface FallbackContact {
  id: string;
  name: string;
  description?: string;
  phone: string;
}

export interface FeedbackPayload {
  message_id: string;
  rating: FeedbackRating;
}

/** cilo.quick_chats — active quick prompts for the portal. */
export interface QuickChat {
  id: string;
  label: string;
  prompt: string;
  /** Instant-reply command (starts with "/"); when present, picking the chip
   *  sends this command instead of the prompt (DROID.md flowchart step A.2). */
  shortcut?: string;
  sort_order?: number;
  status?: string;
}

/** cilo.categories rendered as contact cards. */
export interface Contact {
  id: string;
  name: string;
  description?: string | null;
  phone: string;
}

export interface PortalConfig {
  app_name: string;
  app_description?: string | null;
}

/** GET /v1/portal/welcome — new-conversation opening messages + chips,
 *  served by the backend (DROID.md) so texts are not hardcoded in the FE. */
export interface WelcomeData {
  greeting: string;
  intro: string;
  quick_chats: QuickChat[];
}
