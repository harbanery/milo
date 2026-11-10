package conversation

import (
	"github.com/cilo-chatbot/cilo-api/entity"
)

// ConversationData is a conversation row plus user info from the join.
type ConversationData struct {
	entity.Conversation
	UserName *string `json:"user_name"`
	UserNIK  *string `json:"user_nik"`
	UserUnit *string `json:"user_unit"`
}

type ConversationFilter struct {
	Search   string
	Page     int64
	PageSize int64
}

// CitationItem is a message_citations row shaped for the admin transcript.
type CitationItem struct {
	SourceType      string  `json:"source_type"`
	SourceID        string  `json:"source_id"`
	DocumentTitle   string  `json:"document_title"`
	DocumentVersion string  `json:"document_version"`
	PageNumber      int     `json:"page_number"`
	Bab             string  `json:"bab"`
	Pasal           string  `json:"pasal"`
	Snippet         string  `json:"snippet"`
	Position        int16   `json:"position"`
	Score           float64 `json:"score"`
}

type MessageWithCitations struct {
	entity.Message
	Citations []CitationItem `json:"citations"`
}

type ConversationDetail struct {
	Conversation ConversationData       `json:"conversation"`
	Messages     []MessageWithCitations `json:"messages"`
}
