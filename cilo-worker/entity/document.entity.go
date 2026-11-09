package entity

import (
	"time"

	"github.com/google/uuid"
)

// Document maps table cilo.documents (SPEC section 2, table 4).
// Rows are created/owned by cilo-api; the worker only updates
// index_status, chunk_count and indexed_at.
type Document struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	CategoryID   *uuid.UUID `gorm:"type:uuid" json:"category_id"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	Version      string     `json:"version"`
	FileName     string     `json:"file_name"`
	FileURL      string     `json:"file_url"`
	FilePublicID string     `json:"file_public_id"`
	FileType     string     `json:"file_type"`
	MimeType     string     `json:"mime_type"`
	FileSize     int64      `json:"file_size"`
	ChunkCount   int        `json:"chunk_count"`
	IndexStatus  string     `json:"index_status"`
	IndexedAt    *time.Time `json:"indexed_at"`
	CreatedBy    *uuid.UUID `gorm:"type:uuid" json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// TableName pins the entity to the explicit cilo schema.
func (Document) TableName() string { return "cilo.documents" }
