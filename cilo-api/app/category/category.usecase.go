package category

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

type CategoryUseCase interface {
	List(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	GetByID(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
	PortalContacts(c *fiber.Ctx) error
}

type categoryUseCase struct {
	DB       *gorm.DB
	Log      *logrus.Logger
	Validate *validator.Validate
	Repo     CategoryRepository
	Audit    audit.Recorder
}

func NewCategoryUseCase(
	db *gorm.DB,
	log *logrus.Logger,
	validate *validator.Validate,
	repo CategoryRepository,
	auditRecorder audit.Recorder,
) CategoryUseCase {
	return &categoryUseCase{
		DB:       db,
		Log:      log,
		Validate: validate,
		Repo:     repo,
		Audit:    auditRecorder,
	}
}

// List handles GET /v1/admin/categories.
func (u *categoryUseCase) List(c *fiber.Ctx) error {
	page, pageSize := helper.GetPagination(c)

	categories, total, err := u.Repo.FindAll(CategoryFilter{Page: page, PageSize: pageSize})
	if err != nil {
		u.Log.Errorf("failed to list categories: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat kategori")
	}

	return helper.OKWithMeta(c, "ok", categories, helper.BuildMeta(page, pageSize, total))
}

// Create handles POST /v1/admin/categories.
func (u *categoryUseCase) Create(c *fiber.Ctx) error {
	request := new(CreateCategoryRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	if err := u.Validate.Struct(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, helper.ValidationError(err))
	}

	category := &entity.Category{
		Name:        strings.TrimSpace(request.Name),
		Description: strings.TrimSpace(request.Description),
		Phone:       strings.TrimSpace(request.Phone),
		Status:      "active",
	}
	if request.Status != "" {
		if request.Status != "active" && request.Status != "inactive" {
			return fiber.NewError(fiber.StatusBadRequest, "Status harus active atau inactive")
		}
		category.Status = request.Status
	}

	if err := u.Repo.Create(category); err != nil {
		u.Log.Errorf("failed to create category: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan kategori")
	}

	u.Audit.Record(c, "categories", "create_category", category.ID.String(), "success", map[string]any{"name": category.Name})

	return helper.Created(c, "Kategori berhasil dibuat", category)
}

// GetByID handles GET /v1/admin/categories/:id.
func (u *categoryUseCase) GetByID(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID kategori tidak valid")
	}

	category, err := u.Repo.FindByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Kategori tidak ditemukan")
	}

	return helper.OK(c, "ok", category)
}

// Update handles PUT /v1/admin/categories/:id.
func (u *categoryUseCase) Update(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID kategori tidak valid")
	}

	request := new(UpdateCategoryRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}

	category, err := u.Repo.FindByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Kategori tidak ditemukan")
	}

	if request.Name != nil {
		name := strings.TrimSpace(*request.Name)
		if name == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Nama kategori tidak boleh kosong")
		}
		category.Name = name
	}
	if request.Description != nil {
		category.Description = strings.TrimSpace(*request.Description)
	}
	if request.Phone != nil {
		category.Phone = strings.TrimSpace(*request.Phone)
	}
	if request.Status != nil {
		if *request.Status != "active" && *request.Status != "inactive" {
			return fiber.NewError(fiber.StatusBadRequest, "Status harus active atau inactive")
		}
		category.Status = *request.Status
	}

	if err := u.Repo.Save(category); err != nil {
		u.Log.Errorf("failed to update category %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan kategori")
	}

	u.Audit.Record(c, "categories", "update_category", category.ID.String(), "success", map[string]any{"name": category.Name})

	return helper.OK(c, "Kategori berhasil diperbarui", category)
}

// Delete handles DELETE /v1/admin/categories/:id. Categories referenced by
// documents (or default contact cards with FAQs) are protected with 409.
func (u *categoryUseCase) Delete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID kategori tidak valid")
	}

	category, err := u.Repo.FindByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Kategori tidak ditemukan")
	}

	documentCount, err := u.Repo.CountDocuments(id)
	if err != nil {
		u.Log.Errorf("failed to count documents for category %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memeriksa dokumen kategori")
	}
	if documentCount > 0 {
		return fiber.NewError(fiber.StatusConflict, "Kategori masih digunakan oleh dokumen dan tidak dapat dihapus")
	}

	faqCount, err := u.Repo.CountFaqs(id)
	if err != nil {
		u.Log.Errorf("failed to count faqs for category %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memeriksa FAQ kategori")
	}
	if faqCount > 0 {
		return fiber.NewError(fiber.StatusConflict, "Kategori masih digunakan oleh FAQ dan tidak dapat dihapus")
	}

	if err := u.Repo.Delete(id); err != nil {
		u.Log.Errorf("failed to delete category %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghapus kategori")
	}

	u.Audit.Record(c, "categories", "delete_category", id.String(), "success", map[string]any{"name": category.Name})

	return helper.OK(c, "Kategori berhasil dihapus", nil)
}

// PortalContacts handles public GET /v1/portal/contacts.
func (u *categoryUseCase) PortalContacts(c *fiber.Ctx) error {
	categories, err := u.Repo.ListActiveContacts()
	if err != nil {
		u.Log.Errorf("failed to list contact categories: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat kartu kontak")
	}

	contacts := make([]ContactCard, 0, len(categories))
	for _, category := range categories {
		contacts = append(contacts, ContactCard{
			ID:          category.ID,
			Name:        category.Name,
			Description: category.Description,
			Phone:       category.Phone,
		})
	}

	return helper.OK(c, "ok", contacts)
}
