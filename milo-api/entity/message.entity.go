package entity

import (
	"time"

	"gorm.io/gorm"
)

// Message senders (DROID.md messages.sender enum).
const (
	SenderUser = "USER"
	SenderBot  = "BOT"
)

// Message sources (DROID.md messages.source enum) — empty for user messages.
const (
	SourceShortcut = "SHORTCUT"
	SourceCache    = "CACHE"
	SourceFAQ      = "FAQ"
	SourceRAG      = "RAG"
	SourceFallback = "FALLBACK"
)

// Message mirrors DROID.md table messages: every inbound/outbound message with
// its performance metrics.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type Message struct {
	ID             int64         `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	ConversationID int64         `gorm:"column:conversation_id;type:bigint;not null;index" json:"conversation_id"`
	Conversation   *Conversation `gorm:"foreignKey:ConversationID;constraint:OnDelete:CASCADE" json:"-"`
	// Sender: USER | BOT.
	Sender string `gorm:"column:sender;type:varchar(10);not null" json:"sender"`
	Text   string `gorm:"column:text;type:text;not null" json:"text"`
	// ImageURL holds the Cloudinary URL of a chat image attachment
	// (DROID.md chat upload image); empty for text-only messages.
	ImageURL string `gorm:"column:image_url;type:varchar(512)" json:"image_url"`
	// Source: SHORTCUT | CACHE | FAQ | RAG | FALLBACK (empty for user messages).
	Source       string    `gorm:"column:source;type:varchar(20)" json:"source"`
	QuickChatID  *int64    `gorm:"column:quick_chat_id;type:bigint" json:"quick_chat_id"`
	FaqID        *int64    `gorm:"column:faq_id;type:bigint" json:"faq_id"`
	Confidence   float64   `gorm:"column:confidence;type:numeric(5,2);default:0" json:"confidence"`
	Unanswered   bool      `gorm:"column:unanswered;type:boolean;default:false" json:"unanswered"`
	CacheHit     bool      `gorm:"column:cache_hit;type:boolean;default:false" json:"cache_hit"`
	APICall      bool      `gorm:"column:api_call;type:boolean;default:false" json:"api_call"`
	Error        bool      `gorm:"column:error;type:boolean;default:false" json:"error"`
	ErrorMessage string    `gorm:"column:error_message;type:text" json:"error_message"`
	LatencyMs    int       `gorm:"column:latency_ms;type:integer;default:0" json:"latency_ms"`
	TokensIn     int       `gorm:"column:tokens_in;type:integer;default:0" json:"tokens_in"`
	TokensOut    int       `gorm:"column:tokens_out;type:integer;default:0" json:"tokens_out"`
	CreatedAt    time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). Raw SQL in the repositories filters
	// it explicitly (gorm auto-filters only builder queries).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (Message) TableName() string { return "milo.messages" }
