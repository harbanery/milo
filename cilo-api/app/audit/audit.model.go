package audit

import (
	"time"
)

// AuditFilter mirrors the query params accepted by GET /v1/admin/audit-logs.
type AuditFilter struct {
	Module    string
	Action    string
	Result    string
	StartTime *time.Time
	EndTime   *time.Time
	Page      int64
	PageSize  int64
}
