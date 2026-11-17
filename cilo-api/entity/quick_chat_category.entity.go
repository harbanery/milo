package entity

import (
	"time"
)

// QuickChatCategory mirrors DROID.md table quick_chat_categories: the tag
// filter groups in the admin Master Chat Cepat menu.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type QuickChatCategory struct {
	ID        int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Name      string    `gorm:"column:name;type:varchar(255);uniqueIndex;not null" json:"name"`
	SortOrder int       `gorm:"column:sort_order;type:integer;default:0" json:"sort_order"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
}

func (QuickChatCategory) TableName() string { return "cilo.quick_chat_categories" }
