package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Document struct {
	ID           uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	CategoryID   *uuid.UUID `gorm:"column:category_id;type:uuid;index" json:"category_id"`
	Category     *Category  `gorm:"foreignKey:CategoryID;constraint:OnDelete:RESTRICT" json:"category,omitempty"`
	Title        string     `gorm:"column:title;type:varchar(255);not null" json:"title"`
	Description  string     `gorm:"column:description;type:text" json:"description"`
	Version      string     `gorm:"column:version;type:varchar(50)" json:"version"`
	FileName     string     `gorm:"column:file_name;type:varchar(255)" json:"file_name"`
	FileURL      string     `gorm:"column:file_url;type:text" json:"file_url"`
	FilePublicID string     `gorm:"column:file_public_id;type:varchar(255)" json:"file_public_id"`
	FileType     string     `gorm:"column:file_type;type:varchar(20)" json:"file_type"`
	MimeType     string     `gorm:"column:mime_type;type:varchar(255)" json:"mime_type"`
	FileSize     int64      `gorm:"column:file_size;type:bigint" json:"file_size"`
	ChunkCount   int        `gorm:"column:chunk_count;type:int;default:0" json:"chunk_count"`
	IndexStatus  string     `gorm:"column:index_status;type:varchar(20);default:pending;index" json:"index_status"`
	IndexedAt    *time.Time `gorm:"column:indexed_at;type:timestamptz" json:"indexed_at"`
	CreatedBy    *uuid.UUID `gorm:"column:created_by;type:uuid" json:"created_by"`
	CreatedAt    time.Time  `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (Document) TableName() string { return "cilo.documents" }

func (d *Document) BeforeCreate(tx *gorm.DB) error {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	return nil
}
