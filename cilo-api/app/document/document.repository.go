package document

import (
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

type DocumentRepository interface {
	FindAll(filter DocumentFilter) ([]DocumentData, int64, error)
	FindByID(id uuid.UUID) (*entity.Document, error)
	FindCategoryName(id uuid.UUID) (*string, error)
	Create(document *entity.Document) error
	Save(document *entity.Document) error
	Delete(id uuid.UUID) error
	DeleteChunksByDocumentID(id uuid.UUID) error
	// CreateIngestJob records an ingest_jobs row (DROID.md) for the queued job.
	CreateIngestJob(documentID uuid.UUID) error
}

type documentRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewDocumentRepository(log *logrus.Logger, db *gorm.DB) DocumentRepository {
	return &documentRepository{
		Log: log,
		DB:  db,
	}
}

func applyFilters(query *gorm.DB, filter DocumentFilter) *gorm.DB {
	if filter.Search != "" {
		like := "%" + helper.EscapeLike(filter.Search) + "%"
		query = query.Where(
			"cilo.documents.title ILIKE ? OR cilo.documents.description ILIKE ? OR cilo.documents.file_name ILIKE ?",
			like, like, like,
		)
	}
	if filter.CategoryID != nil {
		query = query.Where("cilo.documents.category_id = ?", *filter.CategoryID)
	}
	if filter.Status != "" {
		query = query.Where("cilo.documents.status = ?", filter.Status)
	}
	return query
}

func (r *documentRepository) FindAll(filter DocumentFilter) ([]DocumentData, int64, error) {
	base := applyFilters(r.DB.Table("cilo.documents"), filter)
	base = base.Where("cilo.documents.deleted_at IS NULL")

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	documents := []DocumentData{}
	err := base.
		Select("cilo.documents.*, cilo.categories.name AS category_name").
		Joins("LEFT JOIN cilo.categories ON cilo.categories.id = cilo.documents.category_id").
		Order("cilo.documents.created_at DESC").
		Offset(helper.PaginationOffset(filter.Page, filter.PageSize)).
		Limit(int(filter.PageSize)).
		Scan(&documents).Error
	if err != nil {
		return nil, 0, err
	}

	return documents, total, nil
}

func (r *documentRepository) FindByID(id uuid.UUID) (*entity.Document, error) {
	document := new(entity.Document)
	err := r.DB.Where("id = ?", id).First(document).Error
	if err != nil {
		return nil, err
	}
	return document, nil
}

func (r *documentRepository) FindCategoryName(id uuid.UUID) (*string, error) {
	category := new(entity.Category)
	err := r.DB.Select("name").Where("id = ?", id).First(category).Error
	if err != nil {
		return nil, err
	}
	return &category.Name, nil
}

func (r *documentRepository) Create(document *entity.Document) error {
	return r.DB.Create(document).Error
}

func (r *documentRepository) Save(document *entity.Document) error {
	return r.DB.Save(document).Error
}

func (r *documentRepository) Delete(id uuid.UUID) error {
	return r.DB.Delete(&entity.Document{}, "id = ?", id).Error
}

func (r *documentRepository) DeleteChunksByDocumentID(id uuid.UUID) error {
	return r.DB.Exec("DELETE FROM cilo.document_chunks WHERE document_id = ?", id).Error
}

func (r *documentRepository) CreateIngestJob(documentID uuid.UUID) error {
	job := &entity.IngestJob{
		DocumentID: documentID,
		Status:     entity.IngestQueued,
	}
	return r.DB.Create(job).Error
}
