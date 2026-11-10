package entity

import (
	"time"

	"github.com/google/uuid"
)

// Audit modules (DROID.md audit_logs.module enum).
const (
	AuditModuleConversation  = "PERCAKAPAN"
	AuditModuleKnowledgeBase = "KNOWLEDGE_BASE"
	AuditModuleSettings      = "PENGATURAN"
	AuditModuleSystem        = "SISTEM"
)

// Audit results (DROID.md audit_logs.result enum).
const (
	AuditResultSuccess = "BERHASIL"
	AuditResultFailed  = "GAGAL"
)

// AuditLog mirrors DROID.md table audit_logs: admin activity trail.
type AuditLog struct {
	ID         int64      `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	UserID     *uuid.UUID `gorm:"column:user_id;type:uuid;index" json:"user_id"`
	Action     string     `gorm:"column:action;type:varchar(100);not null;index" json:"action"`
	Module     string     `gorm:"column:module;type:varchar(50);not null;index" json:"module"`
	EntityType string     `gorm:"column:entity_type;type:varchar(50)" json:"entity_type"`
	EntityID   string     `gorm:"column:entity_id;type:varchar(255)" json:"entity_id"`
	Detail     string     `gorm:"column:detail;type:jsonb" json:"detail"`
	Result     string     `gorm:"column:result;type:varchar(20);not null" json:"result"`
	IP         *string    `gorm:"column:ip;type:inet" json:"ip"`
	CreatedAt  time.Time  `gorm:"column:created_at;type:timestamptz;index" json:"created_at"`
}

func (AuditLog) TableName() string { return "cilo.audit_logs" }
