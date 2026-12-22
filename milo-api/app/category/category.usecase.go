package category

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
	sessionID := helper.GenerateSessionID()
	module := "LIST CATEGORY"

	page, pageSize := helper.GetPagination(c)
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{
		"page":      page,
		"page_size": pageSize,
	})).Info("")

	categories, total, err := u.Repo.FindAll(CategoryFilter{Page: page, PageSize: pageSize})
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat kategori")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{
		"total": total,
		"items": len(categories),
	})).Info("")
	return helper.OKWithMeta(c, "ok", categories, helper.BuildMeta(page, pageSize, total))
}

// Create handles POST /v1/admin/categories.
func (u *categoryUseCase) Create(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "CREATE CATEGORY"

	request := new(CreateCategoryRequest)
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
	if taken, err := u.Repo.ExistsByName(strings.ToLower(name), 0); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memvalidasi kategori")
	} else if taken {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusConflict, "Nama kategori sudah digunakan"))).Error("")
		return fiber.NewError(fiber.StatusConflict, "Nama kategori sudah digunakan")
	}

	code := strings.TrimSpace(request.Code)
	if code == "" {
		generated, err := u.Repo.NextCode()
		if err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
			return fiber.NewError(fiber.StatusInternalServerError, "Gagal membuat kode kategori")
		}
		code = generated
	}
	if taken, err := u.Repo.ExistsByCode(strings.ToLower(code), 0); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memvalidasi kategori")
	} else if taken {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusConflict, "Kode kategori sudah digunakan"))).Error("")
		return fiber.NewError(fiber.StatusConflict, "Kode kategori sudah digunakan")
	}

	status, err := normalizeStatus(request.Status)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Status harus AKTIF atau NONAKTIF"))).Error("")
		return err
	}

	category := &entity.Category{
		Code:         code,
		Name:         name,
		ContactName:  strings.TrimSpace(request.ContactName),
		Phone:        strings.TrimSpace(request.Phone),
		ServiceHours: strings.TrimSpace(request.ServiceHours),
		Description:  strings.TrimSpace(request.Description),
		Status:       status,
		Color:        strings.TrimSpace(request.Color),
		Icon:         strings.TrimSpace(request.Icon),
		IsDefault:    request.IsDefault,
	}

	if err := u.Repo.Create(category); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan kategori")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "create_category", strconv.FormatInt(category.ID, 10), entity.AuditResultSuccess, map[string]any{"name": category.Name})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", category)).Info("")
	return helper.Created(c, "Kategori berhasil dibuat", category)
}

// GetByID handles GET /v1/admin/categories/:id.
func (u *categoryUseCase) GetByID(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "GET CATEGORY"

	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID kategori tidak valid"))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "ID kategori tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id})).Info("")

	category, err := u.Repo.FindByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Error("")
		return fiber.NewError(fiber.StatusNotFound, "Kategori tidak ditemukan")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", category)).Info("")
	return helper.OK(c, "ok", category)
}

// Update handles PUT /v1/admin/categories/:id.
func (u *categoryUseCase) Update(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "UPDATE CATEGORY"

	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID kategori tidak valid"))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "ID kategori tidak valid")
	}

	request := new(UpdateCategoryRequest)
	if err := c.BodyParser(request); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id, "body": request})).Info("")

	category, err := u.Repo.FindByID(id)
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
		if taken, err := u.Repo.ExistsByName(strings.ToLower(name), category.ID); err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
			return fiber.NewError(fiber.StatusInternalServerError, "Gagal memvalidasi kategori")
		} else if taken {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusConflict, "Nama kategori sudah digunakan"))).Error("")
			return fiber.NewError(fiber.StatusConflict, "Nama kategori sudah digunakan")
		}
		category.Name = name
	}
	if request.Code != nil {
		code := strings.TrimSpace(*request.Code)
		if code != "" {
			if taken, err := u.Repo.ExistsByCode(strings.ToLower(code), category.ID); err != nil {
				u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
				return fiber.NewError(fiber.StatusInternalServerError, "Gagal memvalidasi kategori")
			} else if taken {
				u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusConflict, "Kode kategori sudah digunakan"))).Error("")
				return fiber.NewError(fiber.StatusConflict, "Kode kategori sudah digunakan")
			}
		}
		category.Code = code
	}
	if request.ContactName != nil {
		category.ContactName = strings.TrimSpace(*request.ContactName)
	}
	if request.Phone != nil {
		category.Phone = strings.TrimSpace(*request.Phone)
	}
	if request.ServiceHours != nil {
		category.ServiceHours = strings.TrimSpace(*request.ServiceHours)
	}
	if request.Description != nil {
		category.Description = strings.TrimSpace(*request.Description)
	}
	if request.Color != nil {
		category.Color = strings.TrimSpace(*request.Color)
	}
	if request.Icon != nil {
		category.Icon = strings.TrimSpace(*request.Icon)
	}
	if request.IsDefault != nil {
		category.IsDefault = *request.IsDefault
	}
	if request.Status != nil {
		status, err := normalizeStatus(*request.Status)
		if err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Status harus AKTIF atau NONAKTIF"))).Error("")
			return err
		}
		category.Status = status
	}

	if err := u.Repo.Save(category); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan kategori")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "update_category", strconv.FormatInt(category.ID, 10), entity.AuditResultSuccess, map[string]any{"name": category.Name})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", category)).Info("")
	return helper.OK(c, "Kategori berhasil diperbarui", category)
}

// Delete handles DELETE /v1/admin/categories/:id. Categories referenced by
// documents or FAQs are protected with 409.
func (u *categoryUseCase) Delete(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "DELETE CATEGORY"

	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID kategori tidak valid"))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "ID kategori tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id})).Info("")

	category, err := u.Repo.FindByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Error("")
		return fiber.NewError(fiber.StatusNotFound, "Kategori tidak ditemukan")
	}

	documentCount, err := u.Repo.CountDocuments(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memeriksa dokumen kategori")
	}
	if documentCount > 0 {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusConflict, "Kategori masih digunakan oleh dokumen"))).Error("")
		return fiber.NewError(fiber.StatusConflict, "Kategori masih digunakan oleh dokumen dan tidak dapat dihapus")
	}

	faqCount, err := u.Repo.CountFaqs(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memeriksa FAQ kategori")
	}
	if faqCount > 0 {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusConflict, "Kategori masih digunakan oleh FAQ"))).Error("")
		return fiber.NewError(fiber.StatusConflict, "Kategori masih digunakan oleh FAQ dan tidak dapat dihapus")
	}

	if err := u.Repo.Delete(id); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghapus kategori")
	}

	u.Audit.Record(c, entity.AuditModuleSettings, "delete_category", strconv.FormatInt(id, 10), entity.AuditResultSuccess, map[string]any{"name": category.Name})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"id": id})).Info("")
	return helper.OK(c, "Kategori berhasil dihapus", nil)
}

// PortalContacts handles public GET /v1/portal/contacts.
func (u *categoryUseCase) PortalContacts(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "PORTAL CONTACTS"

	u.Log.WithFields(helper.LogFields(sessionID, module, "request", nil)).Info("")

	categories, err := u.Repo.ListActiveContacts()
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat kartu kontak")
	}

	contacts := make([]ContactCard, 0, len(categories))
	for _, category := range categories {
		contacts = append(contacts, ContactCard{
			ID:           category.ID,
			Code:         category.Code,
			Name:         category.Name,
			ContactName:  category.ContactName,
			Description:  category.Description,
			Phone:        category.Phone,
			ServiceHours: category.ServiceHours,
			Color:        category.Color,
			Icon:         category.Icon,
			IsDefault:    category.IsDefault,
		})
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"items": len(contacts)})).Info("")
	return helper.OK(c, "ok", contacts)
}

// normalizeStatus validates the categories.status enum (AKTIF | NONAKTIF).
func normalizeStatus(status string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "", entity.CategoryActive, "ACTIVE":
		return entity.CategoryActive, nil
	case entity.CategoryInactive, "INACTIVE":
		return entity.CategoryInactive, nil
	default:
		return "", fiber.NewError(fiber.StatusBadRequest, "Status harus AKTIF atau NONAKTIF")
	}
}
