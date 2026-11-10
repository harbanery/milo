package setting

import (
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

// List handles GET /v1/admin/settings (the single system_settings row).
func (u *settingUseCase) List(c *fiber.Ctx) error {
	setting, err := u.Repo.Get()
	if err != nil {
		u.Log.Errorf("failed to load system settings: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat pengaturan")
	}
	return helper.OK(c, "ok", SystemSettingsData{
		Threshold:      setting.Threshold,
		TimeoutSeconds: setting.TimeoutSeconds,
		PageSize:       setting.PageSize,
	})
}

// Update handles PUT /v1/admin/settings.
func (u *settingUseCase) Update(c *fiber.Ctx) error {
	request := new(UpdateSettingsRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}

	setting, err := u.Repo.Get()
	if err != nil {
		u.Log.Errorf("failed to load system settings: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat pengaturan")
	}

	if request.Threshold != nil {
		if *request.Threshold < 0 || *request.Threshold > 100 {
			return fiber.NewError(fiber.StatusBadRequest, "Threshold harus antara 0 dan 100")
		}
		setting.Threshold = *request.Threshold
	}
	if request.TimeoutSeconds != nil {
		if *request.TimeoutSeconds < 1 || *request.TimeoutSeconds > 300 {
			return fiber.NewError(fiber.StatusBadRequest, "Timeout harus antara 1 dan 300 detik")
		}
		setting.TimeoutSeconds = *request.TimeoutSeconds
	}
	if request.PageSize != nil {
		if *request.PageSize < 1 || *request.PageSize > 100 {
			return fiber.NewError(fiber.StatusBadRequest, "Page size harus antara 1 dan 100")
		}
		setting.PageSize = *request.PageSize
	}

	setting.UpdatedAt = time.Now()
	if claims := middleware.GetClaims(c); claims != nil {
		if parsed, err := uuid.Parse(claims.Sub); err == nil {
			setting.UpdatedBy = &parsed
		}
	}

	if err := u.Repo.Save(setting); err != nil {
		u.Log.Errorf("failed to update system settings: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan pengaturan")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "update_settings", "", entity.AuditResultSuccess, map[string]any{
		"threshold":       setting.Threshold,
		"timeout_seconds": setting.TimeoutSeconds,
		"page_size":       setting.PageSize,
	})

	return helper.OK(c, "Pengaturan berhasil diperbarui", SystemSettingsData{
		Threshold:      setting.Threshold,
		TimeoutSeconds: setting.TimeoutSeconds,
		PageSize:       setting.PageSize,
	})
}

// PortalConfig handles public GET /v1/portal/config.
func (u *settingUseCase) PortalConfig(c *fiber.Ctx) error {
	return helper.OK(c, "ok", PortalConfigResponse{
		AppName:        "Cilo",
		AppDescription: "Asisten HR berbasis AI untuk membantu pertanyaan karyawan.",
	})
}
