package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type User struct {
	ID         uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	SsoID      string     `gorm:"column:sso_id;type:varchar(255);uniqueIndex;not null" json:"sso_id"`
	Email      string     `gorm:"column:email;type:varchar(255);uniqueIndex;not null" json:"email"`
	NIK        string     `gorm:"column:nik;type:varchar(64);index" json:"nik"`
	Name       string     `gorm:"column:name;type:varchar(255);not null" json:"name"`
	Department string     `gorm:"column:department;type:varchar(255)" json:"department"`
	Position   string     `gorm:"column:position;type:varchar(255)" json:"position"`
	IsActive   bool       `gorm:"column:is_active;type:boolean;default:true" json:"is_active"`
	LastSeenAt *time.Time `gorm:"column:last_seen_at;type:timestamptz" json:"last_seen_at"`
	CreatedAt  time.Time  `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (User) TableName() string { return "cilo.users" }

func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	return nil
}
