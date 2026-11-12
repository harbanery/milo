package document

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/app/audit"
	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
	"github.com/cilo-chatbot/cilo-api/middleware"
)

const (
	// DROID.md §2B: unggah dokumen maksimal 10 MB (PDF, DOCX, XLSX, TXT).
	// Paket Cloudinary Free juga membatasi unggahan raw di 10 MB.
	maxFileSize   = 10 << 20 // 10MB
	ingestQueue   = "queue:ingest"
	documentsPath = "cilo/documents"
)

var allowedExtensions = map[string]bool{
	"pdf":  true,
	"doc":  true,
	"docx": true,
	"xls":  true,
	"xlsx": true,
	"txt":  true,
}

type DocumentUseCase interface {
	List(c *fiber.Ctx) error
	Create(c *fiber.Ctx) error
	GetByID(c *fiber.Ctx) error
	Update(c *fiber.Ctx) error
	Delete(c *fiber.Ctx) error
	Reindex(c *fiber.Ctx) error
}

type documentUseCase struct {
	DB         *gorm.DB
	Log        *logrus.Logger
	Validate   *validator.Validate
	Config     *viper.Viper
	Repo       DocumentRepository
	Redis      *redis.Client
	Cloudinary *helper.CloudinaryClient
	Audit      audit.Recorder
}

func NewDocumentUseCase(
	db *gorm.DB,
	log *logrus.Logger,
	validate *validator.Validate,
	config *viper.Viper,
	repo DocumentRepository,
	redis *redis.Client,
	cloudinary *helper.CloudinaryClient,
	auditRecorder audit.Recorder,
) DocumentUseCase {
	return &documentUseCase{
		DB:         db,
		Log:        log,
		Validate:   validate,
		Config:     config,
		Repo:       repo,
		Redis:      redis,
		Cloudinary: cloudinary,
		Audit:      auditRecorder,
	}
}

// List handles GET /v1/admin/documents.
func (u *documentUseCase) List(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "LIST DOCUMENTS"

	page, pageSize := helper.GetPagination(c)
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{
		"search":      strings.TrimSpace(c.Query("search")),
		"status":      strings.TrimSpace(c.Query("status")),
		"category_id": strings.TrimSpace(c.Query("category_id")),
		"page":        page,
		"page_size":   pageSize,
	})).Info("")

	filter := DocumentFilter{
		Search:   strings.TrimSpace(c.Query("search")),
		Status:   strings.TrimSpace(c.Query("status")),
		Page:     page,
		PageSize: pageSize,
	}
	if categoryParam := strings.TrimSpace(c.Query("category_id")); categoryParam != "" {
		categoryID, err := uuid.Parse(categoryParam)
		if err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "category_id tidak valid"))).Warn("")
			return fiber.NewError(fiber.StatusBadRequest, "category_id tidak valid")
		}
		filter.CategoryID = &categoryID
	}

	documents, total, err := u.Repo.FindAll(filter)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat dokumen")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{
		"total": total,
		"items": len(documents),
	})).Info("")
	return helper.OKWithMeta(c, "ok", documents, helper.BuildMeta(page, pageSize, total))
}

// Create handles POST /v1/admin/documents (multipart).
func (u *documentUseCase) Create(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "CREATE DOCUMENT"

	request := CreateDocumentRequest{
		Title:       strings.TrimSpace(c.FormValue("title")),
		CategoryID:  strings.TrimSpace(c.FormValue("category_id")),
		Version:     strings.TrimSpace(c.FormValue("version")),
		Description: strings.TrimSpace(c.FormValue("description")),
	}
	if request.Title == "" {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Judul dokumen wajib diisi"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "Judul dokumen wajib diisi")
	}
	if request.Version == "" {
		request.Version = "v1.0"
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "File wajib diunggah"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "File wajib diunggah")
	}
	if fileHeader.Size <= 0 {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "File kosong"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "File kosong")
	}
	if fileHeader.Size > maxFileSize {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Ukuran file maksimal 10MB"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "Ukuran file maksimal 10MB")
	}

	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(fileHeader.Filename), "."))
	if !allowedExtensions[extension] {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Ekstensi file tidak diizinkan"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "Ekstensi file tidak diizinkan (pdf, doc, docx, xls, xlsx, txt)")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{
		"title":     request.Title,
		"category":  request.CategoryID,
		"version":   request.Version,
		"file_name": fileHeader.Filename,
		"file_size": fileHeader.Size,
	})).Info("")

	var categoryID *uuid.UUID
	if request.CategoryID != "" {
		parsed, err := uuid.Parse(request.CategoryID)
		if err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "category_id tidak valid"))).Warn("")
			return fiber.NewError(fiber.StatusBadRequest, "category_id tidak valid")
		}
		var count int64
		if err := u.DB.Model(&entity.Category{}).Where("id = ?", parsed).Count(&count).Error; err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
			return fiber.NewError(fiber.StatusInternalServerError, "Gagal memverifikasi kategori")
		}
		if count == 0 {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Kategori tidak ditemukan"))).Warn("")
			return fiber.NewError(fiber.StatusBadRequest, "Kategori tidak ditemukan")
		}
		categoryID = &parsed
	}

	if u.Cloudinary == nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusServiceUnavailable, "Cloudinary belum dikonfigurasi"))).Warn("")
		return fiber.NewError(fiber.StatusServiceUnavailable, "Cloudinary belum dikonfigurasi")
	}

	file, err := fileHeader.Open()
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Gagal membaca file"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "Gagal membaca file")
	}
	defer func() {
		_ = file.Close()
	}()

	upload, err := u.Cloudinary.UploadDocument(c.Context(), fileHeader.Filename, file, fileHeader.Size)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		// Surface the provider's own reason (e.g. "File size too large. The
		// maximum is 10485760 bytes") instead of a generic failure, so the
		// admin knows the storage plan rejected the file — not the app.
		var rejected *helper.RejectedError
		if errors.As(err, &rejected) {
			return fiber.NewError(
				fiber.StatusUnprocessableEntity,
				"Cloudinary menolak unggahan: "+rejected.Message+
					" (batas ukuran berkas bergantung paket Cloudinary; paket Free maksimal 10 MB)",
			)
		}
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal mengunggah file")
	}

	var uploadedBy *uuid.UUID
	if claims := middleware.GetClaims(c); claims != nil {
		if parsed, err := uuid.Parse(claims.Sub); err == nil {
			uploadedBy = &parsed
		}
	}

	document := &entity.Document{
		Title:          request.Title,
		CategoryID:     categoryID,
		Version:        request.Version,
		Description:    request.Description,
		FileName:       fileHeader.Filename,
		S3Key:          upload.PublicID,
		FileURL:        upload.SecureURL,
		MimeType:       fileHeader.Header.Get("Content-Type"),
		SizeBytes:      fileHeader.Size,
		ChecksumSHA256: uploadChecksum(upload),
		Status:         entity.DocumentPending,
		UploadedBy:     uploadedBy,
	}
	if err := u.Repo.Create(document); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan dokumen")
	}

	if err := u.Repo.CreateIngestJob(document.ID); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Warn("")
	}

	if err := u.pushIngestJob(document.ID, "ingest"); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
	}

	u.Audit.Record(c, entity.AuditModuleKnowledgeBase, "create_document", document.ID.String(), entity.AuditResultSuccess, map[string]any{
		"title":     document.Title,
		"file_name": document.FileName,
		"folder":    documentsPath,
	})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", toDocumentData(u, document))).Info("")
	return helper.Created(c, "Dokumen berhasil diunggah", toDocumentData(u, document))
}

// GetByID handles GET /v1/admin/documents/:id.
func (u *documentUseCase) GetByID(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "GET DOCUMENT"

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID dokumen tidak valid"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "ID dokumen tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id})).Info("")

	document, err := u.Repo.FindByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Warn("")
		return fiber.NewError(fiber.StatusNotFound, "Dokumen tidak ditemukan")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", toDocumentData(u, document))).Info("")
	return helper.OK(c, "ok", toDocumentData(u, document))
}

// Update handles PUT /v1/admin/documents/:id (no file upload).
func (u *documentUseCase) Update(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "UPDATE DOCUMENT"

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID dokumen tidak valid"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "ID dokumen tidak valid")
	}

	request := new(UpdateDocumentRequest)
	if err := c.BodyParser(request); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id, "body": request})).Info("")

	document, err := u.Repo.FindByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Warn("")
		return fiber.NewError(fiber.StatusNotFound, "Dokumen tidak ditemukan")
	}

	if request.Title != nil {
		title := strings.TrimSpace(*request.Title)
		if title == "" {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Judul tidak boleh kosong"))).Warn("")
			return fiber.NewError(fiber.StatusBadRequest, "Judul tidak boleh kosong")
		}
		document.Title = title
	}
	if request.Description != nil {
		document.Description = strings.TrimSpace(*request.Description)
	}
	if request.Version != nil {
		version := strings.TrimSpace(*request.Version)
		if version == "" {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Versi tidak boleh kosong"))).Warn("")
			return fiber.NewError(fiber.StatusBadRequest, "Versi tidak boleh kosong")
		}
		document.Version = version
	}
	if request.CategoryID != nil {
		categoryParam := strings.TrimSpace(*request.CategoryID)
		if categoryParam == "" {
			document.CategoryID = nil
		} else {
			parsed, err := uuid.Parse(categoryParam)
			if err != nil {
				u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "category_id tidak valid"))).Warn("")
				return fiber.NewError(fiber.StatusBadRequest, "category_id tidak valid")
			}
			var count int64
			if err := u.DB.Model(&entity.Category{}).Where("id = ?", parsed).Count(&count).Error; err != nil {
				u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
				return fiber.NewError(fiber.StatusInternalServerError, "Gagal memverifikasi kategori")
			}
			if count == 0 {
				u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Kategori tidak ditemukan"))).Warn("")
				return fiber.NewError(fiber.StatusBadRequest, "Kategori tidak ditemukan")
			}
			document.CategoryID = &parsed
		}
	}

	if err := u.Repo.Save(document); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan dokumen")
	}

	u.Audit.Record(c, entity.AuditModuleKnowledgeBase, "update_document", document.ID.String(), entity.AuditResultSuccess, map[string]any{
		"title": document.Title,
	})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", toDocumentData(u, document))).Info("")
	return helper.OK(c, "Dokumen berhasil diperbarui", toDocumentData(u, document))
}

// Delete handles DELETE /v1/admin/documents/:id.
func (u *documentUseCase) Delete(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "DELETE DOCUMENT"

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID dokumen tidak valid"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "ID dokumen tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id})).Info("")

	document, err := u.Repo.FindByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Warn("")
		return fiber.NewError(fiber.StatusNotFound, "Dokumen tidak ditemukan")
	}

	if document.S3Key != "" && u.Cloudinary != nil {
		resourceType := cloudinaryResourceType(fileExtension(document))
		if err := u.Cloudinary.DestroyAsset(c.Context(), document.S3Key, resourceType); err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
			return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghapus file dari Cloudinary")
		}
	}

	if err := u.Repo.Delete(id); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghapus dokumen")
	}

	u.Audit.Record(c, entity.AuditModuleKnowledgeBase, "delete_document", id.String(), entity.AuditResultSuccess, map[string]any{
		"title": document.Title,
	})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"id": id})).Info("")
	return helper.OK(c, "Dokumen berhasil dihapus", nil)
}

// Reindex handles POST /v1/admin/documents/:id/reindex.
func (u *documentUseCase) Reindex(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "REINDEX DOCUMENT"

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID dokumen tidak valid"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "ID dokumen tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id})).Info("")

	document, err := u.Repo.FindByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Warn("")
		return fiber.NewError(fiber.StatusNotFound, "Dokumen tidak ditemukan")
	}

	if err := u.Repo.DeleteChunksByDocumentID(id); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menghapus chunk lama")
	}

	if err := u.DB.Model(&entity.Document{}).Where("id = ?", id).
		Update("status", entity.DocumentPending).Error; err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memperbarui status dokumen")
	}

	if err := u.Repo.CreateIngestJob(id); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Warn("")
	}

	if err := u.pushIngestJob(id, "reindex"); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal mengantrean pekerjaan reindex")
	}

	u.Audit.Record(c, entity.AuditModuleKnowledgeBase, "reindex_document", id.String(), entity.AuditResultSuccess, map[string]any{
		"title": document.Title,
	})

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{
		"document_id": id.String(),
		"status":      entity.DocumentPending,
	})).Info("")
	return helper.OK(c, "Dokumen berhasil diantrean untuk index ulang", fiber.Map{
		"document_id": id.String(),
		"status":      entity.DocumentPending,
	})
}

func (u *documentUseCase) pushIngestJob(documentID uuid.UUID, action string) error {
	job := IngestJob{
		DocumentID: documentID.String(),
		Action:     action,
	}
	payload, err := json.Marshal(job)
	if err != nil {
		return err
	}

	if u.Redis == nil {
		return fmt.Errorf("redis is not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return u.Redis.LPush(ctx, ingestQueue, string(payload)).Err()
}

func toDocumentData(u *documentUseCase, document *entity.Document) DocumentData {
	data := DocumentData{Document: *document}
	if document.CategoryID != nil {
		if name, err := u.Repo.FindCategoryName(*document.CategoryID); err == nil && name != nil {
			data.CategoryName = name
		}
	}
	return data
}

// fileExtension derives the lowercase extension from the stored file name.
func fileExtension(document *entity.Document) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(document.FileName), "."))
}

// cloudinaryResourceType maps a file extension to the Cloudinary asset type
// used for resource_type "auto" uploads (pdf is stored as image, others as raw).
func cloudinaryResourceType(fileType string) string {
	if strings.EqualFold(fileType, "pdf") {
		return "image"
	}
	return "raw"
}

// uploadChecksum returns the Cloudinary etag (its content hash) hashed into a
// 64-char checksum_sha256 value, or an empty string when unavailable.
func uploadChecksum(upload *uploader.UploadResult) string {
	if upload == nil || upload.Etag == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(upload.Etag))
	return hex.EncodeToString(sum[:])
}
