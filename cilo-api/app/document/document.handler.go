package document

import (
	"github.com/gofiber/fiber/v2"
)

type DocumentHandler interface {
	List(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	GetByID(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
	Reindex(c *fiber.Ctx) error
}

type documentHandler struct {
	UseCase DocumentUseCase
}

func NewDocumentHandler(useCase DocumentUseCase) DocumentHandler {
	return &documentHandler{
		UseCase: useCase,
	}
}

func (h *documentHandler) List(c *fiber.Ctx) error {
	return h.UseCase.List(c)
}

func (h *documentHandler) Create(c *fiber.Ctx) error {
	return h.UseCase.Create(c)
}

func (h *documentHandler) GetByID(c *fiber.Ctx) error {
	return h.UseCase.GetByID(c)
}

func (h *documentHandler) Update(c *fiber.Ctx) error {
	return h.UseCase.Update(c)
}

func (h *documentHandler) Delete(c *fiber.Ctx) error {
	return h.UseCase.Delete(c)
}

func (h *documentHandler) Reindex(c *fiber.Ctx) error {
	return h.UseCase.Reindex(c)
}
