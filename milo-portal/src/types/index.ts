// Shared types mirroring the milo-api REST contract (DROID.md 14-table schema).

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

/** Admin identity returned by POST /api/v1/auth/admin/login (milo-portal itself). */
export interface Admin {
  id: string;
  name: string;
  /** Mirrors users.sso_id (the configured ADMIN_EMAIL). */
  email: string;
  role: string;
}

/** Email-only admin login (no password, DROID.md fix-list). */
export interface LoginPayload {
  email: string;
}

export interface LoginResult {
  token: string;
  admin: Admin;
}

/** milo.categories.status enum. */
export type CategoryStatus = "AKTIF" | "NONAKTIF";

export interface Category {
  id: string;
  code: string;
  name: string;
  contact_name: string;
  phone: string;
  service_hours: string;
  description: string;
  status: CategoryStatus;
  color: string;
  icon: string;
  is_default: boolean;
  created_at: string;
  updated_at: string;
}

/** milo.documents.status enum. */
export type DocumentStatus =
  | "PERLU_DIPROSES"
  | "DIPROSES"
  | "AKTIF"
  | "NONAKTIF"
  | "GAGAL";

export interface DocumentItem {
  id: string;
  title: string;
  category_id: string | null;
  version: string;
  description: string;
  file_name: string;
  /** Storage object key: Cloudinary public_id or MinIO object key. */
  s3_key: string;
  /** Download URL: Cloudinary secure URL or durable minio:// reference. */
  file_url: string;
  mime_type: string;
  size_bytes: number;
  checksum_sha256: string;
  status: DocumentStatus;
  uploaded_by: string | null;
  created_at: string;
  updated_at: string;
  deleted_at?: string | null;
  category?: Pick<Category, "id" | "name"> | null;
  category_name?: string | null;
}

/** milo.faqs.status enum. */
export type FaqStatus = "AKTIF" | "PERLU_TINJAUAN" | "NONAKTIF";

export interface Faq {
  id: string;
  question: string;
  answer: string;
  category_id: string | null;
  status: FaqStatus;
  embedded_at: string | null;
  reviewed_at: string | null;
  created_by: string | null;
  updated_by: string | null;
  created_at: string;
  updated_at: string;
  category?: Pick<Category, "id" | "name"> | null;
  category_name?: string | null;
}

/** milo.conversations.status enum. */
export type ConversationStatus = "TERJAWAB" | "SEBAGIAN" | "TIDAK_TERJAWAB";

export interface Conversation {
  id: string;
  /** Human readable code, format CB-00001. */
  code: string;
  /**
   * DROID.md fix-list: users is ADMIN-only — employee identity rides the
   * JWT, so conversations key on nik with a user_name display snapshot
   * frozen at creation (no users row to join).
   */
  nik: string;
  user_name?: string | null;
  category_id: string | null;
  status: ConversationStatus;
  total_messages: number;
  started_at: string | null;
  ended_at: string | null;
  created_at: string;
  /** Alias of nik kept for the list/detail UI. */
  user_nik?: string | null;
}

export type MessageSender = "USER" | "BOT";

export type MessageSource = "SHORTCUT" | "CACHE" | "FAQ" | "RAG" | "FALLBACK";

export type CitationSourceType = "document" | "faq";

/** A message_citations row shaped for the admin transcript. */
export interface Citation {
  source_type: CitationSourceType;
  source_id: string;
  document_title: string;
  document_version: string;
  /** Complete stored file name + short kind (pdf/pptx/txt) of the cited document. */
  document_file_name?: string;
  document_type?: string;
  /**
   * Combined one-line position of the cited source (DROID.md fix-list
   * !IMPORTANT: "takeout halaman (page_number), bab, pasal, ayat beserta
   * huruf di response & karena sudah menggabungkan jadi satu (namanya
   * location)") — page, bab, and pasal merged server-side; the structured
   * page_number/bab/pasal keys no longer leave the admin API.
   */
  location?: string;
  snippet: string;
  /**
   * Per-position quotes behind a merged same-document citation chip
   * (DROID.md fix-list terbaru: "apabila dokumen sama maka digabung dan
   * menggunakan snippets") — one entry per frozen citation row with its
   * own page and pasal label. Present only on merged chips (2+ rows of
   * one document); the flat `snippet` is the combination of these parts.
   */
  snippets?: CitationSnippetPart[];
  position: number;
}

/** One per-position snippet of a merged same-document citation chip. */
export interface CitationSnippetPart {
  text: string;
  page?: number;
  label?: string;
}

export interface Message {
  id: string;
  conversation_id: string;
  sender: MessageSender;
  text: string;
  /** Image attachment of a USER message: Cloudinary URL or durable minio://
   *  reference — served to the client as a presigned URL (bucket private). */
  image_url?: string | null;
  source: MessageSource | "";
  quick_chat_id: string | null;
  faq_id: string | null;
  confidence: number;
  unanswered: boolean;
  cache_hit: boolean;
  api_call: boolean;
  error: boolean;
  error_message: string;
  latency_ms: number;
  tokens_in: number;
  tokens_out: number;
  created_at: string;
  citations?: Citation[];
  /** Filled feedback rating of a BOT message — true = puas, false = tidak
   *  puas (DROID.md fix-list terbaru: "untuk detail conversation tampilkan
   *  feedback yang diisi, jika di message tidak ada, maka tidak tampilkan
   *  di response"). Absent when the message was never rated. */
  feedback?: boolean;
  /** Optional free-text reason attached to the feedback (feedbacks.note). */
  feedback_note?: string;
}

export interface ConversationDetail {
  conversation: Conversation;
  messages: Message[];
}

/** milo.audit_logs.module enum. */
export type AuditModule =
  | "PERCAKAPAN"
  | "KNOWLEDGE_BASE"
  | "PENGATURAN"
  | "SISTEM";

/** milo.audit_logs.result enum. */
export type AuditResult = "BERHASIL" | "GAGAL";

export interface AuditLog {
  /** audit_logs.id is a bigint. */
  id: number;
  user_id: string | null;
  action: string;
  module: AuditModule;
  entity_type: string;
  entity_id: string;
  detail: Record<string, unknown> | string | null;
  result: AuditResult;
  ip: string | null;
  created_at: string;
}

export interface QuickChat {
  id: string;
  /** FK to milo.quick_chat_categories. */
  category_id: string | null;
  /** Instant-reply command (starts with "/"), unique when non-empty. */
  shortcut: string;
  /** Chip label. */
  title: string;
  /** Instant reply text served when the shortcut is sent. */
  message: string;
  /** How many times the shortcut has been used (incremented by the API). */
  usage_count: number;
  status: CategoryStatus;
  created_at: string;
  updated_at: string;
  category?: QuickChatCategory | null;
}

/** milo.quick_chat_categories — tag filter for Master Chat Cepat. */
export interface QuickChatCategory {
  id: string;
  name: string;
  sort_order: number;
  created_at: string;
}

/** milo.notifications.type enum. */
export type NotificationType =
  | "INDEKS_SELESAI"
  | "INDEKS_GAGAL"
  | "FAQ_PERLU_TINJAUAN"
  | "SISTEM";

export interface Notification {
  id: string;
  user_id: string | null;
  type: NotificationType;
  title: string;
  body: string;
  entity_type: string;
  entity_id: string | null;
  is_read: boolean;
  created_at: string;
  read_at: string | null;
}

/** The single milo.system_settings row. */
export interface SystemSettings {
  threshold: number;
  timeout_seconds: number;
  page_size: number;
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
  /** DROID.md fix-list: kepuasan/ketidakpuasan dari feedback chat. */
  feedback_helpful: number;
  feedback_not_helpful: number;
  feedback_total: number;
  feedback_rate: number;
  recent_questions: DashboardRecentQuestion[];
  daily_stats: DashboardDailyStat[];
}

/** Per-instance telemetry of the embedded ingest worker
 *  (docs/backend_worker_telemetry_spec.md §2A): one entry per POD, read from
 *  the Redis keys chatbot:worker:node:{instance_id} (TTL 15s — a listed
 *  instance is by definition alive). */
export interface WorkerNode {
  instance_id: string;
  version: string;
  active_job: string | null;
  cpu_percent: number;
  memory_mb: number;
  uptime_seconds: number;
  started_at: string;
  last_finished_at: string | null;
  heartbeat_at: string;
}

/** GET /v1/admin/worker — embedded ingest worker counters + live instances. */
export interface WorkerStatus {
  processed: number;
  failed: number;
  last_job_at: string | null;
  instances: WorkerNode[];
}
