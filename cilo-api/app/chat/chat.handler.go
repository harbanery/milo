package chat

import (
	"github.com/gofiber/fiber/v2"
)

type ChatHandler interface {
	Welcome(c *fiber.Ctx) error
	SendMessage(c *fiber.Ctx) error
	ListConversations(c *fiber.Ctx) error
	GetConversation(c *fiber.Ctx) error
	DeleteConversation(c *fiber.Ctx) error
	Feedback(c *fiber.Ctx) error
	RetrievalPreview(c *fiber.Ctx) error
}

type chatHandler struct {
	UseCase ChatUseCase
}

func NewChatHandler(useCase ChatUseCase) ChatHandler {
	return &chatHandler{
		UseCase: useCase,
	}
}

func (h *chatHandler) Welcome(c *fiber.Ctx) error {
	return h.UseCase.Welcome(c)
}

func (h *chatHandler) SendMessage(c *fiber.Ctx) error {
	return h.UseCase.SendMessage(c)
}

func (h *chatHandler) ListConversations(c *fiber.Ctx) error {
	return h.UseCase.ListConversations(c)
}

func (h *chatHandler) GetConversation(c *fiber.Ctx) error {
	return h.UseCase.GetConversation(c)
}

func (h *chatHandler) DeleteConversation(c *fiber.Ctx) error {
	return h.UseCase.DeleteConversation(c)
}

func (h *chatHandler) Feedback(c *fiber.Ctx) error {
	return h.UseCase.Feedback(c)
}

func (h *chatHandler) RetrievalPreview(c *fiber.Ctx) error {
	return h.UseCase.RetrievalPreview(c)
}
