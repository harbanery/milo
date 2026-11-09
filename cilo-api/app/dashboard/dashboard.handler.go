package dashboard

import (
	"github.com/gofiber/fiber/v2"
)

type DashboardHandler interface {
	GetMetrics(c *fiber.Ctx) error
}

type dashboardHandler struct {
	UseCase DashboardUseCase
}

func NewDashboardHandler(useCase DashboardUseCase) DashboardHandler {
	return &dashboardHandler{
		UseCase: useCase,
	}
}

func (h *dashboardHandler) GetMetrics(c *fiber.Ctx) error {
	return h.UseCase.GetMetrics(c)
}
