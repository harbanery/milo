package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Setting struct {
	ID        uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	Key       string     `gorm:"column:key;type:varchar(100);uniqueIndex;not null" json:"key"`
	Value     string     `gorm:"column:value;type:text" json:"value"`
	ValueType string     `gorm:"column:value_type;type:varchar(20);default:string" json:"value_type"`
	UpdatedBy *uuid.UUID `gorm:"column:updated_by;type:uuid" json:"updated_by"`
	UpdatedAt time.Time  `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (Setting) TableName() string { return "cilo.settings" }

func (s *Setting) BeforeCreate(tx *gorm.DB) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	return nil
}
