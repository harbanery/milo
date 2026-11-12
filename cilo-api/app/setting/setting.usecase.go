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
	sessionID := helper.GenerateSessionID()
	module := "LIST SETTING"

	u.Log.WithFields(helper.LogFields(sessionID, module, "request", nil)).Info("")

	setting, err := u.Repo.Get()
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat pengaturan")
	}

	data := SystemSettingsData{
		Threshold:      setting.Threshold,
		TimeoutSeconds: setting.TimeoutSeconds,
		PageSize:       setting.PageSize,
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "response", data)).Info("")
	return helper.OK(c, "ok", data)
}

// Update handles PUT /v1/admin/settings.
func (u *settingUseCase) Update(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "UPDATE SETTING"

	request := new(UpdateSettingsRequest)
	if err := c.BodyParser(request); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", request)).Info("")

	setting, err := u.Repo.Get()
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat pengaturan")
	}

	if request.Threshold != nil {
		if *request.Threshold < 0 || *request.Threshold > 100 {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Threshold harus antara 0 dan 100"))).Warn("")
			return fiber.NewError(fiber.StatusBadRequest, "Threshold harus antara 0 dan 100")
		}
		setting.Threshold = *request.Threshold
	}
	if request.TimeoutSeconds != nil {
		if *request.TimeoutSeconds < 1 || *request.TimeoutSeconds > 300 {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Timeout harus antara 1 dan 300 detik"))).Warn("")
			return fiber.NewError(fiber.StatusBadRequest, "Timeout harus antara 1 dan 300 detik")
		}
		setting.TimeoutSeconds = *request.TimeoutSeconds
	}
	if request.PageSize != nil {
		if *request.PageSize < 1 || *request.PageSize > 100 {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Page size harus antara 1 dan 100"))).Warn("")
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
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan pengaturan")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "update_settings", "", entity.AuditResultSuccess, map[string]any{
		"threshold":       setting.Threshold,
		"timeout_seconds": setting.TimeoutSeconds,
		"page_size":       setting.PageSize,
	})

	data := SystemSettingsData{
		Threshold:      setting.Threshold,
		TimeoutSeconds: setting.TimeoutSeconds,
		PageSize:       setting.PageSize,
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "response", data)).Info("")
	return helper.OK(c, "Pengaturan berhasil diperbarui", data)
}

// PortalConfig handles public GET /v1/portal/config.
func (u *settingUseCase) PortalConfig(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "PORTAL CONFIG"

	u.Log.WithFields(helper.LogFields(sessionID, module, "request", nil)).Info("")

	data := PortalConfigResponse{
		AppName:        "Cilo",
		AppDescription: "Asisten HR berbasis AI untuk membantu pertanyaan karyawan.",
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "response", data)).Info("")
	return helper.OK(c, "ok", data)
}
