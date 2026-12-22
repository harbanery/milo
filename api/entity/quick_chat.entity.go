package entity

import (
	"time"

	"gorm.io/gorm"
)

// Quick chat status values (DROID.md quick_chats.status enum).
const (
	QuickChatActive   = "AKTIF"
	QuickChatInactive = "NONAKTIF"
)

// QuickChat mirrors DROID.md table quick_chats: an instant-reply template
// triggered by a "/" shortcut (shortcut unique, DROID.md flowchart step A.2).
// Title is the chip label; Message is the instant reply text.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type QuickChat struct {
	ID         int64              `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	CategoryID *int64             `gorm:"column:category_id;type:bigint;index" json:"category_id"`
	Category   *QuickChatCategory `gorm:"foreignKey:CategoryID;constraint:OnDelete:SET NULL" json:"category,omitempty"`
	// Shortcut starts with "/" and is unique (case-insensitive partial index
	// created at migration time).
	Shortcut   string    `gorm:"column:shortcut;type:varchar(40);not null" json:"shortcut"`
	Title      string    `gorm:"column:title;type:varchar(255);not null" json:"title"`
	Message    string    `gorm:"column:message;type:text;not null" json:"message"`
	UsageCount int64     `gorm:"column:usage_count;type:integer;default:0" json:"usage_count"`
	Status     string    `gorm:"column:status;type:varchar(20);default:AKTIF" json:"status"`
	CreatedAt  time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). GORM reads auto-filter it; the unique
	// shortcut slot is freed on delete (see quickchat.repository.go).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (QuickChat) TableName() string { return "milo.quick_chats" }
