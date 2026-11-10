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

	shortcut, err := u.normalizeShortcut(request.Shortcut, uuid.Nil, true)
	if err != nil {
		return err
	}
	categoryID, err := u.resolveCategory(request.CategoryID)
	if err != nil {
		return err
	}
	status, err := normalizeQuickChatStatus(request.Status)
	if err != nil {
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
		u.Log.Errorf("failed to create quick chat: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan chat cepat")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "create_quick_chat", quickChat.ID.String(), entity.AuditResultSuccess, map[string]any{"title": quickChat.Title})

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

	if request.Title != nil {
		title := strings.TrimSpace(*request.Title)
		if title == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Judul tidak boleh kosong")
		}
		quickChat.Title = title
	}
	if request.Message != nil {
		message := strings.TrimSpace(*request.Message)
		if message == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Pesan tidak boleh kosong")
		}
		quickChat.Message = message
	}
	if request.Shortcut != nil {
		shortcut, err := u.normalizeShortcut(*request.Shortcut, quickChat.ID, false)
		if err != nil {
			return err
		}
		quickChat.Shortcut = shortcut
	}
	if request.CategoryID != nil {
		categoryID, err := u.resolveCategory(*request.CategoryID)
		if err != nil {
			return err
		}
		quickChat.CategoryID = categoryID
	}
	if request.Status != nil {
		status, err := normalizeQuickChatStatus(*request.Status)
		if err != nil {
			return err
		}
		quickChat.Status = status
	}

	if err := u.Repo.Save(quickChat); err != nil {
		u.Log.Errorf("failed to update quick chat %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan chat cepat")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "update_quick_chat", quickChat.ID.String(), entity.AuditResultSuccess, map[string]any{"title": quickChat.Title})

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

	u.Audit.Record(c, entity.AuditModuleSettings, "delete_quick_chat", id.String(), entity.AuditResultSuccess, map[string]any{"title": quickChat.Title})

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

// ListCategories handles GET /v1/admin/quick-chat-categories.
func (u *quickChatUseCase) ListCategories(c *fiber.Ctx) error {
	categories, err := u.Repo.FindAllCategories()
	if err != nil {
		u.Log.Errorf("failed to list quick chat categories: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat kategori chat cepat")
	}
	return helper.OK(c, "ok", categories)
}

// CreateCategory handles POST /v1/admin/quick-chat-categories.
func (u *quickChatUseCase) CreateCategory(c *fiber.Ctx) error {
	request := new(CreateQuickChatCategoryRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	if err := u.Validate.Struct(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, helper.ValidationError(err))
	}

	name := strings.TrimSpace(request.Name)
	taken, err := u.Repo.CategoryNameTaken(name, uuid.Nil)
	if err != nil {
		u.Log.Errorf("failed to check quick chat category name: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memvalidasi kategori")
	}
	if taken {
		return fiber.NewError(fiber.StatusConflict, "Nama kategori sudah digunakan")
	}

	category := &entity.QuickChatCategory{Name: name, SortOrder: request.SortOrder}
	if err := u.Repo.CreateCategory(category); err != nil {
		u.Log.Errorf("failed to create quick chat category: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan kategori")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "create_quick_chat_category", category.ID.String(), entity.AuditResultSuccess, map[string]any{"name": category.Name})

	return helper.Created(c, "Kategori chat cepat berhasil dibuat", category)
}

// UpdateCategory handles PUT /v1/admin/quick-chat-categories/:id.
func (u *quickChatUseCase) UpdateCategory(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID kategori tidak valid")
	}

	request := new(UpdateQuickChatCategoryRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}

	category, err := u.Repo.FindCategoryByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Kategori tidak ditemukan")
	}

	if request.Name != nil {
		name := strings.TrimSpace(*request.Name)
		if name == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Nama kategori tidak boleh kosong")
		}
		taken, err := u.Repo.CategoryNameTaken(name, category.ID)
		if err != nil {
			u.Log.Errorf("failed to check quick chat category name: %v", err)
			return fiber.NewError(fiber.StatusInternalServerError, "Gagal memvalidasi kategori")
		}
		if taken {
			return fiber.NewError(fiber.StatusConflict, "Nama kategori sudah digunakan")
		}
		category.Name = name
	}
	if request.SortOrder != nil {
		category.SortOrder = *request.SortOrder
	}

	if err := u.Repo.SaveCategory(category); err != nil {
		u.Log.Errorf("failed to update quick chat category %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan kategori")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "update_quick_chat_category", category.ID.String(), entity.AuditResultSuccess, map[string]any{"name": category.Name})

	return helper.OK(c, "Kategori chat cepat berhasil diperbarui", category)
}

// DeleteCategory handles DELETE /v1/admin/quick-chat-categories/:id.
func (u *quickChatUseCase) DeleteCategory(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID kategori tidak valid")
	}

	category, err := u.Repo.FindCategoryByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Kategori tidak ditemukan")
	}

	var count int64
	if err := u.DB.Model(&entity.QuickChat{}).Where("category_id = ?", id).Count(&count).Error; err != nil {
		u.Log.Errorf("failed to count quick chats for category %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memeriksa chat cepat")
	}
	if count > 0 {
		return fiber.NewError(fiber.StatusConflict, "Kategori masih digunakan oleh chat cepat dan tidak dapat dihapus")
	}

	if err := u.Repo.DeleteCategory(id); err != nil {
		u.Log.Errorf("failed to delete quick chat category %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghapus kategori")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "delete_quick_chat_category", id.String(), entity.AuditResultSuccess, map[string]any{"name": category.Name})

	return helper.OK(c, "Kategori chat cepat berhasil dihapus", nil)
}

// normalizeShortcut validates the optional instant-reply command (DROID.md
// flowchart step A.2): it must start with "/", have no spaces, be at most 40
// chars, and be unique when non-empty. When `required` is false an empty
// shortcut is allowed (clears the instant reply).
func (u *quickChatUseCase) normalizeShortcut(shortcut string, excludeID uuid.UUID, required bool) (string, error) {
	shortcut = strings.ToLower(strings.TrimSpace(shortcut))

	if shortcut == "" {
		if required {
			return "", fiber.NewError(fiber.StatusBadRequest, "Pintasan wajib diisi")
		}
		return "", nil
	}

	if !strings.HasPrefix(shortcut, "/") || len(shortcut) > 40 || strings.ContainsAny(shortcut, " \t\n") {
		return "", fiber.NewError(fiber.StatusBadRequest, "Pintasan harus diawali \"/\", tanpa spasi, maksimal 40 karakter")
	}

	taken, err := u.Repo.ShortcutTaken(shortcut, excludeID)
	if err != nil {
		u.Log.Errorf("failed to check shortcut uniqueness: %v", err)
		return "", fiber.NewError(fiber.StatusInternalServerError, "Gagal memvalidasi pintasan")
	}
	if taken {
		return "", fiber.NewError(fiber.StatusConflict, "Pintasan sudah dipakai chat cepat lain")
	}

	return shortcut, nil
}

// resolveCategory validates an optional quick_chat_categories id.
func (u *quickChatUseCase) resolveCategory(raw string) (*uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "category_id tidak valid")
	}
	if _, err := u.Repo.FindCategoryByID(id); err != nil {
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
