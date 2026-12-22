package entity

import (
	"time"

	"gorm.io/gorm"
)

// QuickChatCategory mirrors DROID.md table quick_chat_categories: the tag
// filter groups in the admin Master Chat Cepat menu.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type QuickChatCategory struct {
	ID        int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Name      string    `gorm:"column:name;type:varchar(255);uniqueIndex;not null" json:"name"`
	SortOrder int       `gorm:"column:sort_order;type:integer;default:0" json:"sort_order"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). GORM reads auto-filter it; the unique
	// name slot is freed on delete (see quickchat.repository.go).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (QuickChatCategory) TableName() string { return "milo.quick_chat_categories" }
