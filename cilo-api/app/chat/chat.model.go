package chat

import (
	"time"

	"github.com/google/uuid"

	"github.com/cilo-chatbot/cilo-api/entity"
)

type ChatRequest struct {
	ConversationID *string `json:"conversation_id"`
	Message        string  `json:"message" validate:"required"`
}

type CitationData struct {
	SourceType string  `json:"source_type"`
	SourceID   string  `json:"source_id,omitempty"`
	Title      string  `json:"title"`
	Snippet    string  `json:"snippet"`
	URL        string  `json:"url"`
	Score      float64 `json:"score"`
}

type ChatResponse struct {
	ConversationID string         `json:"conversation_id"`
	MessageID      string         `json:"message_id"`
	Answer         string         `json:"answer"`
	Answered       bool           `json:"answered"`
	Source         string         `json:"source"`
	Citations      []CitationData `json:"citations"`
	Fallback       *FallbackData  `json:"fallback,omitempty"`
}

// FallbackData is the structured unanswered bubble served by the backend
// (DROID.md): an apology quoting the question, a quick-chat hint, the active
// quick chats, and the Human Capital ticket/contact hint. Rich clients
// render these four parts as one bubble; plain-text clients use Answer
// (the same parts joined by blank lines).
type FallbackData struct {
	Apology       string             `json:"apology"`
	QuickChatHint string             `json:"quick_chat_hint"`
	ContactHint   string             `json:"contact_hint"`
	QuickChats    []entity.QuickChat `json:"quick_chats"`
	Contact       *FallbackContact   `json:"contact,omitempty"`
}

// FallbackContact is the SDM/HR contact card of the fallback bubble.
type FallbackContact struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Phone       string `json:"phone"`
}

// cachedAnswer is the Redis-cached answer payload (TTL 600s). Source keeps
// the original generation source (faq/rag) for reference; messages served
// from cache are tagged source=cache.
type cachedAnswer struct {
	Answer    string         `json:"answer"`
	Answered  bool           `json:"answered"`
	Source    string         `json:"source"`
	Citations []CitationData `json:"citations"`
	Fallback  *FallbackData  `json:"fallback,omitempty"`
}

// VectorResult is one row of the pgvector similarity search.
type VectorResult struct {
	ID            uuid.UUID
	DocumentID    uuid.UUID
	ChunkIndex    int
	Content       string
	DocumentTitle string
	DocumentURL   string
	Score         float64
}

type FeedbackRequest struct {
	MessageID string `json:"message_id" validate:"required,uuid"`
	Rating    string `json:"rating" validate:"required,oneof=up down"`
}

// WelcomeResponse is the GET /v1/portal/welcome payload (DROID.md:
// new-conversation opening messages + quick chats, served by the backend so
// the frontend does not hardcode the texts).
type WelcomeResponse struct {
	Greeting   string             `json:"greeting"`
	Intro      string             `json:"intro"`
	QuickChats []entity.QuickChat `json:"quick_chats"`
}

type ChatHistoryItem struct {
	ID            uuid.UUID  `json:"id"`
	Title         string     `json:"title"`
	LastMessageAt *time.Time `json:"last_message_at"`
	MessageCount  int        `json:"message_count"`
}

type MessageItem struct {
	entity.Message
	Citations []CitationData `json:"citations"`
	Feedback  *string        `json:"feedback"`
}

type ConversationDetailResponse struct {
	Conversation entity.Conversation `json:"conversation"`
	Messages     []MessageItem       `json:"messages"`
}
