package audit

import (
	"encoding/json"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
	"github.com/cilo-chatbot/cilo-api/middleware"
)

// Recorder writes audit log entries; implemented by AuditUseCase.
type Recorder interface {
	Record(c *fiber.Ctx, module string, action string, targetID string, status string, detail map[string]any)
	RecordAdmin(c *fiber.Ctx, adminID uuid.UUID, module string, action string, targetID string, status string, detail map[string]any)
}

type AuditUseCase interface {
	Recorder
	List(c *fiber.Ctx) error
}

type auditUseCase struct {
	Log  *logrus.Logger
	Repo AuditRepository
}

func NewAuditUseCase(log *logrus.Logger, repo AuditRepository) AuditUseCase {
	return &auditUseCase{
		Log:  log,
		Repo: repo,
	}
}

func buildAuditEntry(c *fiber.Ctx, module string, action string, targetID string, status string, detail map[string]any) entity.AuditLog {
	entry := entity.AuditLog{
		Action: action,
		Module: module,
		IP:     c.IP(),
		Status: status,
		Detail: "{}",
	}
	if targetID != "" {
		entry.TargetID = &targetID
	}
	if detail != nil {
		if encoded, err := json.Marshal(detail); err == nil {
			entry.Detail = string(encoded)
		}
	}
	return entry
}

// Record writes an audit entry, deriving the actor from request claims.
func (u *auditUseCase) Record(c *fiber.Ctx, module string, action string, targetID string, status string, detail map[string]any) {
	entry := buildAuditEntry(c, module, action, targetID, status, detail)

	if claims := middleware.GetClaims(c); claims != nil {
		if id, err := uuid.Parse(claims.Sub); err == nil {
			if claims.Role == "admin" {
				entry.AdminID = &id
			} else {
				entry.UserID = &id
			}
		}
	}

	if err := u.Repo.Create(&entry); err != nil {
		u.Log.Errorf("failed to write audit log %s/%s: %v", module, action, err)
	}
}

// RecordAdmin writes an audit entry with an explicit admin actor.
func (u *auditUseCase) RecordAdmin(c *fiber.Ctx, adminID uuid.UUID, module string, action string, targetID string, status string, detail map[string]any) {
	entry := buildAuditEntry(c, module, action, targetID, status, detail)
	entry.AdminID = &adminID

	if err := u.Repo.Create(&entry); err != nil {
		u.Log.Errorf("failed to write audit log %s/%s: %v", module, action, err)
	}
}

// List handles GET /v1/admin/audit-logs with filters and pagination.
func (u *auditUseCase) List(c *fiber.Ctx) error {
	page, pageSize := helper.GetPagination(c)

	filter := AuditFilter{
		Module:   c.Query("module"),
		Action:   c.Query("action"),
		Status:   c.Query("status"),
		Page:     page,
		PageSize: pageSize,
	}

	if start := c.Query("start"); start != "" {
		parsed, ok := parseTimeParam(start)
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, "Parameter start tidak valid (gunakan YYYY-MM-DD atau RFC3339)")
		}
		filter.StartTime = parsed
	}
	if end := c.Query("end"); end != "" {
		parsed, ok := parseTimeParam(end)
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, "Parameter end tidak valid (gunakan YYYY-MM-DD atau RFC3339)")
		}
		if len(end) == len("2006-01-02") {
			endOfDay := parsed.Add(24*time.Hour - time.Millisecond)
			parsed = &endOfDay
		}
		filter.EndTime = parsed
	}

	entries, total, err := u.Repo.FindAll(filter)
	if err != nil {
		u.Log.Errorf("failed to list audit logs: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat audit log")
	}

	return helper.OKWithMeta(c, "ok", entries, helper.BuildMeta(page, pageSize, total))
}

// parseTimeParam accepts RFC3339 or YYYY-MM-DD.
func parseTimeParam(value string) (*time.Time, bool) {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return &parsed, true
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return &parsed, true
	}
	return nil, false
}
