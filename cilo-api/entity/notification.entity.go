package entity

import (
	"time"

	"github.com/google/uuid"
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
type Notification struct {
	ID         uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	UserID     *uuid.UUID `gorm:"column:user_id;type:uuid;index" json:"user_id"`
	Type       string     `gorm:"column:type;type:varchar(40);not null" json:"type"`
	Title      string     `gorm:"column:title;type:varchar(200);not null" json:"title"`
	Body       string     `gorm:"column:body;type:text;default:''" json:"body"`
	EntityType string     `gorm:"column:entity_type;type:varchar(40)" json:"entity_type"`
	EntityID   *uuid.UUID `gorm:"column:entity_id;type:uuid" json:"entity_id"`
	IsRead     bool       `gorm:"column:is_read;type:boolean;default:false;index" json:"is_read"`
	CreatedAt  time.Time  `gorm:"column:created_at;type:timestamptz;index" json:"created_at"`
	ReadAt     *time.Time `gorm:"column:read_at;type:timestamptz" json:"read_at"`
}

func (Notification) TableName() string { return "cilo.notifications" }

func (n *Notification) BeforeCreate(tx *gorm.DB) error {
	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	return nil
}
