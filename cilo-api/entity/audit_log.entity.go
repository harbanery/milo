package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type AuditLog struct {
	ID        uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	AdminID   *uuid.UUID `gorm:"column:admin_id;type:uuid;index" json:"admin_id"`
	UserID    *uuid.UUID `gorm:"column:user_id;type:uuid;index" json:"user_id"`
	Action    string     `gorm:"column:action;type:varchar(100);not null;index" json:"action"`
	Module    string     `gorm:"column:module;type:varchar(50);not null;index" json:"module"`
	TargetID  *string    `gorm:"column:target_id;type:varchar(255)" json:"target_id"`
	Detail    string     `gorm:"column:detail;type:jsonb" json:"detail"`
	IP        string     `gorm:"column:ip;type:varchar(64)" json:"ip"`
	Status    string     `gorm:"column:status;type:varchar(20);not null" json:"status"`
	CreatedAt time.Time  `gorm:"column:created_at;type:timestamptz;index" json:"created_at"`
}

func (AuditLog) TableName() string { return "cilo.audit_logs" }

func (a *AuditLog) BeforeCreate(tx *gorm.DB) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	return nil
}
