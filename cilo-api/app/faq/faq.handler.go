package faq

import (
	"github.com/gofiber/fiber/v2"
)

type FaqHandler interface {
	List(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	GetByID(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
}

type faqHandler struct {
	UseCase FaqUseCase
}

func NewFaqHandler(useCase FaqUseCase) FaqHandler {
	return &faqHandler{
		UseCase: useCase,
	}
}

func (h *faqHandler) List(c *fiber.Ctx) error {
	return h.UseCase.List(c)
}

func (h *faqHandler) Create(c *fiber.Ctx) error {
	return h.UseCase.Create(c)
}

func (h *faqHandler) GetByID(c *fiber.Ctx) error {
	return h.UseCase.GetByID(c)
}

func (h *faqHandler) Update(c *fiber.Ctx) error {
	return h.UseCase.Update(c)
}

func (h *faqHandler) Delete(c *fiber.Ctx) error {
	return h.UseCase.Delete(c)
}
