package faq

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
	"github.com/cilo-chatbot/cilo-api/middleware"
)

type FaqUseCase interface {
	List(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	GetByID(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
}

type faqUseCase struct {
	DB       *gorm.DB
	Log      *logrus.Logger
	Validate *validator.Validate
	Repo     FaqRepository
	Audit    audit.Recorder
}

func NewFaqUseCase(
	db *gorm.DB,
	log *logrus.Logger,
	validate *validator.Validate,
	repo FaqRepository,
	auditRecorder audit.Recorder,
) FaqUseCase {
	return &faqUseCase{
		DB:       db,
		Log:      log,
		Validate: validate,
		Repo:     repo,
		Audit:    auditRecorder,
	}
}

// List handles GET /v1/admin/faqs.
func (u *faqUseCase) List(c *fiber.Ctx) error {
	page, pageSize := helper.GetPagination(c)

	faqs, total, err := u.Repo.FindAll(FaqFilter{
		Search:   strings.TrimSpace(c.Query("search")),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		u.Log.Errorf("failed to list faqs: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat FAQ")
	}

	return helper.OKWithMeta(c, "ok", faqs, helper.BuildMeta(page, pageSize, total))
}

// Create handles POST /v1/admin/faqs.
func (u *faqUseCase) Create(c *fiber.Ctx) error {
	request := new(CreateFaqRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	if err := u.Validate.Struct(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, helper.ValidationError(err))
	}

	faq := &entity.Faq{
		Question: strings.TrimSpace(request.Question),
		Answer:   strings.TrimSpace(request.Answer),
		Status:   "active",
	}
	if request.Status != "" {
		if request.Status != "active" && request.Status != "inactive" {
			return fiber.NewError(fiber.StatusBadRequest, "Status harus active atau inactive")
		}
		faq.Status = request.Status
	}
	if categoryParam := strings.TrimSpace(request.CategoryID); categoryParam != "" {
		categoryID, err := uuid.Parse(categoryParam)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "category_id tidak valid")
		}
		var count int64
		if err := u.DB.Model(&entity.Category{}).Where("id = ?", categoryID).Count(&count).Error; err != nil {
			u.Log.Errorf("failed to verify category: %v", err)
			return fiber.NewError(fiber.StatusInternalServerError, "Gagal memverifikasi kategori")
		}
		if count == 0 {
			return fiber.NewError(fiber.StatusBadRequest, "Kategori tidak ditemukan")
		}
		faq.CategoryID = &categoryID
	}
	if claims := middleware.GetClaims(c); claims != nil {
		if parsed, err := uuid.Parse(claims.Sub); err == nil {
			faq.CreatedBy = &parsed
		}
	}

	if err := u.Repo.Create(faq); err != nil {
		u.Log.Errorf("failed to create faq: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan FAQ")
	}

	u.Audit.Record(c, "faqs", "create_faq", faq.ID.String(), "success", map[string]any{"question": faq.Question})

	return helper.Created(c, "FAQ berhasil dibuat", FaqData{Faq: *faq})
}

// GetByID handles GET /v1/admin/faqs/:id.
func (u *faqUseCase) GetByID(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID FAQ tidak valid")
	}

	faq, err := u.Repo.FindByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "FAQ tidak ditemukan")
	}

	return helper.OK(c, "ok", FaqData{Faq: *faq})
}

// Update handles PUT /v1/admin/faqs/:id.
func (u *faqUseCase) Update(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID FAQ tidak valid")
	}

	request := new(UpdateFaqRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}

	faq, err := u.Repo.FindByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "FAQ tidak ditemukan")
	}

	if request.Question != nil {
		question := strings.TrimSpace(*request.Question)
		if question == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Pertanyaan tidak boleh kosong")
		}
		faq.Question = question
	}
	if request.Answer != nil {
		answer := strings.TrimSpace(*request.Answer)
		if answer == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Jawaban tidak boleh kosong")
		}
		faq.Answer = answer
	}
	if request.Status != nil {
		if *request.Status != "active" && *request.Status != "inactive" {
			return fiber.NewError(fiber.StatusBadRequest, "Status harus active atau inactive")
		}
		faq.Status = *request.Status
	}
	if request.CategoryID != nil {
		categoryParam := strings.TrimSpace(*request.CategoryID)
		if categoryParam == "" {
			faq.CategoryID = nil
		} else {
			categoryID, err := uuid.Parse(categoryParam)
			if err != nil {
				return fiber.NewError(fiber.StatusBadRequest, "category_id tidak valid")
			}
			faq.CategoryID = &categoryID
		}
	}

	if err := u.Repo.Save(faq); err != nil {
		u.Log.Errorf("failed to update faq %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan FAQ")
	}

	u.Audit.Record(c, "faqs", "update_faq", faq.ID.String(), "success", map[string]any{"question": faq.Question})

	return helper.OK(c, "FAQ berhasil diperbarui", FaqData{Faq: *faq})
}

// Delete handles DELETE /v1/admin/faqs/:id.
func (u *faqUseCase) Delete(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID FAQ tidak valid")
	}

	faq, err := u.Repo.FindByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "FAQ tidak ditemukan")
	}

	if err := u.Repo.Delete(id); err != nil {
		u.Log.Errorf("failed to delete faq %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghapus FAQ")
	}

	u.Audit.Record(c, "faqs", "delete_faq", id.String(), "success", map[string]any{"question": faq.Question})

	return helper.OK(c, "FAQ berhasil dihapus", nil)
}
