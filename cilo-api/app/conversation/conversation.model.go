package conversation

import (
	"github.com/cilo-chatbot/cilo-api/entity"
)

// ConversationData is a conversation row plus user info from the join.
type ConversationData struct {
	entity.Conversation
	UserName  *string `json:"user_name"`
	UserEmail *string `json:"user_email"`
}

type ConversationFilter struct {
	Search   string
	Page     int64
	PageSize int64
}

type CitationItem struct {
	SourceType string  `json:"source_type"`
	SourceID   string  `json:"source_id"`
	Title      string  `json:"title"`
	Snippet    string  `json:"snippet"`
	URL        string  `json:"url"`
	Score      float64 `json:"score"`
}

type MessageWithCitations struct {
	entity.Message
	Citations []CitationItem `json:"citations"`
}

type ConversationDetail struct {
	Conversation ConversationData       `json:"conversation"`
	Messages     []MessageWithCitations `json:"messages"`
}
