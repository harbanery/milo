package entity

import (
	"time"

	"github.com/google/uuid"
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
type QuickChat struct {
	ID         uuid.UUID          `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	CategoryID *uuid.UUID         `gorm:"column:category_id;type:uuid;index" json:"category_id"`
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
}

func (QuickChat) TableName() string { return "cilo.quick_chats" }

func (q *QuickChat) BeforeCreate(tx *gorm.DB) error {
	if q.ID == uuid.Nil {
		q.ID = uuid.New()
	}
	return nil
}
