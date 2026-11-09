package entity

import (
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

type ChunkEmbedding struct {
	ID         uuid.UUID       `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	ChunkID    uuid.UUID       `gorm:"column:chunk_id;type:uuid;not null;uniqueIndex"`
	Chunk      *DocumentChunk  `gorm:"foreignKey:ChunkID;constraint:OnDelete:CASCADE" json:"-"`
	DocumentID uuid.UUID       `gorm:"column:document_id;type:uuid;not null;index"`
	Document   *Document       `gorm:"foreignKey:DocumentID;constraint:OnDelete:CASCADE" json:"-"`
	Embedding  pgvector.Vector `gorm:"column:embedding;type:vector(768)" json:"-"`
	CreatedAt  time.Time       `gorm:"column:created_at;type:timestamptz" json:"created_at"`
}

func (ChunkEmbedding) TableName() string { return "cilo.chunk_embeddings" }

func (c *ChunkEmbedding) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}
