package audit

import (
	"encoding/json"
	"strings"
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

// buildAuditEntry assembles a DROID.md audit_logs row. targetID is stored in
// entity_id; the module is normalized to one of the four documented enum
// values and the status to BERHASIL/GAGAL.
func buildAuditEntry(c *fiber.Ctx, module string, action string, targetID string, status string, detail map[string]any) entity.AuditLog {
	entry := entity.AuditLog{
		Action: action,
		Module: normalizeModule(module),
		Result: normalizeResult(status),
		Detail: "{}",
	}
	if targetID != "" {
		entry.EntityID = targetID
	}
	if detail != nil {
		if encoded, err := json.Marshal(detail); err == nil {
			entry.Detail = string(encoded)
		}
	}
	if ip := strings.TrimSpace(c.IP()); ip != "" && ip != "0.0.0.0" {
		entry.IP = &ip
	}
	return entry
}

// normalizeModule maps the internal module strings to the DROID.md enum
// (PERCAKAPAN | KNOWLEDGE_BASE | PENGATURAN | SISTEM).
func normalizeModule(module string) string {
	switch strings.ToUpper(strings.TrimSpace(module)) {
	case entity.AuditModuleConversation, "CONVERSATION", "CONVERSATIONS", "CHAT", "MESSAGE", "MESSAGES":
		return entity.AuditModuleConversation
	case entity.AuditModuleKnowledgeBase, "DOCUMENT", "DOCUMENTS", "FAQ", "FAQS", "KNOWLEDGE":
		return entity.AuditModuleKnowledgeBase
	case entity.AuditModuleSettings, "SETTING", "SETTINGS", "CATEGORY", "CATEGORIES", "QUICK_CHAT", "QUICK_CHATS", "MASTER":
		return entity.AuditModuleSettings
	default:
		return entity.AuditModuleSystem
	}
}

// normalizeResult maps status strings to BERHASIL/GAGAL.
func normalizeResult(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "failed", "failure", "error", "gagal":
		return entity.AuditResultFailed
	default:
		return entity.AuditResultSuccess
	}
}

// Record writes an audit entry, deriving the actor from request claims.
func (u *auditUseCase) Record(c *fiber.Ctx, module string, action string, targetID string, status string, detail map[string]any) {
	sessionID := helper.GenerateSessionID()
	logModule := "RECORD AUDIT"

	entry := buildAuditEntry(c, module, action, targetID, status, detail)

	if claims := middleware.GetClaims(c); claims != nil {
		if id, err := uuid.Parse(claims.Sub); err == nil {
			entry.UserID = &id
		}
	}

	if err := u.Repo.Create(&entry); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, logModule, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
	}
}

// RecordAdmin writes an audit entry with an explicit admin actor.
func (u *auditUseCase) RecordAdmin(c *fiber.Ctx, adminID uuid.UUID, module string, action string, targetID string, status string, detail map[string]any) {
	sessionID := helper.GenerateSessionID()
	logModule := "RECORD AUDIT"

	entry := buildAuditEntry(c, module, action, targetID, status, detail)
	entry.UserID = &adminID

	if err := u.Repo.Create(&entry); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, logModule, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
	}
}

// List handles GET /v1/admin/audit-logs with filters and pagination.
func (u *auditUseCase) List(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "LIST AUDIT LOG"

	page, pageSize := helper.GetPagination(c)

	filter := AuditFilter{
		Module:   c.Query("module"),
		Action:   c.Query("action"),
		Result:   c.Query("result"),
		Page:     page,
		PageSize: pageSize,
	}
	if filter.Result == "" {
		filter.Result = c.Query("status")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{
		"module":    filter.Module,
		"action":    filter.Action,
		"result":    filter.Result,
		"page":      page,
		"page_size": pageSize,
	})).Info("")

	if start := c.Query("start"); start != "" {
		parsed, ok := parseTimeParam(start)
		if !ok {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Parameter start tidak valid"))).Warn("")
			return fiber.NewError(fiber.StatusBadRequest, "Parameter start tidak valid (gunakan YYYY-MM-DD atau RFC3339)")
		}
		filter.StartTime = parsed
	}
	if end := c.Query("end"); end != "" {
		parsed, ok := parseTimeParam(end)
		if !ok {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Parameter end tidak valid"))).Warn("")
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
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat audit log")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{
		"total": total,
		"items": len(entries),
	})).Info("")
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
