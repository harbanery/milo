package auth

import (
	"github.com/gofiber/fiber/v2"
)

// AuthHandler exposes the employee-facing auth endpoints. The admin login
// moved into the fullstack milo-portal app (DROID.md): milo-api no longer
// signs admin tokens.
type AuthHandler interface {
	SSO(c *fiber.Ctx) error
	UserMe(c *fiber.Ctx) error
}

type authHandler struct {
	UseCase AuthUseCase
}

func NewAuthHandler(useCase AuthUseCase) AuthHandler {
	return &authHandler{
		UseCase: useCase,
	}
}

func (h *authHandler) SSO(c *fiber.Ctx) error {
	return h.UseCase.SSO(c)
}

func (h *authHandler) UserMe(c *fiber.Ctx) error {
	return h.UseCase.UserMe(c)
}
