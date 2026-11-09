package category

import (
	"github.com/gofiber/fiber/v2"
)

type CategoryHandler interface {
	List(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	GetByID(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
	PortalContacts(c *fiber.Ctx) error
}

type categoryHandler struct {
	UseCase CategoryUseCase
}

func NewCategoryHandler(useCase CategoryUseCase) CategoryHandler {
	return &categoryHandler{
		UseCase: useCase,
	}
}

func (h *categoryHandler) List(c *fiber.Ctx) error {
	return h.UseCase.List(c)
}

func (h *categoryHandler) Create(c *fiber.Ctx) error {
	return h.UseCase.Create(c)
}

func (h *categoryHandler) GetByID(c *fiber.Ctx) error {
	return h.UseCase.GetByID(c)
}

func (h *categoryHandler) Update(c *fiber.Ctx) error {
	return h.UseCase.Update(c)
}

func (h *categoryHandler) Delete(c *fiber.Ctx) error {
	return h.UseCase.Delete(c)
}

func (h *categoryHandler) PortalContacts(c *fiber.Ctx) error {
	return h.UseCase.PortalContacts(c)
}
