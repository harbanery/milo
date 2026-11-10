package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type QuickChat struct {
	ID     uuid.UUID `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	Label  string    `gorm:"column:label;type:varchar(255);not null" json:"label"`
	Prompt string    `gorm:"column:prompt;type:text;not null" json:"prompt"`
	// Shortcut is the optional instant-reply command (must start with "/",
	// lowercase). When a user sends exactly this command the chat replies
	// instantly with Answer and increments UsageCount (DROID.md flowchart
	// step A.2). Uniqueness of non-empty values is enforced by a partial
	// unique index created at migration time; an empty shortcut means "no
	// instant reply" and may repeat.
	Shortcut   string    `gorm:"column:shortcut;type:varchar(40);default:''" json:"shortcut"`
	Answer     string    `gorm:"column:answer;type:text;default:''" json:"answer"`
	UsageCount int64     `gorm:"column:usage_count;type:bigint;default:0" json:"usage_count"`
	SortOrder  int       `gorm:"column:sort_order;type:int;default:0" json:"sort_order"`
	Status     string    `gorm:"column:status;type:varchar(20);default:active" json:"status"`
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
