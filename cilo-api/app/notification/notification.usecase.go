package notification

import (
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"github.com/cilo-chatbot/cilo-api/helper"
)

type NotificationUseCase interface {
	List(c *fiber.Ctx) error
	UnreadCount(c *fiber.Ctx) error
	MarkRead(c *fiber.Ctx) error
	MarkAllRead(c *fiber.Ctx) error
}

type notificationUseCase struct {
	Log      *logrus.Logger
	Validate *validator.Validate
	Repo     NotificationRepository
}

func NewNotificationUseCase(
	log *logrus.Logger,
	validate *validator.Validate,
	repo NotificationRepository,
) NotificationUseCase {
	return &notificationUseCase{
		Log:      log,
		Validate: validate,
		Repo:     repo,
	}
}

// List handles GET /v1/admin/notifications?unread=1&page=&page_size=.
func (u *notificationUseCase) List(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "LIST NOTIFICATIONS"

	page, pageSize := helper.GetPagination(c)
	unreadOnly := c.Query("unread") == "1" || c.Query("unread") == "true"
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{
		"unread":    unreadOnly,
		"page":      page,
		"page_size": pageSize,
	})).Info("")

	notifications, total, err := u.Repo.FindAll(page, pageSize, unreadOnly)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat notifikasi")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{
		"total": total,
		"items": len(notifications),
	})).Info("")
	return helper.OK(c, "ok", NotificationListResponse{
		Notifications: notifications,
		Meta:          helper.BuildMeta(page, pageSize, total),
	})
}

// UnreadCount handles GET /v1/admin/notifications/unread-count.
func (u *notificationUseCase) UnreadCount(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "UNREAD NOTIFICATIONS"

	u.Log.WithFields(helper.LogFields(sessionID, module, "request", nil)).Info("")

	unread, err := u.Repo.CountUnread()
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghitung notifikasi")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"unread": unread})).Info("")
	return helper.OK(c, "ok", UnreadCountResponse{Unread: unread})
}

// MarkRead handles PUT /v1/admin/notifications/:id/read.
func (u *notificationUseCase) MarkRead(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "MARK NOTIFICATION READ"

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID notifikasi tidak valid"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "ID notifikasi tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id})).Info("")

	if _, err := u.Repo.FindByID(id); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Warn("")
		return fiber.NewError(fiber.StatusNotFound, "Notifikasi tidak ditemukan")
	}
	if err := u.Repo.MarkRead(id); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menandai notifikasi")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"id": id})).Info("")
	return helper.OK(c, "Notifikasi ditandai dibaca", nil)
}

// MarkAllRead handles PUT /v1/admin/notifications/read-all.
func (u *notificationUseCase) MarkAllRead(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "MARK ALL NOTIFICATIONS READ"

	u.Log.WithFields(helper.LogFields(sessionID, module, "request", nil)).Info("")

	if err := u.Repo.MarkAllRead(); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menandai notifikasi")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", nil)).Info("")
	return helper.OK(c, "Semua notifikasi ditandai dibaca", nil)
}
