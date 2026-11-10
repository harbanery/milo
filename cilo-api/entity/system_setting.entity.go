package entity

import (
	"time"

	"github.com/google/uuid"
)

// SystemSetting mirrors DROID.md table system_settings: a single global row
// (id is always 1) holding the chatbot parameters.
type SystemSetting struct {
	ID             int16      `gorm:"column:id;type:smallint;primaryKey" json:"id"`
	Threshold      int        `gorm:"column:threshold;type:integer;default:85" json:"threshold"`
	TimeoutSeconds int        `gorm:"column:timeout_seconds;type:integer;default:5" json:"timeout_seconds"`
	PageSize       int        `gorm:"column:page_size;type:integer;default:10" json:"page_size"`
	UpdatedBy      *uuid.UUID `gorm:"column:updated_by;type:uuid" json:"updated_by"`
	UpdatedAt      time.Time  `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (SystemSetting) TableName() string { return "cilo.system_settings" }
