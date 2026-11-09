package entity

import (
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

// ChunkEmbedding maps table cilo.chunk_embeddings (SPEC section 2, table 6).
// The vector column is 768-dimensional (Gemini text-embedding-004).
type ChunkEmbedding struct {
	ID         uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	ChunkID    uuid.UUID       `gorm:"type:uuid;index" json:"chunk_id"`
	DocumentID uuid.UUID       `gorm:"type:uuid;index" json:"document_id"`
	Embedding  pgvector.Vector `gorm:"type:vector(768)" json:"-"`
	CreatedAt  time.Time       `json:"created_at"`
}

// TableName pins the entity to the explicit cilo schema.
func (ChunkEmbedding) TableName() string { return "cilo.chunk_embeddings" }
