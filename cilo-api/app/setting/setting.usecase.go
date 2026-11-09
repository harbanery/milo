package setting

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/app/audit"
	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
	"github.com/cilo-chatbot/cilo-api/middleware"
)

type SettingUseCase interface {
	List(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	PortalConfig(c *fiber.Ctx) error
}

type settingUseCase struct {
	DB     *gorm.DB
	Log    *logrus.Logger
	Config *viper.Viper
	Repo   SettingRepository
	Audit  audit.Recorder
}

func NewSettingUseCase(
	db *gorm.DB,
	log *logrus.Logger,
	config *viper.Viper,
	repo SettingRepository,
	auditRecorder audit.Recorder,
) SettingUseCase {
	return &settingUseCase{
		DB:     db,
		Log:    log,
		Config: config,
		Repo:   repo,
		Audit:  auditRecorder,
	}
}

// List handles GET /v1/admin/settings.
func (u *settingUseCase) List(c *fiber.Ctx) error {
	settings, err := u.Repo.FindAll()
	if err != nil {
		u.Log.Errorf("failed to list settings: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat pengaturan")
	}
	return helper.OK(c, "ok", settings)
}

// Update handles PUT /v1/admin/settings with per-key type validation.
func (u *settingUseCase) Update(c *fiber.Ctx) error {
	request := new(UpdateSettingsRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}

	claims := middleware.GetClaims(c)
	adminID := uuid.Nil
	if claims != nil {
		if parsed, err := uuid.Parse(claims.Sub); err == nil {
			adminID = parsed
		}
	}

	now := time.Now()
	type settingUpdate struct {
		Key       string
		Value     string
		UpdatedBy *uuid.UUID
	}
	updates := []settingUpdate{}
	updatedKeys := []string{}

	for _, item := range request.Settings {
		existing, err := u.Repo.FindByKey(item.Key)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "Pengaturan '"+item.Key+"' tidak dikenal")
		}

		value, ok := validateSettingValue(existing.ValueType, item.Value)
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, "Nilai untuk '"+item.Key+"' harus bertipe "+existing.ValueType)
		}

		update := settingUpdate{
			Key:   existing.Key,
			Value: value,
		}
		if adminID != uuid.Nil {
			update.UpdatedBy = &adminID
		}

		updates = append(updates, update)
		updatedKeys = append(updatedKeys, existing.Key)
	}

	err := u.DB.Transaction(func(tx *gorm.DB) error {
		for i := range updates {
			if err := tx.Model(&entity.Setting{}).
				Where("key = ?", updates[i].Key).
				Updates(map[string]any{
					"value":      updates[i].Value,
					"updated_by": updates[i].UpdatedBy,
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		u.Log.Errorf("failed to update settings: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan pengaturan")
	}

	u.Audit.Record(c, "settings", "update_settings", "", "success", map[string]any{"keys": updatedKeys})

	settings, err := u.Repo.FindAll()
	if err != nil {
		u.Log.Errorf("failed to reload settings: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat pengaturan")
	}
	return helper.OK(c, "Pengaturan berhasil diperbarui", settings)
}

// PortalConfig handles public GET /v1/portal/config.
func (u *settingUseCase) PortalConfig(c *fiber.Ctx) error {
	response := PortalConfigResponse{
		AppName:        "Cilo",
		AppDescription: "",
	}

	if setting, err := u.Repo.FindByKey("app_name"); err == nil && setting != nil {
		response.AppName = setting.Value
	}
	if setting, err := u.Repo.FindByKey("app_description"); err == nil && setting != nil {
		response.AppDescription = setting.Value
	}

	return helper.OK(c, "ok", response)
}

// validateSettingValue checks the raw JSON value against the declared type
// and returns the canonical string storage form.
func validateSettingValue(valueType string, value any) (string, bool) {
	switch valueType {
	case "number":
		switch v := value.(type) {
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64), true
		case string:
			if _, err := strconv.ParseFloat(v, 64); err == nil {
				return v, true
			}
		}
		return "", false
	case "boolean":
		switch v := value.(type) {
		case bool:
			return strconv.FormatBool(v), true
		case string:
			if v == "true" || v == "false" {
				return v, true
			}
		}
		return "", false
	default: // string
		switch v := value.(type) {
		case string:
			return v, true
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64), true
		case bool:
			return strconv.FormatBool(v), true
		case nil:
			return "", true
		}
		return "", false
	}
}
