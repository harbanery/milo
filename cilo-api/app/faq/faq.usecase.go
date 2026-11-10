package faq

import (
	"context"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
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
	Gemini   *helper.GeminiClient
	Audit    audit.Recorder
}

func NewFaqUseCase(
	db *gorm.DB,
	log *logrus.Logger,
	validate *validator.Validate,
	repo FaqRepository,
	gemini *helper.GeminiClient,
	auditRecorder audit.Recorder,
) FaqUseCase {
	return &faqUseCase{
		DB:       db,
		Log:      log,
		Validate: validate,
		Repo:     repo,
		Gemini:   gemini,
		Audit:    auditRecorder,
	}
}

// List handles GET /v1/admin/faqs.
func (u *faqUseCase) List(c *fiber.Ctx) error {
	page, pageSize := helper.GetPagination(c)

	faqs, total, err := u.Repo.FindAll(FaqFilter{
		Search:   strings.TrimSpace(c.Query("search")),
		Status:   strings.TrimSpace(c.Query("status")),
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

	status, err := normalizeFaqStatus(request.Status)
	if err != nil {
		return err
	}
	categoryID, err := u.resolveCategory(request.CategoryID)
	if err != nil {
		return err
	}

	faq := &entity.Faq{
		Question:   strings.TrimSpace(request.Question),
		Answer:     strings.TrimSpace(request.Answer),
		CategoryID: categoryID,
		Status:     status,
	}
	if claims := middleware.GetClaims(c); claims != nil {
		if parsed, err := uuid.Parse(claims.Sub); err == nil {
			faq.CreatedBy = &parsed
			faq.UpdatedBy = &parsed
		}
	}

	u.embedFaq(c.Context(), faq)

	if err := u.Repo.Create(faq); err != nil {
		u.Log.Errorf("failed to create faq: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan FAQ")
	}

	u.Audit.Record(c, entity.AuditModuleKnowledgeBase, "create_faq", faq.ID.String(), entity.AuditResultSuccess, map[string]any{"question": faq.Question})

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

	needsEmbedding := false

	if request.Question != nil {
		question := strings.TrimSpace(*request.Question)
		if question == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Pertanyaan tidak boleh kosong")
		}
		faq.Question = question
		needsEmbedding = true
	}
	if request.Answer != nil {
		answer := strings.TrimSpace(*request.Answer)
		if answer == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Jawaban tidak boleh kosong")
		}
		faq.Answer = answer
		needsEmbedding = true
	}
	if request.Status != nil {
		status, err := normalizeFaqStatus(*request.Status)
		if err != nil {
			return err
		}
		faq.Status = status
	}
	if request.CategoryID != nil {
		categoryID, err := u.resolveCategory(*request.CategoryID)
		if err != nil {
			return err
		}
		faq.CategoryID = categoryID
	}
	if claims := middleware.GetClaims(c); claims != nil {
		if parsed, err := uuid.Parse(claims.Sub); err == nil {
			faq.UpdatedBy = &parsed
		}
	}
	if faq.Status == entity.FaqActive {
		now := time.Now()
		faq.ReviewedAt = &now
	}

	if needsEmbedding {
		u.embedFaq(c.Context(), faq)
	}

	if err := u.Repo.Save(faq); err != nil {
		u.Log.Errorf("failed to update faq %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan FAQ")
	}

	u.Audit.Record(c, entity.AuditModuleKnowledgeBase, "update_faq", faq.ID.String(), entity.AuditResultSuccess, map[string]any{"question": faq.Question})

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

	u.Audit.Record(c, entity.AuditModuleKnowledgeBase, "delete_faq", id.String(), entity.AuditResultSuccess, map[string]any{"question": faq.Question})

	return helper.OK(c, "FAQ berhasil dihapus", nil)
}

// embedFaq fills faq.Embedding via LLM-2 (Gemini embedding). A failed
// embedding is logged but does not block saving the FAQ: semantic search
// simply skips rows without a vector, and the keyword fallback still works.
func (u *faqUseCase) embedFaq(ctx context.Context, faq *entity.Faq) {
	if u.Gemini == nil {
		return
	}
	text := strings.TrimSpace(faq.Question + "\n" + faq.Answer)
	if text == "" {
		return
	}

	embedCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	vector, err := u.Gemini.EmbedQuery(embedCtx, text)
	if err != nil {
		u.Log.Warnf("failed to embed faq %s: %v", faq.ID, err)
		return
	}
	if len(vector) == 0 {
		return
	}

	now := time.Now()
	faq.Embedding = pgvector.NewVector(vector)
	faq.EmbeddedAt = &now
}

// resolveCategory validates an optional categories id referenced by the FAQ.
func (u *faqUseCase) resolveCategory(raw string) (*uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "category_id tidak valid")
	}
	var count int64
	if err := u.DB.Model(&entity.Category{}).Where("id = ?", id).Count(&count).Error; err != nil {
		u.Log.Errorf("failed to verify category: %v", err)
		return nil, fiber.NewError(fiber.StatusInternalServerError, "Gagal memverifikasi kategori")
	}
	if count == 0 {
		return nil, fiber.NewError(fiber.StatusBadRequest, "Kategori tidak ditemukan")
	}
	return &id, nil
}

// normalizeFaqStatus validates the faqs.status enum.
func normalizeFaqStatus(status string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "", entity.FaqActive, "ACTIVE":
		return entity.FaqActive, nil
	case entity.FaqNeedsReview:
		return entity.FaqNeedsReview, nil
	case entity.FaqInactive, "INACTIVE":
		return entity.FaqInactive, nil
	default:
		return "", fiber.NewError(fiber.StatusBadRequest, "Status harus AKTIF, PERLU_TINJAUAN, atau NONAKTIF")
	}
}
