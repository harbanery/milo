package entity

import (
	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

// DocumentChunk mirrors DROID.md table document_chunks: document text pieces
// with their pgvector embedding for semantic search (cosine distance).
type DocumentChunk struct {
	ID         uuid.UUID       `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	DocumentID uuid.UUID       `gorm:"column:document_id;type:uuid;not null;index" json:"document_id"`
	Document   *Document       `gorm:"foreignKey:DocumentID;constraint:OnDelete:CASCADE" json:"-"`
	ChunkIndex int             `gorm:"column:chunk_index;type:integer;not null" json:"chunk_index"`
	PageNumber int             `gorm:"column:page_number;type:integer;default:0" json:"page_number"`
	Bab        string          `gorm:"column:bab;type:varchar(255)" json:"bab"`
	Pasal      string          `gorm:"column:pasal;type:varchar(255)" json:"pasal"`
	Content    string          `gorm:"column:content;type:text;not null" json:"content"`
	TokenCount int             `gorm:"column:token_count;type:integer;default:0" json:"token_count"`
	Embedding  pgvector.Vector `gorm:"column:embedding;type:vector(768)" json:"-"`
}

func (DocumentChunk) TableName() string { return "cilo.document_chunks" }

func (d *DocumentChunk) BeforeCreate(tx *gorm.DB) error {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	return nil
}
