package auth

import (
	"github.com/gofiber/fiber/v2"
)

type AuthHandler interface {
	AdminLogin(c *fiber.Ctx) error
	AdminMe(c *fiber.Ctx) error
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

func (h *authHandler) AdminLogin(c *fiber.Ctx) error {
	return h.UseCase.AdminLogin(c)
}

func (h *authHandler) AdminMe(c *fiber.Ctx) error {
	return h.UseCase.AdminMe(c)
}

func (h *authHandler) SSO(c *fiber.Ctx) error {
	return h.UseCase.SSO(c)
}

func (h *authHandler) UserMe(c *fiber.Ctx) error {
	return h.UseCase.UserMe(c)
}
