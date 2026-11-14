package entity

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// User roles (DROID.md users.role enum). Admins are ordinary users rows with
// role=ADMIN, so the schema keeps exactly the 14 documented tables.
const (
	RoleEmployee = "EMPLOYEE"
	RoleAdmin    = "ADMIN"
)

// User mirrors DROID.md table users: identity copied from SSO C-Office on
// first login. Only the asker's identity is stored; no sensitive HR data.
type User struct {
	ID        uuid.UUID `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	SsoID     string    `gorm:"column:sso_id;type:varchar(255);uniqueIndex;not null" json:"sso_id"`
	// NIK boleh kosong (user SSO dev mode tanpa NIK); keunikan nilai non-kosong
	// dijamin partial index users_nik_unique di config/gorm.go, BUKAN tag
	// uniqueIndex (index penuh akan menolak dua user dengan nik='').
	NIK       string    `gorm:"column:nik;type:varchar(64)" json:"nik"`
	Name      string    `gorm:"column:name;type:varchar(255);not null" json:"name"`
	Unit      string    `gorm:"column:unit;type:varchar(255)" json:"unit"`
	Role      string    `gorm:"column:role;type:varchar(20);default:EMPLOYEE" json:"role"`
	IsActive  bool      `gorm:"column:is_active;type:boolean;default:true" json:"is_active"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (User) TableName() string { return "cilo.users" }

func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	if strings.TrimSpace(u.Role) == "" {
		u.Role = RoleEmployee
	}
	return nil
}
