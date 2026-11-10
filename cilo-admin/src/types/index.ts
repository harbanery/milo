// Shared types mirroring the cilo-api REST contract (docs/SPEC.md sections 2 & 3).

export interface PaginationMeta {
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
}

export interface ApiEnvelope<T> {
  success: boolean;
  message: string;
  data: T;
  meta?: PaginationMeta | null;
}

export interface Admin {
  id: string;
  name: string;
  email: string;
  role: string;
}

export interface LoginPayload {
  email: string;
  password: string;
}

export interface LoginResult {
  token: string;
  admin: Admin;
}

export type CategoryStatus = "active" | "inactive";

export interface Category {
  id: string;
  name: string;
  description: string;
  phone: string;
  status: CategoryStatus;
  created_at: string;
  updated_at: string;
}

export type IndexStatus = "pending" | "processing" | "indexed" | "failed";

export interface DocumentItem {
  id: string;
  category_id: string | null;
  title: string;
  description: string;
  version: string;
  file_name: string;
  file_url: string;
  file_public_id: string;
  file_type: string;
  mime_type: string;
  file_size: number;
  chunk_count: number;
  index_status: IndexStatus;
  indexed_at: string | null;
  created_by: string | null;
  created_at: string;
  updated_at: string;
  category?: Pick<Category, "id" | "name"> | null;
  category_name?: string | null;
}

export interface Faq {
  id: string;
  category_id: string | null;
  question: string;
  answer: string;
  status: CategoryStatus;
  created_by: string | null;
  created_at: string;
  updated_at: string;
  category?: Pick<Category, "id" | "name"> | null;
  category_name?: string | null;
}

export type ConversationStatus = "open" | "closed";

export interface ConversationUser {
  id: string;
  name: string;
  email: string;
}

export interface Conversation {
  id: string;
  user_id: string;
  title: string;
  category: string | null;
  message_count: number;
  status: ConversationStatus;
  last_message_at: string;
  created_at: string;
  updated_at: string;
  user?: ConversationUser | null;
  user_name?: string | null;
}

export type MessageRole = "user" | "assistant";
export type CitationSourceType = "document" | "faq" | "contact";

export interface Citation {
  id: string;
  message_id: string;
  conversation_id: string;
  source_type: CitationSourceType;
  source_id: string;
  title: string;
  snippet: string;
  url: string;
  score: number;
  created_at: string;
}

export interface Message {
  id: string;
  conversation_id: string;
  role: MessageRole;
  content: string;
  answered: boolean;
  created_at: string;
  citations?: Citation[];
}

export interface ConversationDetail {
  conversation: Conversation;
  messages: Message[];
}

export type AuditStatus = "success" | "failed";

export interface AuditLog {
  id: string;
  admin_id: string | null;
  user_id: string | null;
  action: string;
  module: string;
  target_id: string | null;
  detail: Record<string, unknown> | null;
  ip: string;
  status: AuditStatus;
  created_at: string;
  admin?: { id: string; name: string } | null;
  user?: { id: string; name: string } | null;
}

export interface QuickChat {
  id: string;
  label: string;
  prompt: string;
  /** Instant-reply command (starts with "/"); empty when not configured. */
  shortcut: string;
  /** Template answer served instantly when the shortcut is sent. */
  answer: string;
  /** How many times the shortcut has been used (incremented by the API). */
  usage_count: number;
  sort_order: number;
  status: CategoryStatus;
  created_at: string;
  updated_at: string;
}

export type NotificationType = "index_done" | "index_failed" | "system";

export interface Notification {
  id: string;
  type: NotificationType;
  title: string;
  body: string;
  entity_type: string;
  entity_id: string | null;
  is_read: boolean;
  created_at: string;
}

export type SettingValueType = "string" | "number" | "boolean";

export interface Setting {
  id: string;
  key: string;
  value: string;
  value_type: SettingValueType;
  updated_by: string | null;
  updated_at: string;
}

export interface DashboardRecentQuestion {
  id: string;
  question: string;
  category: string | null;
  time: string;
  answered: boolean;
}

export interface DashboardDailyStat {
  date: string;
  total_conversations: number;
  total_messages: number;
}

export interface DashboardData {
  total_conversations: number;
  answered: number;
  unanswered: number;
  cache_hits: number;
  shortcut_answers: number;
  fallback_answers: number;
  active_documents: number;
  inactive_documents: number;
  total_faqs: number;
  active_faqs: number;
  total_users: number;
  recent_questions: DashboardRecentQuestion[];
  daily_stats: DashboardDailyStat[];
}
