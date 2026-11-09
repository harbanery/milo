package conversation

import (
	"github.com/gofiber/fiber/v2"
)

type ConversationHandler interface {
	List(c *fiber.Ctx) error
	GetDetail(c *fiber.Ctx) error
}

type conversationHandler struct {
	UseCase ConversationUseCase
}

func NewConversationHandler(useCase ConversationUseCase) ConversationHandler {
	return &conversationHandler{
		UseCase: useCase,
	}
}

func (h *conversationHandler) List(c *fiber.Ctx) error {
	return h.UseCase.List(c)
}

func (h *conversationHandler) GetDetail(c *fiber.Ctx) error {
	return h.UseCase.GetDetail(c)
}
