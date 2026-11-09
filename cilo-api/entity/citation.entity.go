package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Citation struct {
	ID             uuid.UUID `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	MessageID      uuid.UUID `gorm:"column:message_id;type:uuid;not null;index"`
	Message        *Message  `gorm:"foreignKey:MessageID;constraint:OnDelete:CASCADE" json:"-"`
	ConversationID uuid.UUID `gorm:"column:conversation_id;type:uuid;not null;index" json:"conversation_id"`
	SourceType     string    `gorm:"column:source_type;type:varchar(20);not null" json:"source_type"`
	SourceID       uuid.UUID `gorm:"column:source_id;type:uuid" json:"source_id"`
	Title          string    `gorm:"column:title;type:varchar(255)" json:"title"`
	Snippet        string    `gorm:"column:snippet;type:text" json:"snippet"`
	URL            string    `gorm:"column:url;type:text" json:"url"`
	Score          float64   `gorm:"column:score;type:double precision" json:"score"`
	CreatedAt      time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
}

func (Citation) TableName() string { return "cilo.citations" }

func (c *Citation) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}
