package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// QuickChatCategory mirrors DROID.md table quick_chat_categories: the tag
// filter groups in the admin Master Chat Cepat menu.
type QuickChatCategory struct {
	ID        uuid.UUID `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	Name      string    `gorm:"column:name;type:varchar(255);uniqueIndex;not null" json:"name"`
	SortOrder int       `gorm:"column:sort_order;type:integer;default:0" json:"sort_order"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
}

func (QuickChatCategory) TableName() string { return "cilo.quick_chat_categories" }

func (q *QuickChatCategory) BeforeCreate(tx *gorm.DB) error {
	if q.ID == uuid.Nil {
		q.ID = uuid.New()
	}
	return nil
}
