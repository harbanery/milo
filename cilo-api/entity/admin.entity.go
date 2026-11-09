package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Admin struct {
	ID           uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	Email        string     `gorm:"column:email;type:varchar(255);uniqueIndex;not null" json:"email"`
	Name         string     `gorm:"column:name;type:varchar(255);not null" json:"name"`
	PasswordHash string     `gorm:"column:password_hash;type:varchar(255);not null" json:"-"`
	Role         string     `gorm:"column:role;type:varchar(50);default:superadmin" json:"role"`
	LastLoginAt  *time.Time `gorm:"column:last_login_at;type:timestamptz" json:"last_login_at"`
	CreatedAt    time.Time  `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (Admin) TableName() string { return "cilo.admins" }

func (a *Admin) BeforeCreate(tx *gorm.DB) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	return nil
}
