package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Faq struct {
	ID         uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	CategoryID *uuid.UUID `gorm:"column:category_id;type:uuid;index" json:"category_id"`
	Category   *Category  `gorm:"foreignKey:CategoryID;constraint:OnDelete:SET NULL" json:"category,omitempty"`
	Question   string     `gorm:"column:question;type:text;not null" json:"question"`
	Answer     string     `gorm:"column:answer;type:text;not null" json:"answer"`
	Status     string     `gorm:"column:status;type:varchar(20);default:active;index" json:"status"`
	CreatedBy  *uuid.UUID `gorm:"column:created_by;type:uuid" json:"created_by"`
	CreatedAt  time.Time  `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (Faq) TableName() string { return "cilo.faqs" }

func (f *Faq) BeforeCreate(tx *gorm.DB) error {
	if f.ID == uuid.Nil {
		f.ID = uuid.New()
	}
	return nil
}
