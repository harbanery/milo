package entity

import (
	"gorm.io/gorm"
)

// MessageCitation mirrors DROID.md table message_citations: citation metadata
// frozen at answer time so it stays readable even if the source is deleted.
// A non-nil ChunkID marks a document citation; a non-nil FaqID marks an FAQ.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type MessageCitation struct {
	ID        int64    `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	MessageID int64    `gorm:"column:message_id;type:bigint;not null;index" json:"message_id"`
	Message   *Message `gorm:"foreignKey:MessageID;constraint:OnDelete:CASCADE" json:"-"`
	ChunkID   *int64   `gorm:"column:chunk_id;type:bigint;index" json:"chunk_id"`
	FaqID     *int64   `gorm:"column:faq_id;type:bigint;index" json:"faq_id"`

	DocumentTitle   string `gorm:"column:document_title;type:varchar(255)" json:"document_title"`
	DocumentVersion string `gorm:"column:document_version;type:varchar(50)" json:"document_version"`
	PageNumber      int    `gorm:"column:page_number;type:integer" json:"page_number"`
	Bab             string `gorm:"column:bab;type:varchar(255)" json:"bab"`
	Pasal           string `gorm:"column:pasal;type:varchar(255)" json:"pasal"`
	Snippet         string `gorm:"column:snippet;type:text" json:"snippet"`
	Position        int16  `gorm:"column:position;type:smallint" json:"position"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). Citations are frozen answer metadata
	// and never deleted in practice.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (MessageCitation) TableName() string { return "milo.message_citations" }
