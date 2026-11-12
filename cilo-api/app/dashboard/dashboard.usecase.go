package dashboard

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"

	"github.com/cilo-chatbot/cilo-api/helper"
)

const dashboardCacheKey = "cache:dashboard"
const dashboardCacheTTL = 60 * time.Second

type DashboardUseCase interface {
	GetMetrics(c *fiber.Ctx) error
}

type dashboardUseCase struct {
	Log   *logrus.Logger
	Repo  DashboardRepository
	Redis *redis.Client
}

func NewDashboardUseCase(log *logrus.Logger, repo DashboardRepository, redis *redis.Client) DashboardUseCase {
	return &dashboardUseCase{
		Log:   log,
		Repo:  repo,
		Redis: redis,
	}
}

// GetMetrics handles GET /v1/admin/dashboard with a 60s Redis cache.
func (u *dashboardUseCase) GetMetrics(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "DASHBOARD METRICS"

	u.Log.WithFields(helper.LogFields(sessionID, module, "request", nil)).Info("")

	if u.Redis != nil {
		cached, err := u.Redis.Get(c.Context(), dashboardCacheKey).Bytes()
		if err == nil && len(cached) > 0 {
			metrics := new(DashboardData)
			if json.Unmarshal(cached, metrics) == nil {
				u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"cache": true})).Info("")
				return helper.OK(c, "ok", metrics)
			}
		}
	}

	metrics, err := u.Repo.GetMetrics()
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat metrik dashboard")
	}

	if u.Redis != nil {
		encoded, err := json.Marshal(metrics)
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := u.Redis.SetEx(ctx, dashboardCacheKey, encoded, dashboardCacheTTL).Err(); err != nil {
				u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Warn("")
			}
		}
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", metrics)).Info("")
	return helper.OK(c, "ok", metrics)
}
