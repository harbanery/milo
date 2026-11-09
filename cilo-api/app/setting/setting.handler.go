package setting

import (
	"github.com/gofiber/fiber/v2"
)

type SettingHandler interface {
	List(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	PortalConfig(c *fiber.Ctx) error
}

type settingHandler struct {
	UseCase SettingUseCase
}

func NewSettingHandler(useCase SettingUseCase) SettingHandler {
	return &settingHandler{
		UseCase: useCase,
	}
}

func (h *settingHandler) List(c *fiber.Ctx) error {
	return h.UseCase.List(c)
}

func (h *settingHandler) Update(c *fiber.Ctx) error {
	return h.UseCase.Update(c)
}

func (h *settingHandler) PortalConfig(c *fiber.Ctx) error {
	return h.UseCase.PortalConfig(c)
}
