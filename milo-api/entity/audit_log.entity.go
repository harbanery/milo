package entity

import (
	"time"

	"gorm.io/gorm"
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
// DROID.md: id is BIGINT (unchanged). user_id now BIGINT too (db campion
// fix-list: uuid ganti bigint).
type AuditLog struct {
	ID         int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	UserID     *int64    `gorm:"column:user_id;type:bigint;index" json:"user_id"`
	Action     string    `gorm:"column:action;type:varchar(100);not null;index" json:"action"`
	Module     string    `gorm:"column:module;type:varchar(50);not null;index" json:"module"`
	EntityType string    `gorm:"column:entity_type;type:varchar(50)" json:"entity_type"`
	EntityID   string    `gorm:"column:entity_id;type:varchar(255)" json:"entity_id"`
	Detail     string    `gorm:"column:detail;type:jsonb" json:"detail"`
	Result     string    `gorm:"column:result;type:varchar(20);not null" json:"result"`
	IP         *string   `gorm:"column:ip;type:inet" json:"ip"`
	CreatedAt  time.Time `gorm:"column:created_at;type:timestamptz;index" json:"created_at"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). The audit trail is append-only in
	// practice.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (AuditLog) TableName() string { return "milo.audit_logs" }
