package audit

import (
	"github.com/gofiber/fiber/v2"
)

type AuditHandler interface {
	List(c *fiber.Ctx) error
}

type auditHandler struct {
	UseCase AuditUseCase
}

func NewAuditHandler(useCase AuditUseCase) AuditHandler {
	return &auditHandler{
		UseCase: useCase,
	}
}

func (h *auditHandler) List(c *fiber.Ctx) error {
	return h.UseCase.List(c)
}
