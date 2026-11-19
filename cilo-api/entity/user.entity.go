package entity

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// User role (DROID.md fix-list: users is ADMIN-ONLY — the EMPLOYEE role was
// taken out; employee identity is bypassed straight from the decoded JWT
// {data:{fullname, email, nik}}, never stored as a users row).
const (
	RoleAdmin = "ADMIN"
)

// User mirrors DROID.md table users: the ADMIN account only (DROID.md
// fix-list). Employees never get a row — their identity rides the JWT.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type User struct {
	ID    int64  `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	SsoID string `gorm:"column:sso_id;type:varchar(255);uniqueIndex;not null" json:"sso_id"`
	// NIK NOT NULL + UNIQUE (DROID.md fix-list "untuk nik table users, not
	// null dan unique"). Keunikan dijamin index penuh users_nik_unique di
	// config/gorm.go — bukan tag uniqueIndex (AutoMigrate bisa membuat
	// index kembar dengan nama lain).
	NIK       string    `gorm:"column:nik;type:varchar(64);not null" json:"nik"`
	Name      string    `gorm:"column:name;type:varchar(255);not null" json:"name"`
	Unit      string    `gorm:"column:unit;type:varchar(255)" json:"unit"`
	Role      string    `gorm:"column:role;type:varchar(20);default:ADMIN" json:"role"`
	IsActive  bool      `gorm:"column:is_active;type:boolean;default:true" json:"is_active"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). GORM reads auto-filter it.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (User) TableName() string { return "cilo.users" }

func (u *User) BeforeCreate(tx *gorm.DB) error {
	if strings.TrimSpace(u.Role) == "" {
		u.Role = RoleAdmin
	}
	return nil
}
