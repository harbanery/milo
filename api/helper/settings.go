package helper

import (
	"context"
	"encoding/json"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
)

// AppSettings is the hot copy of the single system_settings row (DROID.md
// fix-list: page_size untuk pagination diambil dari settings, dan settings
// disimpan di Redis sehingga tidak ada pembacaan DB kecuali setelah diubah).
type AppSettings struct {
	Threshold      int `json:"threshold"`
	TimeoutSeconds int `json:"timeout_seconds"`
	PageSize       int `json:"page_size"`
}

// SettingsLocalKey is the fiber Locals key the setting middleware stores the
// per-request settings copy under.
const SettingsLocalKey = "app_settings"

// SystemSettingsCacheKey is the Redis key holding the cached settings
// (written without TTL: it only changes when PUT /v1/admin/settings runs).
const SystemSettingsCacheKey = "chatbot:cache:system_settings"

// DefaultAppSettings mirrors the system_settings defaults (see the
// calibration notes in app/setting/setting.repository.go: threshold 50 sits
// on the pgvector cosine-similarity percent scale).
func DefaultAppSettings() AppSettings {
	return AppSettings{
		Threshold:      50,
		TimeoutSeconds: 5,
		PageSize:       10,
	}
}

func (s AppSettings) sanitized() AppSettings {
	defaults := DefaultAppSettings()
	if s.Threshold <= 0 || s.Threshold > 100 {
		s.Threshold = defaults.Threshold
	}
	if s.TimeoutSeconds <= 0 {
		s.TimeoutSeconds = defaults.TimeoutSeconds
	}
	if s.PageSize <= 0 {
		s.PageSize = defaults.PageSize
	}
	return s
}

// GetAppSettings returns the per-request settings copy set by the setting
// middleware, falling back to the defaults when the middleware did not run
// (e.g. unit tests).
func GetAppSettings(c *fiber.Ctx) AppSettings {
	if raw, ok := c.Locals(SettingsLocalKey).(AppSettings); ok {
		return raw.sanitized()
	}
	return DefaultAppSettings()
}

// LoadSystemSettingsCache reads the cached settings from Redis. ok=false on a
// miss, a Redis error, or invalid values — callers then fall back to the DB.
func LoadSystemSettingsCache(ctx context.Context, rdb *redis.Client) (AppSettings, bool) {
	if rdb == nil {
		return AppSettings{}, false
	}
	raw, err := rdb.Get(ctx, SystemSettingsCacheKey).Bytes()
	if err != nil || len(raw) == 0 {
		return AppSettings{}, false
	}
	settings := new(AppSettings)
	if err := json.Unmarshal(raw, settings); err != nil {
		return AppSettings{}, false
	}
	return settings.sanitized(), true
}

// StoreSystemSettingsCache writes the settings copy to Redis without TTL
// (DROID.md fix-list: cache hanya berubah ketika settings diubah lagi).
func StoreSystemSettingsCache(ctx context.Context, rdb *redis.Client, settings AppSettings) error {
	if rdb == nil {
		return nil
	}
	encoded, err := json.Marshal(settings.sanitized())
	if err != nil {
		return err
	}
	return rdb.Set(ctx, SystemSettingsCacheKey, encoded, 0).Err()
}
