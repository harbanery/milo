package quickchat

import (
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/milo-chatbot/milo-api/app/audit"
	"github.com/milo-chatbot/milo-api/entity"
	"github.com/milo-chatbot/milo-api/helper"
)

type QuickChatUseCase interface {
	List(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
	PortalList(c *fiber.Ctx) error

	ListCategories(c *fiber.Ctx) error
	CreateCategory(c *fiber.Ctx) error
	UpdateCategory(c *fiber.Ctx) error
	DeleteCategory(c *fiber.Ctx) error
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
	sessionID := helper.GenerateSessionID()
	module := "LIST QUICK CHATS"

	u.Log.WithFields(helper.LogFields(sessionID, module, "request", nil)).Info("")

	quickChats, err := u.Repo.FindAll()
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat chat cepat")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"items": len(quickChats)})).Info("")
	return helper.OK(c, "ok", quickChats)
}

// Create handles POST /v1/admin/quick-chats.
func (u *quickChatUseCase) Create(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "CREATE QUICK CHAT"

	request := new(CreateQuickChatRequest)
	if err := c.BodyParser(request); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	if err := u.Validate.Struct(request); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, helper.ValidationError(err))
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", request)).Info("")

	shortcut, err := u.normalizeShortcut(sessionID, module, request.Shortcut, 0, true)
	if err != nil {
		return err
	}
	categoryID, err := u.resolveCategory(sessionID, module, request.CategoryID)
	if err != nil {
		return err
	}
	status, err := normalizeQuickChatStatus(request.Status)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Status harus AKTIF atau NONAKTIF"))).Error("")
		return err
	}

	quickChat := &entity.QuickChat{
		CategoryID: categoryID,
		Shortcut:   shortcut,
		Title:      strings.TrimSpace(request.Title),
		Message:    strings.TrimSpace(request.Message),
		Status:     status,
	}

	if err := u.Repo.Create(quickChat); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan chat cepat")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "create_quick_chat", strconv.FormatInt(quickChat.ID, 10), entity.AuditResultSuccess, map[string]any{"title": quickChat.Title})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", quickChat)).Info("")
	return helper.Created(c, "Chat cepat berhasil dibuat", quickChat)
}

// Update handles PUT /v1/admin/quick-chats/:id.
func (u *quickChatUseCase) Update(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "UPDATE QUICK CHAT"

	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID chat cepat tidak valid"))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "ID chat cepat tidak valid")
	}

	request := new(UpdateQuickChatRequest)
	if err := c.BodyParser(request); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id, "body": request})).Info("")

	quickChat, err := u.Repo.FindByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Error("")
		return fiber.NewError(fiber.StatusNotFound, "Chat cepat tidak ditemukan")
	}

	if request.Title != nil {
		title := strings.TrimSpace(*request.Title)
		if title == "" {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Judul tidak boleh kosong"))).Error("")
			return fiber.NewError(fiber.StatusBadRequest, "Judul tidak boleh kosong")
		}
		quickChat.Title = title
	}
	if request.Message != nil {
		message := strings.TrimSpace(*request.Message)
		if message == "" {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Pesan tidak boleh kosong"))).Error("")
			return fiber.NewError(fiber.StatusBadRequest, "Pesan tidak boleh kosong")
		}
		quickChat.Message = message
	}
	if request.Shortcut != nil {
		shortcut, err := u.normalizeShortcut(sessionID, module, *request.Shortcut, quickChat.ID, false)
		if err != nil {
			return err
		}
		quickChat.Shortcut = shortcut
	}
	if request.CategoryID != nil {
		categoryID, err := u.resolveCategory(sessionID, module, *request.CategoryID)
		if err != nil {
			return err
		}
		quickChat.CategoryID = categoryID
	}
	if request.Status != nil {
		status, err := normalizeQuickChatStatus(*request.Status)
		if err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Status harus AKTIF atau NONAKTIF"))).Error("")
			return err
		}
		quickChat.Status = status
	}

	if err := u.Repo.Save(quickChat); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan chat cepat")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "update_quick_chat", strconv.FormatInt(quickChat.ID, 10), entity.AuditResultSuccess, map[string]any{"title": quickChat.Title})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", quickChat)).Info("")
	return helper.OK(c, "Chat cepat berhasil diperbarui", quickChat)
}

// Delete handles DELETE /v1/admin/quick-chats/:id.
func (u *quickChatUseCase) Delete(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "DELETE QUICK CHAT"

	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID chat cepat tidak valid"))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "ID chat cepat tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id})).Info("")

	quickChat, err := u.Repo.FindByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Error("")
		return fiber.NewError(fiber.StatusNotFound, "Chat cepat tidak ditemukan")
	}

	if err := u.Repo.Delete(id); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghapus chat cepat")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "delete_quick_chat", strconv.FormatInt(id, 10), entity.AuditResultSuccess, map[string]any{"title": quickChat.Title})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"id": id})).Info("")
	return helper.OK(c, "Chat cepat berhasil dihapus", nil)
}

// PortalList handles public GET /v1/portal/quick-chats.
func (u *quickChatUseCase) PortalList(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "PORTAL QUICK CHATS"

	u.Log.WithFields(helper.LogFields(sessionID, module, "request", nil)).Info("")

	quickChats, err := u.Repo.ListActive()
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat chat cepat")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"items": len(quickChats)})).Info("")
	return helper.OK(c, "ok", quickChats)
}

// ListCategories handles GET /v1/admin/quick-chat-categories.
func (u *quickChatUseCase) ListCategories(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "LIST QUICK CHAT CATEGORIES"

	u.Log.WithFields(helper.LogFields(sessionID, module, "request", nil)).Info("")

	categories, err := u.Repo.FindAllCategories()
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat kategori chat cepat")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"items": len(categories)})).Info("")
	return helper.OK(c, "ok", categories)
}

// CreateCategory handles POST /v1/admin/quick-chat-categories.
func (u *quickChatUseCase) CreateCategory(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "CREATE QUICK CHAT CATEGORY"

	request := new(CreateQuickChatCategoryRequest)
	if err := c.BodyParser(request); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	if err := u.Validate.Struct(request); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, helper.ValidationError(err))
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", request)).Info("")

	name := strings.TrimSpace(request.Name)
	taken, err := u.Repo.CategoryNameTaken(name, 0)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memvalidasi kategori")
	}
	if taken {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusConflict, "Nama kategori sudah digunakan"))).Error("")
		return fiber.NewError(fiber.StatusConflict, "Nama kategori sudah digunakan")
	}

	category := &entity.QuickChatCategory{Name: name, SortOrder: request.SortOrder}
	if err := u.Repo.CreateCategory(category); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan kategori")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "create_quick_chat_category", strconv.FormatInt(category.ID, 10), entity.AuditResultSuccess, map[string]any{"name": category.Name})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", category)).Info("")
	return helper.Created(c, "Kategori chat cepat berhasil dibuat", category)
}

// UpdateCategory handles PUT /v1/admin/quick-chat-categories/:id.
func (u *quickChatUseCase) UpdateCategory(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "UPDATE QUICK CHAT CATEGORY"

	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID kategori tidak valid"))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "ID kategori tidak valid")
	}

	request := new(UpdateQuickChatCategoryRequest)
	if err := c.BodyParser(request); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id, "body": request})).Info("")

	category, err := u.Repo.FindCategoryByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Error("")
		return fiber.NewError(fiber.StatusNotFound, "Kategori tidak ditemukan")
	}

	if request.Name != nil {
		name := strings.TrimSpace(*request.Name)
		if name == "" {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Nama kategori tidak boleh kosong"))).Error("")
			return fiber.NewError(fiber.StatusBadRequest, "Nama kategori tidak boleh kosong")
		}
		taken, err := u.Repo.CategoryNameTaken(name, category.ID)
		if err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
			return fiber.NewError(fiber.StatusInternalServerError, "Gagal memvalidasi kategori")
		}
		if taken {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusConflict, "Nama kategori sudah digunakan"))).Error("")
			return fiber.NewError(fiber.StatusConflict, "Nama kategori sudah digunakan")
		}
		category.Name = name
	}
	if request.SortOrder != nil {
		category.SortOrder = *request.SortOrder
	}

	if err := u.Repo.SaveCategory(category); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan kategori")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "update_quick_chat_category", strconv.FormatInt(category.ID, 10), entity.AuditResultSuccess, map[string]any{"name": category.Name})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", category)).Info("")
	return helper.OK(c, "Kategori chat cepat berhasil diperbarui", category)
}

// DeleteCategory handles DELETE /v1/admin/quick-chat-categories/:id.
func (u *quickChatUseCase) DeleteCategory(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "DELETE QUICK CHAT CATEGORY"

	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID kategori tidak valid"))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "ID kategori tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id})).Info("")

	category, err := u.Repo.FindCategoryByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Error("")
		return fiber.NewError(fiber.StatusNotFound, "Kategori tidak ditemukan")
	}

	var count int64
	if err := u.DB.Model(&entity.QuickChat{}).Where("category_id = ?", id).Count(&count).Error; err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memeriksa chat cepat")
	}
	if count > 0 {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusConflict, "Kategori masih digunakan oleh chat cepat"))).Error("")
		return fiber.NewError(fiber.StatusConflict, "Kategori masih digunakan oleh chat cepat dan tidak dapat dihapus")
	}

	if err := u.Repo.DeleteCategory(id); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghapus kategori")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "delete_quick_chat_category", strconv.FormatInt(id, 10), entity.AuditResultSuccess, map[string]any{"name": category.Name})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"id": id})).Info("")
	return helper.OK(c, "Kategori chat cepat berhasil dihapus", nil)
}

// normalizeShortcut validates the optional instant-reply command (DROID.md
// flowchart step A.2): it must start with "/", have no spaces, be at most 40
// chars, and be unique when non-empty. When `required` is false an empty
// shortcut is allowed (clears the instant reply).
func (u *quickChatUseCase) normalizeShortcut(sessionID string, module string, shortcut string, excludeID int64, required bool) (string, error) {
	shortcut = strings.ToLower(strings.TrimSpace(shortcut))

	if shortcut == "" {
		if required {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Pintasan wajib diisi"))).Error("")
			return "", fiber.NewError(fiber.StatusBadRequest, "Pintasan wajib diisi")
		}
		return "", nil
	}

	if !strings.HasPrefix(shortcut, "/") || len(shortcut) > 40 || strings.ContainsAny(shortcut, " \t\n") {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Format pintasan tidak valid"))).Error("")
		return "", fiber.NewError(fiber.StatusBadRequest, "Pintasan harus diawali \"/\", tanpa spasi, maksimal 40 karakter")
	}

	taken, err := u.Repo.ShortcutTaken(shortcut, excludeID)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return "", fiber.NewError(fiber.StatusInternalServerError, "Gagal memvalidasi pintasan")
	}
	if taken {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusConflict, "Pintasan sudah dipakai chat cepat lain"))).Error("")
		return "", fiber.NewError(fiber.StatusConflict, "Pintasan sudah dipakai chat cepat lain")
	}

	return shortcut, nil
}

// resolveCategory validates an optional quick_chat_categories id.
func (u *quickChatUseCase) resolveCategory(sessionID string, module string, raw string) (*int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "category_id tidak valid"))).Error("")
		return nil, fiber.NewError(fiber.StatusBadRequest, "category_id tidak valid")
	}
	if _, err := u.Repo.FindCategoryByID(id); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Kategori tidak ditemukan"))).Error("")
		return nil, fiber.NewError(fiber.StatusBadRequest, "Kategori tidak ditemukan")
	}
	return &id, nil
}

// normalizeQuickChatStatus validates the quick_chats.status enum.
func normalizeQuickChatStatus(status string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "", entity.QuickChatActive, "ACTIVE":
		return entity.QuickChatActive, nil
	case entity.QuickChatInactive, "INACTIVE":
		return entity.QuickChatInactive, nil
	default:
		return "", fiber.NewError(fiber.StatusBadRequest, "Status harus AKTIF atau NONAKTIF")
	}
}
