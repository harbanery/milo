package quickchat

import (
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/app/audit"
	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

type QuickChatUseCase interface {
	List(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
	PortalList(c *fiber.Ctx) error
}

type quickChatUseCase struct {
	DB       *gorm.DB
	Log      *logrus.Logger
	Validate *validator.Validate
	Repo     QuickChatRepository
	Audit    audit.Recorder
}

func NewQuickChatUseCase(
	db *gorm.DB,
	log *logrus.Logger,
	validate *validator.Validate,
	repo QuickChatRepository,
	auditRecorder audit.Recorder,
) QuickChatUseCase {
	return &quickChatUseCase{
		DB:       db,
		Log:      log,
		Validate: validate,
		Repo:     repo,
		Audit:    auditRecorder,
	}
}

// List handles GET /v1/admin/quick-chats.
func (u *quickChatUseCase) List(c *fiber.Ctx) error {
	quickChats, err := u.Repo.FindAll()
	if err != nil {
		u.Log.Errorf("failed to list quick chats: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat chat cepat")
	}
	return helper.OK(c, "ok", quickChats)
}

// Create handles POST /v1/admin/quick-chats.
func (u *quickChatUseCase) Create(c *fiber.Ctx) error {
	request := new(CreateQuickChatRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	if err := u.Validate.Struct(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, helper.ValidationError(err))
	}

	quickChat := &entity.QuickChat{
		Label:     strings.TrimSpace(request.Label),
		Prompt:    strings.TrimSpace(request.Prompt),
		SortOrder: request.SortOrder,
		Status:    "active",
	}
	if request.Status != "" {
		if request.Status != "active" && request.Status != "inactive" {
			return fiber.NewError(fiber.StatusBadRequest, "Status harus active atau inactive")
		}
		quickChat.Status = request.Status
	}

	if err := u.Repo.Create(quickChat); err != nil {
		u.Log.Errorf("failed to create quick chat: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan chat cepat")
	}

	u.Audit.Record(c, "quick_chats", "create_quick_chat", quickChat.ID.String(), "success", map[string]any{"label": quickChat.Label})

	return helper.Created(c, "Chat cepat berhasil dibuat", quickChat)
}

// Update handles PUT /v1/admin/quick-chats/:id.
func (u *quickChatUseCase) Update(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID chat cepat tidak valid")
	}

	request := new(UpdateQuickChatRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}

	quickChat, err := u.Repo.FindByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Chat cepat tidak ditemukan")
	}

	if request.Label != nil {
		label := strings.TrimSpace(*request.Label)
		if label == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Label tidak boleh kosong")
		}
		quickChat.Label = label
	}
	if request.Prompt != nil {
		prompt := strings.TrimSpace(*request.Prompt)
		if prompt == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Prompt tidak boleh kosong")
		}
		quickChat.Prompt = prompt
	}
	if request.SortOrder != nil {
		quickChat.SortOrder = *request.SortOrder
	}
	if request.Status != nil {
		if *request.Status != "active" && *request.Status != "inactive" {
			return fiber.NewError(fiber.StatusBadRequest, "Status harus active atau inactive")
		}
		quickChat.Status = *request.Status
	}

	if err := u.Repo.Save(quickChat); err != nil {
		u.Log.Errorf("failed to update quick chat %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan chat cepat")
	}

	u.Audit.Record(c, "quick_chats", "update_quick_chat", quickChat.ID.String(), "success", map[string]any{"label": quickChat.Label})

	return helper.OK(c, "Chat cepat berhasil diperbarui", quickChat)
}

// Delete handles DELETE /v1/admin/quick-chats/:id.
func (u *quickChatUseCase) Delete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID chat cepat tidak valid")
	}

	quickChat, err := u.Repo.FindByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Chat cepat tidak ditemukan")
	}

	if err := u.Repo.Delete(id); err != nil {
		u.Log.Errorf("failed to delete quick chat %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghapus chat cepat")
	}

	u.Audit.Record(c, "quick_chats", "delete_quick_chat", id.String(), "success", map[string]any{"label": quickChat.Label})

	return helper.OK(c, "Chat cepat berhasil dihapus", nil)
}

// PortalList handles public GET /v1/portal/quick-chats.
func (u *quickChatUseCase) PortalList(c *fiber.Ctx) error {
	quickChats, err := u.Repo.ListActive()
	if err != nil {
		u.Log.Errorf("failed to list active quick chats: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat chat cepat")
	}
	return helper.OK(c, "ok", quickChats)
}
