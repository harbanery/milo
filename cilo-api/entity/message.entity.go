package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Message struct {
	ID             uuid.UUID     `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	ConversationID uuid.UUID     `gorm:"column:conversation_id;type:uuid;not null;index"`
	Conversation   *Conversation `gorm:"foreignKey:ConversationID;constraint:OnDelete:CASCADE" json:"-"`
	Role           string        `gorm:"column:role;type:varchar(20);not null" json:"role"`
	Content        string        `gorm:"column:content;type:text;not null" json:"content"`
	Answered       bool          `gorm:"column:answered;type:boolean;default:false" json:"answered"`
	// Source records how an assistant message was produced (DROID.md):
	// shortcut | cache | faq | rag | fallback. Empty for user messages.
	Source    string    `gorm:"column:source;type:varchar(20);default:''" json:"source"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
}

func (Message) TableName() string { return "cilo.messages" }

func (m *Message) BeforeCreate(tx *gorm.DB) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	return nil
}
