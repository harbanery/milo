package entity

import (
	"time"

	"gorm.io/gorm"
)

// Conversation status values (DROID.md conversations.status enum).
const (
	ConversationAnswered   = "TERJAWAB"
	ConversationPartial    = "SEBAGIAN"
	ConversationUnanswered = "TIDAK_TERJAWAB"
)

// Conversation mirrors DROID.md table conversations: one row per chat session.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type Conversation struct {
	ID int64 `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	// Code selalu berformat CB-00001; keunikan nilai non-kosong dijamin
	// partial index conversations_code_unique di config/gorm.go.
	Code string `gorm:"column:code;type:varchar(20)" json:"code"`
	// NIK identifies the employee (DROID.md fix-list: users is ADMIN-only,
	// employee identity is bypassed straight from the decoded JWT —
	// conversations.user_id was REPLACED by nik). UserName freezes the
	// display name snapshot from the token for the admin transcript and the
	// replayed welcome greeting (no users row exists to join).
	NIK        string    `gorm:"column:nik;type:varchar(64);not null;index" json:"nik"`
	UserName   string    `gorm:"column:user_name;type:varchar(255)" json:"user_name"`
	CategoryID *int64    `gorm:"column:category_id;type:bigint;index" json:"category_id"`
	Category   *Category `gorm:"foreignKey:CategoryID;constraint:OnDelete:SET NULL" json:"category,omitempty"`
	// Status: TERJAWAB | SEBAGIAN | TIDAK_TERJAWAB.
	Status        string `gorm:"column:status;type:varchar(20);default:SEBAGIAN" json:"status"`
	TotalMessages int    `gorm:"column:total_messages;type:integer;default:0" json:"total_messages"`
	// Topic is the short opening-discussion label of the history row
	// (DROID.md fix-list: message = pembahasan awal, bukan kategori) —
	// generated once by LLM-1 from the first exchange.
	Topic     string     `gorm:"column:topic;type:varchar(120)" json:"topic"`
	StartedAt *time.Time `gorm:"column:started_at;type:timestamptz" json:"started_at"`
	EndedAt   *time.Time `gorm:"column:ended_at;type:timestamptz" json:"ended_at"`
	CreatedAt time.Time  `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). Deleting a conversation now hides it
	// (messages stay in place, feedback rows keep their history).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (Conversation) TableName() string { return "cilo.conversations" }
