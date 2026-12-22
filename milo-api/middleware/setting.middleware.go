package middleware

import (
	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/milo-chatbot/milo-api/entity"
	"github.com/milo-chatbot/milo-api/helper"
)

// NewSettingMiddleware loads system_settings once per request and stores the
// copy in Locals (helper.SettingsLocalKey). The primary source is the Redis
// cache (DROID.md fix-list: settings disimpan di Redis sehingga tidak ada
// perubahan kecuali ketika diubah lagi); a miss falls back to one DB read
// and re-populates the cache. Every consumer (pagination page_size, chat
// threshold/timeout) reads the Locals copy via helper.GetAppSettings.
func NewSettingMiddleware(db *gorm.DB, rdb *redis.Client, log *logrus.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if settings, ok := helper.LoadSystemSettingsCache(c.Context(), rdb); ok {
			c.Locals(helper.SettingsLocalKey, settings)
			return c.Next()
		}

		settings := LoadAppSettingsFromDB(db, log)
		// Best-effort repopulate; a Redis hiccup must never fail requests.
		if err := helper.StoreSystemSettingsCache(c.Context(), rdb, settings); err != nil {
			log.WithFields(helper.LogFields(helper.GenerateSessionID(), "SETTING MIDDLEWARE", "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		}
		c.Locals(helper.SettingsLocalKey, settings)
		return c.Next()
	}
}

// LoadAppSettingsFromDB reads the single system_settings row with the
// documented defaults for missing/zero values. Also used at boot to refresh
// the Redis snapshot so the cache always mirrors the database.
func LoadAppSettingsFromDB(db *gorm.DB, log *logrus.Logger) helper.AppSettings {
	settings := helper.DefaultAppSettings()
	setting := new(entity.SystemSetting)
	if err := db.Where("id = ?", 1).First(setting).Error; err != nil {
		return settings
	}
	if setting.Threshold > 0 && setting.Threshold <= 100 {
		settings.Threshold = setting.Threshold
	}
	if setting.TimeoutSeconds > 0 {
		settings.TimeoutSeconds = setting.TimeoutSeconds
	}
	if setting.PageSize > 0 {
		settings.PageSize = setting.PageSize
	}
	return settings
}
