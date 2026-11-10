package entity

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// MessageCitation mirrors DROID.md table message_citations: citation metadata
// frozen at answer time so it stays readable even if the source is deleted.
// A non-nil ChunkID marks a document citation; a non-nil FaqID marks an FAQ.
type MessageCitation struct {
	ID        uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	MessageID uuid.UUID  `gorm:"column:message_id;type:uuid;not null;index" json:"message_id"`
	Message   *Message   `gorm:"foreignKey:MessageID;constraint:OnDelete:CASCADE" json:"-"`
	ChunkID   *uuid.UUID `gorm:"column:chunk_id;type:uuid;index" json:"chunk_id"`
	FaqID     *uuid.UUID `gorm:"column:faq_id;type:uuid;index" json:"faq_id"`

	DocumentTitle   string `gorm:"column:document_title;type:varchar(255)" json:"document_title"`
	DocumentVersion string `gorm:"column:document_version;type:varchar(50)" json:"document_version"`
	PageNumber      int    `gorm:"column:page_number;type:integer" json:"page_number"`
	Bab             string `gorm:"column:bab;type:varchar(255)" json:"bab"`
	Pasal           string `gorm:"column:pasal;type:varchar(255)" json:"pasal"`
	Snippet         string `gorm:"column:snippet;type:text" json:"snippet"`
	Position        int16  `gorm:"column:position;type:smallint" json:"position"`
}

func (MessageCitation) TableName() string { return "cilo.message_citations" }

func (c *MessageCitation) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}
