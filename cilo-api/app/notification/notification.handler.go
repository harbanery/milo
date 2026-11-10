package notification

import (
	"github.com/gofiber/fiber/v2"
)

type NotificationHandler interface {
	List(c *fiber.Ctx) error
	UnreadCount(c *fiber.Ctx) error
	MarkRead(c *fiber.Ctx) error
	MarkAllRead(c *fiber.Ctx) error
}

type notificationHandler struct {
	UseCase NotificationUseCase
}

func NewNotificationHandler(useCase NotificationUseCase) NotificationHandler {
	return &notificationHandler{
		UseCase: useCase,
	}
}

func (h *notificationHandler) List(c *fiber.Ctx) error {
	return h.UseCase.List(c)
}

func (h *notificationHandler) UnreadCount(c *fiber.Ctx) error {
	return h.UseCase.UnreadCount(c)
}

func (h *notificationHandler) MarkRead(c *fiber.Ctx) error {
	return h.UseCase.MarkRead(c)
}

func (h *notificationHandler) MarkAllRead(c *fiber.Ctx) error {
	return h.UseCase.MarkAllRead(c)
}
