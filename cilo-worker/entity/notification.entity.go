package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Notification is an admin-facing notification (DROID.md admin menu 5).
// The worker writes index_done/index_failed rows after each ingest job;
// the admin panel shows them in the header bell. Migrations are owned by
// cilo-api (it AutoMigrates this table at boot).
type Notification struct {
	ID    uuid.UUID `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	Type  string    `gorm:"column:type;type:varchar(30);not null" json:"type"` // index_done | index_failed | system
	Title string    `gorm:"column:title;type:varchar(200);not null" json:"title"`
	Body  string    `gorm:"column:body;type:text;default:''" json:"body"`
	// EntityType/EntityID point to the related row (e.g. document).
	EntityType string     `gorm:"column:entity_type;type:varchar(40);default:''" json:"entity_type"`
	EntityID   *uuid.UUID `gorm:"column:entity_id;type:uuid" json:"entity_id"`
	IsRead     bool       `gorm:"column:is_read;type:boolean;default:false;index" json:"is_read"`
	CreatedAt  time.Time  `gorm:"column:created_at;type:timestamptz;index" json:"created_at"`
}

func (Notification) TableName() string { return "cilo.notifications" }

func (n *Notification) BeforeCreate(tx *gorm.DB) error {
	if n.ID == uuid.Nil {
		n.ID = uuid.New()
	}
	return nil
}
