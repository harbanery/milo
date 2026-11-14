package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Category status values (DROID.md categories.status enum).
const (
	CategoryActive   = "AKTIF"
	CategoryInactive = "NONAKTIF"
)

// Category mirrors DROID.md table categories: the contact card shown when the
// AI cannot answer (contact_name, phone, service_hours) plus display metadata.
type Category struct {
	ID           uuid.UUID `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	// Code selalu berformat KAT-001; keunikan nilai non-kosong dijamin
	// partial index categories_code_unique di config/gorm.go.
	Code         string    `gorm:"column:code;type:varchar(30)" json:"code"`
	Name         string    `gorm:"column:name;type:varchar(255);uniqueIndex;not null" json:"name"`
	ContactName  string    `gorm:"column:contact_name;type:varchar(255)" json:"contact_name"`
	Phone        string    `gorm:"column:phone;type:varchar(50)" json:"phone"`
	ServiceHours string    `gorm:"column:service_hours;type:varchar(255)" json:"service_hours"`
	Description  string    `gorm:"column:description;type:text" json:"description"`
	Status       string    `gorm:"column:status;type:varchar(20);default:AKTIF" json:"status"`
	Color        string    `gorm:"column:color;type:varchar(30)" json:"color"`
	Icon         string    `gorm:"column:icon;type:varchar(50)" json:"icon"`
	IsDefault    bool      `gorm:"column:is_default;type:boolean;default:false" json:"is_default"`
	CreatedAt    time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt    time.Time `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (Category) TableName() string { return "cilo.categories" }

func (c *Category) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}
