package entity

import (
	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

// DocumentChunk mirrors DROID.md table document_chunks: document text pieces
// with their pgvector embedding for semantic search (cosine distance).
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type DocumentChunk struct {
	ID         int64           `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	DocumentID int64           `gorm:"column:document_id;type:bigint;not null;index" json:"document_id"`
	Document   *Document       `gorm:"foreignKey:DocumentID;constraint:OnDelete:CASCADE" json:"-"`
	ChunkIndex int             `gorm:"column:chunk_index;type:integer;not null" json:"chunk_index"`
	PageNumber int             `gorm:"column:page_number;type:integer;default:0" json:"page_number"`
	Bab        string          `gorm:"column:bab;type:varchar(255)" json:"bab"`
	Pasal      string          `gorm:"column:pasal;type:varchar(255)" json:"pasal"`
	Content    string          `gorm:"column:content;type:text;not null" json:"content"`
	TokenCount int             `gorm:"column:token_count;type:integer;default:0" json:"token_count"`
	Embedding  pgvector.Vector `gorm:"column:embedding;type:vector(768)" json:"-"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). Re-indexing a document now soft-deletes
	// the stale chunks; raw vector/keyword SQL filters them out explicitly.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (DocumentChunk) TableName() string { return "cilo.document_chunks" }
