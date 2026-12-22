package chat

import (
	"time"

	"github.com/milo-chatbot/milo-api/entity"
	"github.com/milo-chatbot/milo-api/helper"
)

// Bubble types of the ordered `bubbles` array (DROID.md: each part of a chat
// response is its own separate bubble).
const (
	BubbleText            = "text"
	BubbleQuickChats      = "quick_chats"
	BubbleQuickChatGroups = "quick_chat_groups"
	BubbleContact         = "contact"
)

// QuickChatGroup is one level of the two-level quick chat (DROID.md item 9):
// the chips first render the CATEGORY names; clicking one reveals the quick
// chats belonging to that category.
type QuickChatGroup struct {
	ID         int64              `json:"id"`
	Name       string             `json:"name"`
	QuickChats []entity.QuickChat `json:"quick_chats"`
}

type ChatRequest struct {
	ConversationID *string `json:"conversation_id"`
	Message        string  `json:"message" validate:"required"`
}

// Bubble is one entry of the ordered response bubbles. Type=text carries the
// answer/apology/hint text; Type=quick_chats carries the flat "Fitur Quick
// Chat" chips; Type=quick_chat_groups carries the two-level category →
// quick-chat block (item 9); Type=contact carries the Human Capital hint
// plus the contact card. Documents are NEVER bubbles (DROID.md fix-list
// terbaru: "saat user meminta/menyertakan dokumen, jangan mengirimkan dalam
// bubble tapi hanya sitasi dokumen saja") — the cited document reaches the
// user solely through the `citations` array.
type Bubble struct {
	Type            string             `json:"type"`
	Text            string             `json:"text,omitempty"`
	QuickChats      []entity.QuickChat `json:"quick_chats,omitempty"`
	QuickChatGroups []QuickChatGroup   `json:"quick_chat_groups,omitempty"`
	Contact         *ContactCardData   `json:"contact,omitempty"`
}

// ContactCardData is the SDM/HR contact card (DROID.md contact_card).
type ContactCardData struct {
	CategoryName string `json:"category_name"`
	ContactName  string `json:"contact_name"`
	Phone        string `json:"phone"`
	ServiceHours string `json:"service_hours"`
	Description  string `json:"description"`
}

// CitationData is the citation chip payload.
type CitationData struct {
	SourceType      string `json:"source_type"`
	SourceID        string `json:"source_id,omitempty"`
	DocumentTitle   string `json:"document_title,omitempty"`
	DocumentVersion string `json:"document_version,omitempty"`
	// DocumentFileName is the complete stored file name of the cited
	// document (DROID.md fix-list terbaru: "nama file/dokumen harus
	// lengkap") and DocumentType its short display kind — "pdf", "pptx",
	// "txt" (DROID.md fix-list: "tipe dokumennya tolong tampilkan di
	// response baik pdf, pptx atau txt"). Empty for FAQ citations.
	DocumentFileName string `json:"document_file_name,omitempty"`
	DocumentType     string `json:"document_type,omitempty"`
	// PageNumber/Bab/Pasal stay as Go fields — they feed
	// citationLocationLine, the same-document merge, and the
	// message_citations freeze — but they are HIDDEN from every JSON the
	// client sees (json:"-"): the wire payload exposes the combined
	// `location` alone (DROID.md fix-list !IMPORTANT: "takeout halaman
	// (page_number), bab, pasal, ayat beserta huruf di response"). The
	// Redis answer cache keeps the trio alive through cachedAnswer's
	// citation_meta mirror so a cache-hit freeze still stores the
	// structured columns.
	PageNumber int    `json:"-"`
	Bab        string `json:"-"`
	Pasal      string `json:"-"`
	// Location is the combined one-line position of the cited source —
	// the page number leads as a "Hal. N" prefix, the bab follows, and the
	// pasal label(s) (ayat+huruf already folded in by the chunker and the
	// snippet re-stamping) flow after it (DROID.md fix-list terbaru
	// !IMPORTANT: "takeout halaman (page_number), bab, pasal, ayat beserta
	// huruf & menggabungkan jadi satu (namanya location)"), ready for the
	// file-request replies — e.g. "Hal. 2 Pasal 1 ayat (3) huruf a dan b,
	// Pasal 2 ayat (2) huruf a dan ayat (3) huruf a".
	Location string  `json:"location,omitempty"`
	Title    string  `json:"title"`
	Snippet  string  `json:"snippet"`
	URL      string  `json:"url,omitempty"`
	Score    float64 `json:"score"`
	// URLAvailable tells the client whether the citation carries an
	// openable document link at all (docs/my_concern.md §3.7 P9: an empty
	// url must not silently render a dead button) — false means "Dokumen
	// sementara tidak dapat dibuka, coba lagi", not "no document".
	URLAvailable bool `json:"url_available"`
	// URLExpiresAt (RFC3339) is when the presigned MinIO lease ends
	// (docs/my_concern.md §3.7: "url_expires_at" — the client knows when to
	// request a fresh link instead of caching a stale one). Empty for
	// permanent pass-through URLs (Cloudinary) and unresolvable links.
	URLExpiresAt string `json:"url_expires_at,omitempty"`
	// Snippets lists the per-position quotes behind a MERGED document chip
	// (docs/my_concern.md §3.5 P6: one 300-rune snippet must not stand in
	// for twelve pages) — one entry per frozen citation row, each with its
	// page and pasal label. `snippet` keeps the best-scoring row's quote for
	// plain-text clients. Empty for single-row citations (their own
	// snippet already says it all).
	Snippets []CitationSnippetPart `json:"snippets,omitempty"`
}

// CitationSnippetPart is one per-position snippet of a merged document
// citation chip (docs/my_concern.md §3.5).
type CitationSnippetPart struct {
	Text  string `json:"text"`
	Page  int    `json:"page,omitempty"`
	Label string `json:"label,omitempty"`
}

// ChatResponse is the POST /v1/chat and POST /v1/mobile/chat payload. The
// ordered `bubbles` array drives the UI (each element rendered as its own
// bubble); `answer` carries the same texts joined for plain-text clients.
// `text` and `unanswered` mirror `answer`/`answered` so the payload also
// matches the DROID.md §4 field names for the Flutter client.
type ChatResponse struct {
	ConversationID string  `json:"conversation_id"`
	MessageID      string  `json:"message_id"`
	Sender         string  `json:"sender"`
	Answer         string  `json:"answer"`
	Text           string  `json:"text"`
	Answered       bool    `json:"answered"`
	Unanswered     bool    `json:"unanswered"`
	Source         string  `json:"source"`
	Confidence     float64 `json:"confidence"`
	// ConfidenceEmbedding is the retrieval-side confidence: the best
	// cosine/hybrid similarity score of the matched context (0 when the
	// path never ran a retrieval). ConfidenceAnswer is the generation-side
	// confidence: LLM-1's own [[CONF: x]] self-assessment (1 for fully
	// deterministic answers — shortcut templates and verbatim AKTIF FAQ
	// replies; 0 when nothing was generated at all). Confidence is the
	// AVERAGE of the two (DROID.md fix-list terbaru); when a component does
	// not exist for the path it mirrors the other so the average degrades
	// gracefully.
	ConfidenceEmbedding float64          `json:"confidence_embedding"`
	ConfidenceAnswer    float64          `json:"confidence_answer"`
	Bubbles             []Bubble         `json:"bubbles"`
	Citations           []CitationData   `json:"citations"`
	ContactCard         *ContactCardData `json:"contact_card"`
	CreatedAt           time.Time        `json:"created_at"`
}

// cachedAnswer is the Redis-cached answer payload (TTL 600s).
type cachedAnswer struct {
	Answer     string  `json:"answer"`
	Answered   bool    `json:"answered"`
	Source     string  `json:"source"`
	Confidence float64 `json:"confidence"`
	// ConfidenceEmbedding / ConfidenceAnswer carry the split behind
	// Confidence (DROID.md fix-list terbaru): the retrieval-side score and
	// the LLM-1 [[CONF: x]] self-assessment. Cached together with the blend
	// so a cache hit / proven replay re-serves the same triple.
	ConfidenceEmbedding float64        `json:"confidence_embedding,omitempty"`
	ConfidenceAnswer    float64        `json:"confidence_answer,omitempty"`
	Bubbles             []Bubble       `json:"bubbles"`
	Citations           []CitationData `json:"citations"`
	// FreezeCitations overrides the citation list that toCitations persists
	// into message_citations (DROID.md fix-list !IMPORTANT: "penjelasan
	// sitasi ... di bubble/chat baru dan sebelumnya dengan sitasi saat
	// dokumen dikirimkan masih belum sama"). The deterministic file-delivery
	// paths ship the SAME-DOCUMENT-MERGED chip to the client but freeze the
	// PRE-MERGE rows instead: a single merged row cannot carry every merged
	// position (the page column holds one int), so a later replay of the
	// delivery message would degrade its location ("Hal. 5 dan 6 ..." →
	// "Hal. 5 ..."). Freezing the unmerged rows lets every later merge —
	// a repeat "kirim file-nya", the proven replay, the history read —
	// rebuild the EXACT same combined location. Serialized for the Redis
	// cache round-trip only (a cachedAnswer never reaches the client — the
	// HTTP response is the field-by-field ChatResponse), with the hidden
	// page/bab/pasal trio carried by FreezeMeta.
	FreezeCitations []CitationData `json:"freeze_citations,omitempty"`
	// FreezeMeta mirrors the hidden page_number/bab/pasal of the
	// FreezeCitations list through the Redis round-trip (same mechanics as
	// CitationMeta): the freeze rows are json:"-" trio-wise too, so a
	// cache-hit delivery turn still freezes the full structured columns.
	FreezeMeta []citationMeta `json:"freeze_meta,omitempty"`
	// CitationMeta mirrors the hidden page_number/bab/pasal of each
	// citation (DROID.md fix-list !IMPORTANT: the trio is taken out of the
	// wire JSON, so it cannot survive the Redis round-trip inside
	// `citations` anymore). writeAnswerCacheRow fills it before marshaling
	// and readAnswerCacheRow folds it back after unmarshaling — the
	// cache-hit freeze into message_citations keeps receiving the
	// structured columns. Same length/order as Citations.
	CitationMeta []citationMeta   `json:"citation_meta,omitempty"`
	ContactCard  *ContactCardData `json:"contact_card,omitempty"`
	// CategoryID is the knowledge category of the cited context
	// (DROID.md fix-list history conversations: conversations.category_id
	// tracks the discussed category so the history title is the category).
	CategoryID *int64 `json:"category_id,omitempty"`
	// FaqID is set when the answer came DIRECTLY from an AKTIF FAQ
	// (DROID.md fix-list terbaru: "prioritas dari jawaban faq yang
	// statusnya aktif") — persisted to messages.faq_id so admin analytics
	// can tell FAQ-answered turns from RAG ones.
	FaqID *int64 `json:"faq_id,omitempty"`
	// FaqBacked reports that an AKTIF FAQ held the priority context of the
	// answer (docs/my_concern_answer.md Langkah 2): such turns ship without
	// document citations BY DESIGN (finalizeAnswerCitations), so the answer
	// cache admission gate accepts them on the FAQ's backing instead of
	// requiring len(Citations) > 0 — FAQ-backed answers are the most
	// repeated questions and must stay cacheable. Runtime flag only; never
	// persisted to the messages table.
	FaqBacked bool `json:"faq_backed,omitempty"`
	// IsAsk marks an [[FLAG: ask]] turn (DROID.md fix-list terbaru: follow-up
	// yes/no atas klarifikasi) — the reply was a CLARIFYING QUESTION, so
	// SendMessage records it as the conversation's pending ask in Redis and
	// the next yes/no answer resolves it.
	IsAsk bool `json:"is_ask,omitempty"`
	// RetrievalRan reports that the turn which produced this answer really
	// executed a retrieval (embedding/vector/keyword search) on the
	// document store (docs/my_concern_sitasi.md Patch 7 — statistik jujur).
	// Deterministic replays from stored rows (reference/focus document)
	// never set it, so the persisted messages.api_call stays false for
	// them. Runtime flag only — never serialized at all (json:"-"):
	// a cache HIT is not a retrieval, so the flag must not round-trip
	// through Redis with the cached answer (docs/my_concern_sitasi.md §6).
	RetrievalRan bool `json:"-"`
	// Tokens consumed by the LLM call that originally produced this answer
	// (DROID.md chat flow step 5). They are persisted with the cache so the
	// BOT message of a fresh generation records its own cost; a cache-hit
	// message records 0 tokens + api_call=false instead.
	TokensIn  int `json:"tokens_in,omitempty"`
	TokensOut int `json:"tokens_out,omitempty"`
}

// citationMeta is the Redis-only carrier of the structured location columns
// (DROID.md fix-list !IMPORTANT: "takeout halaman (page_number), bab, pasal
// ... di response"). It rides next to each cached citation so the trio —
// hidden from the client JSON via json:"-" — still survives the cache
// serialization for the message_citations freeze and the history rebuild.
type citationMeta struct {
	PageNumber int    `json:"page_number,omitempty"`
	Bab        string `json:"bab,omitempty"`
	Pasal      string `json:"pasal,omitempty"`
}

// VectorResult is one row of the pgvector similarity search.
type VectorResult struct {
	ID              int64
	DocumentID      int64
	DocumentTitle   string
	DocumentVersion string
	DocumentURL     string
	// DocumentFileName/DocumentMime ride along so every citation can show
	// the complete file name and the pdf/pptx/txt type (DROID.md fix-list:
	// "nama file/dokumen harus lengkap" + "tipe dokumennya tolong
	// tampilkan di response baik pdf, pptx atau txt").
	DocumentFileName string
	DocumentMime     string
	CategoryID       *int64
	ChunkIndex       int
	PageNumber       int
	Bab              string
	Pasal            string
	Content          string
	Score            float64
	// ContextOnly marks a chunk injected into the LLM-1 context as
	// SUPPORTING MATERIAL, not a citable source
	// (docs/my_concern_sitasi.md Langkah 1 — celah 2): chunks forced into
	// the context by ensureNonAnchorChunks (strong cross-category
	// riders) ride the prompt behind an UNNUMBERED [konteks tambahan]
	// label, so the model can never cite them with a [n] marker and
	// buildCitations never turns them into a citation chip. Pure runtime
	// flag — never persisted, no gorm mapping (VectorResult is a query
	// row, not a table).
	ContextOnly bool
}

// WelcomeResponse is the GET /v1/portal/welcome and GET /v1/mobile/welcome
// payload (DROID.md: new-conversation opening messages + quick chats). The
// two-level quick chat (item 9) is served via quick_chat_groups (categories
// first); the flat quick_chats list is kept for plain-text clients.
type WelcomeResponse struct {
	Greeting        string             `json:"greeting"`
	Intro           string             `json:"intro"`
	QuickChats      []entity.QuickChat `json:"quick_chats"`
	QuickChatGroups []QuickChatGroup   `json:"quick_chat_groups"`
}

// ChatHistoryItem is one row of the history list. Title is the discussed
// knowledge CATEGORY of the conversation (conversations.category_id,
// DROID.md fix-list) — or the plain "Umum" when the conversation stayed
// outside the knowledge context. Message carries the opening discussion
// (LLM topic label / quick-chat question / first user text).
type ChatHistoryItem struct {
	ID            int64      `json:"id"`
	Code          string     `json:"code"`
	Title         string     `json:"title"`
	Message       string     `json:"message"`
	Status        string     `json:"status"`
	LastMessageAt *time.Time `json:"last_message_at"`
	MessageCount  int        `json:"message_count"`
}

// MessageItem is a stored message plus its citations for history replay.
type MessageItem struct {
	ID     int64  `json:"id"`
	Sender string `json:"sender"`
	Text   string `json:"text"`
	// ImageURL is the Cloudinary URL of the user's image attachment, when any
	// (DROID.md chat upload image).
	ImageURL   string    `json:"image_url,omitempty"`
	Source     string    `json:"source"`
	Confidence float64   `json:"confidence"`
	Unanswered bool      `json:"unanswered"`
	CacheHit   bool      `json:"cache_hit"`
	CreatedAt  time.Time `json:"created_at"`
	// IsWelcome marks the synthesized welcome turn prepended when the window
	// reaches the first stored message (DROID.md conversations item 2); its
	// id is 0 and it must be skipped when picking the last_message_id cursor.
	IsWelcome bool           `json:"is_welcome"`
	Bubbles   []Bubble       `json:"bubbles"`
	Citations []CitationData `json:"citations"`
	// Feedback carries the stored puas/tidak-puas rating (boolean, DROID.md
	// fix-list) of a BOT message, when the user already voted — the feedback
	// prompt must not re-appear for a rated answer (false included).
	Feedback *bool `json:"feedback,omitempty"`
}

// ConversationHistoryResponse is the GET /conversations data payload
// (api-mobile.md item 4): the page rows plus the pagination meta nested
// inside data — {"conversations": [...], "meta": {...}}.
type ConversationHistoryResponse struct {
	Conversations []ChatHistoryItem `json:"conversations"`
	Meta          helper.Meta       `json:"meta"`
}

type ConversationDetailResponse struct {
	Conversation entity.Conversation `json:"conversation"`
	Messages     []MessageItem       `json:"messages"`
	// Meta mirrors the list payload: the cursor window is not a numbered
	// page, so page stays 1 and page_size carries the window size (10)
	// while total reports the transcript size.
	Meta helper.Meta `json:"meta"`
}

// FeedbackRequest is the POST /v1/chat/feedback payload (DROID.md fix-list:
// rating puas / tidak puas as a BOOLEAN). message_id references the rated
// BOT answer; rating true = puas, false = tidak puas.
type FeedbackRequest struct {
	MessageID string `json:"message_id" validate:"required"`
	Rating    *bool  `json:"rating" validate:"required"`
	Note      string `json:"note"`
}

// FeedbackData is the stored feedback echoed back after a vote.
type FeedbackData struct {
	MessageID int64  `json:"message_id"`
	Rating    bool   `json:"rating"`
	Note      string `json:"note"`
}

// RetrievalPreviewRequest is the POST /v1/chat/retrieval-preview payload
// (DROID.md fix-list: endpoint untuk Postman & Swagger guna melihat nilai
// confidence/vector dari model AI atas FAQ maupun dokumen, dan apakah
// cukup untuk melebihi threshold di system settings).
type RetrievalPreviewRequest struct {
	Message string `json:"message" validate:"required"`
}

// RetrievalPreviewEmbedding reports the question embedding (LLM-2) shape.
// The full vector stays server-side — `preview` carries the first 8
// dimensions as a sanity sample (values, not the whole 768-number blob).
type RetrievalPreviewEmbedding struct {
	Dimensions int       `json:"dimensions"`
	Preview    []float32 `json:"preview"`
}

// RetrievalPreviewDocument is one document-chunk candidate with its vector
// similarity ("nilai vector"), the percent form compared against the
// threshold, and whether it would enter the LLM-1 context.
type RetrievalPreviewDocument struct {
	ChunkID         int64   `json:"chunk_id"`
	DocumentID      int64   `json:"document_id"`
	Title           string  `json:"title"`
	Version         string  `json:"version"`
	DocumentType    string  `json:"document_type,omitempty"`
	FileName        string  `json:"document_file_name,omitempty"`
	PageNumber      int     `json:"page_number"`
	Bab             string  `json:"bab,omitempty"`
	Pasal           string  `json:"pasal,omitempty"`
	Snippet         string  `json:"snippet"`
	Score           float64 `json:"score"`
	ScorePercent    float64 `json:"score_percent"`
	PassesThreshold bool    `json:"passes_threshold"`
	Selected        bool    `json:"selected"`
}

// RetrievalPreviewFaq mirrors RetrievalPreviewDocument for a FAQ candidate.
type RetrievalPreviewFaq struct {
	FaqID           int64   `json:"faq_id"`
	Question        string  `json:"question"`
	Status          string  `json:"status"`
	Score           float64 `json:"score"`
	ScorePercent    float64 `json:"score_percent"`
	PassesThreshold bool    `json:"passes_threshold"`
	Selected        bool    `json:"selected"`
}

// RetrievalPreviewSelection summarizes what the live chat pipeline would do
// with the candidates: how many chunks/FAQs enter the context, whether an
// AKTIF FAQ holds the priority-context slot (faq_priority_context,
// DROID.md fix-list terbaru: "prioritas dari jawaban rag yaitu faq
// statusnya aktif, baru jawaban dari sitasi dokumen (faq itu source RAG
// juga, !IMPORTANT)" — FAQ AKTIF memimpin konteks LLM-1, bukan lagi
// jawaban langsung), and which chunk a keyword rescue would inject when
// nothing cleared the threshold.
type RetrievalPreviewSelection struct {
	DocumentChunks     int                       `json:"document_chunks"`
	Faqs               int                       `json:"faqs"`
	FaqPriorityContext bool                      `json:"faq_priority_context"`
	KeywordRescue      *RetrievalPreviewDocument `json:"keyword_rescue,omitempty"`
}

// RetrievalPreviewResponse is the retrieval-preview data payload: every
// candidate the searches found (best-first), the threshold it is compared
// against, and the resulting best confidence.
type RetrievalPreviewResponse struct {
	Message         string                     `json:"message"`
	EmbeddingModel  string                     `json:"embedding_model"`
	Threshold       int                        `json:"threshold"`
	RerankEnabled   bool                       `json:"rerank_enabled"`
	Embedding       *RetrievalPreviewEmbedding `json:"embedding"`
	Documents       []RetrievalPreviewDocument `json:"documents"`
	Faqs            []RetrievalPreviewFaq      `json:"faqs"`
	BestConfidence  float64                    `json:"best_confidence"`
	PassesThreshold bool                       `json:"passes_threshold"`
	Selected        RetrievalPreviewSelection  `json:"selected"`
}
