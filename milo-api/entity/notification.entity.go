package entity

import (
	"time"

	"gorm.io/gorm"
)

// Notification types (DROID.md notifications.type enum).
const (
	NotificationIndexDone      = "INDEKS_SELESAI"
	NotificationIndexFailed    = "INDEKS_GAGAL"
	NotificationFaqNeedsReview = "FAQ_PERLU_TINJAUAN"
	NotificationSystem         = "SISTEM"
)

// Notification mirrors DROID.md table notifications: system notices for admins.
// A nil UserID means the notification targets all admins.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type Notification struct {
	ID         int64      `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	UserID     *int64     `gorm:"column:user_id;type:bigint;index" json:"user_id"`
	Type       string     `gorm:"column:type;type:varchar(40);not null" json:"type"`
	Title      string     `gorm:"column:title;type:varchar(200);not null" json:"title"`
	Body       string     `gorm:"column:body;type:text;default:''" json:"body"`
	EntityType string     `gorm:"column:entity_type;type:varchar(40)" json:"entity_type"`
	EntityID   *int64     `gorm:"column:entity_id;type:bigint" json:"entity_id"`
	IsRead     bool       `gorm:"column:is_read;type:boolean;default:false;index" json:"is_read"`
	CreatedAt  time.Time  `gorm:"column:created_at;type:timestamptz;index" json:"created_at"`
	ReadAt     *time.Time `gorm:"column:read_at;type:timestamptz" json:"read_at"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes).
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (Notification) TableName() string { return "milo.notifications" }
