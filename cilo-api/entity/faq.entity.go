package entity

import (
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

// FAQ status values (DROID.md faqs.status enum).
const (
	FaqActive      = "AKTIF"
	FaqNeedsReview = "PERLU_TINJAUAN"
	FaqInactive    = "NONAKTIF"
)

// Faq mirrors DROID.md table faqs: official Q&A matched by vector search.
// The embedding column lives on the row itself.
type Faq struct {
	ID         uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	Question   string     `gorm:"column:question;type:text;not null" json:"question"`
	Answer     string     `gorm:"column:answer;type:text;not null" json:"answer"`
	CategoryID *uuid.UUID `gorm:"column:category_id;type:uuid;index" json:"category_id"`
	Category   *Category  `gorm:"foreignKey:CategoryID;constraint:OnDelete:SET NULL" json:"category,omitempty"`
	// Status: AKTIF | PERLU_TINJAUAN | NONAKTIF.
	Status     string          `gorm:"column:status;type:varchar(20);default:AKTIF;index" json:"status"`
	Embedding  pgvector.Vector `gorm:"column:embedding;type:vector(768)" json:"-"`
	EmbeddedAt *time.Time      `gorm:"column:embedded_at;type:timestamptz" json:"embedded_at"`
	ReviewedAt *time.Time      `gorm:"column:reviewed_at;type:timestamptz" json:"reviewed_at"`
	CreatedBy  *uuid.UUID      `gorm:"column:created_by;type:uuid" json:"created_by"`
	UpdatedBy  *uuid.UUID      `gorm:"column:updated_by;type:uuid" json:"updated_by"`
	CreatedAt  time.Time       `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt  time.Time       `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (Faq) TableName() string { return "cilo.faqs" }

func (f *Faq) BeforeCreate(tx *gorm.DB) error {
	if f.ID == uuid.Nil {
		f.ID = uuid.New()
	}
	return nil
}
