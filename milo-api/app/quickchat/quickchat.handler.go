package quickchat

import (
	"github.com/gofiber/fiber/v2"
)

type QuickChatHandler interface {
	List(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
	PortalList(c *fiber.Ctx) error

	ListCategories(c *fiber.Ctx) error
	CreateCategory(c *fiber.Ctx) error
	UpdateCategory(c *fiber.Ctx) error
	DeleteCategory(c *fiber.Ctx) error
}

type quickChatHandler struct {
	UseCase QuickChatUseCase
}

func NewQuickChatHandler(useCase QuickChatUseCase) QuickChatHandler {
	return &quickChatHandler{
		UseCase: useCase,
	}
}

func (h *quickChatHandler) List(c *fiber.Ctx) error {
	return h.UseCase.List(c)
}

func (h *quickChatHandler) Create(c *fiber.Ctx) error {
	return h.UseCase.Create(c)
}

func (h *quickChatHandler) Update(c *fiber.Ctx) error {
	return h.UseCase.Update(c)
}

func (h *quickChatHandler) Delete(c *fiber.Ctx) error {
	return h.UseCase.Delete(c)
}

func (h *quickChatHandler) PortalList(c *fiber.Ctx) error {
	return h.UseCase.PortalList(c)
}

func (h *quickChatHandler) ListCategories(c *fiber.Ctx) error {
	return h.UseCase.ListCategories(c)
}

func (h *quickChatHandler) CreateCategory(c *fiber.Ctx) error {
	return h.UseCase.CreateCategory(c)
}

func (h *quickChatHandler) UpdateCategory(c *fiber.Ctx) error {
	return h.UseCase.UpdateCategory(c)
}

func (h *quickChatHandler) DeleteCategory(c *fiber.Ctx) error {
	return h.UseCase.DeleteCategory(c)
}
