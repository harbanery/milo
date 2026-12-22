package entity

import (
	"time"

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
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type Faq struct {
	ID         int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Question   string    `gorm:"column:question;type:text;not null" json:"question"`
	Answer     string    `gorm:"column:answer;type:text;not null" json:"answer"`
	CategoryID *int64    `gorm:"column:category_id;type:bigint;index" json:"category_id"`
	Category   *Category `gorm:"foreignKey:CategoryID;constraint:OnDelete:SET NULL" json:"category,omitempty"`
	// Status: AKTIF | PERLU_TINJAUAN | NONAKTIF.
	Status     string          `gorm:"column:status;type:varchar(20);default:AKTIF;index" json:"status"`
	Embedding  pgvector.Vector `gorm:"column:embedding;type:vector(768)" json:"-"`
	EmbeddedAt *time.Time      `gorm:"column:embedded_at;type:timestamptz" json:"embedded_at"`
	ReviewedAt *time.Time      `gorm:"column:reviewed_at;type:timestamptz" json:"reviewed_at"`
	CreatedBy  *int64          `gorm:"column:created_by;type:bigint" json:"created_by"`
	UpdatedBy  *int64          `gorm:"column:updated_by;type:bigint" json:"updated_by"`
	CreatedAt  time.Time       `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt  time.Time       `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). Raw vector/LIKE SQL filters it
	// explicitly; admin (milo-portal) deletes set this column.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (Faq) TableName() string { return "milo.faqs" }
