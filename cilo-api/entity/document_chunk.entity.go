package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type DocumentChunk struct {
	ID         uuid.UUID `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	DocumentID uuid.UUID `gorm:"column:document_id;type:uuid;not null;index"`
	Document   *Document `gorm:"foreignKey:DocumentID;constraint:OnDelete:CASCADE" json:"-"`
	ChunkIndex int       `gorm:"column:chunk_index;type:int;not null" json:"chunk_index"`
	Content    string    `gorm:"column:content;type:text;not null" json:"content"`
	TokenCount int       `gorm:"column:token_count;type:int;default:0" json:"token_count"`
	CreatedAt  time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
}

func (DocumentChunk) TableName() string { return "cilo.document_chunks" }

func (d *DocumentChunk) BeforeCreate(tx *gorm.DB) error {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	return nil
}
