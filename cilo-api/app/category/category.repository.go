package category

import (
	"strconv"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

type CategoryRepository interface {
	FindAll(filter CategoryFilter) ([]entity.Category, int64, error)
	FindByID(id uuid.UUID) (*entity.Category, error)
	ExistsByName(name string, excludeID uuid.UUID) (bool, error)
	ExistsByCode(code string, excludeID uuid.UUID) (bool, error)
	CountDocuments(categoryID uuid.UUID) (int64, error)
	CountFaqs(categoryID uuid.UUID) (int64, error)
	NextCode() (string, error)
	Create(category *entity.Category) error
	Save(category *entity.Category) error
	Delete(id uuid.UUID) error
	ListActiveContacts() ([]entity.Category, error)
}

type categoryRepository struct {
	DB *gorm.DB
}

func NewCategoryRepository(db *gorm.DB) CategoryRepository {
	return &categoryRepository{
		DB: db,
	}
}

func (r *categoryRepository) FindAll(filter CategoryFilter) ([]entity.Category, int64, error) {
	base := r.DB.Model(&entity.Category{})

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	categories := []entity.Category{}
	err := base.
		Order("name ASC").
		Offset(helper.PaginationOffset(filter.Page, filter.PageSize)).
		Limit(int(filter.PageSize)).
		Find(&categories).Error
	if err != nil {
		return nil, 0, err
	}

	return categories, total, nil
}

func (r *categoryRepository) FindByID(id uuid.UUID) (*entity.Category, error) {
	category := new(entity.Category)
	err := r.DB.Where("id = ?", id).First(category).Error
	if err != nil {
		return nil, err
	}
	return category, nil
}

func (r *categoryRepository) ExistsByName(name string, excludeID uuid.UUID) (bool, error) {
	query := r.DB.Model(&entity.Category{}).Where("LOWER(name) = ?", name)
	if excludeID != uuid.Nil {
		query = query.Where("id <> ?", excludeID)
	}
	var count int64
	err := query.Count(&count).Error
	return count > 0, err
}

func (r *categoryRepository) ExistsByCode(code string, excludeID uuid.UUID) (bool, error) {
	query := r.DB.Model(&entity.Category{}).Where("LOWER(code) = ?", code)
	if excludeID != uuid.Nil {
		query = query.Where("id <> ?", excludeID)
	}
	var count int64
	err := query.Count(&count).Error
	return count > 0, err
}

// NextCode returns the next sequential category code (KAT-001, KAT-002, ...).
// MAX(code)-based: a count-based sequence would collide after a category is
// deleted (count shrinks, code repeats).
func (r *categoryRepository) NextCode() (string, error) {
	var lastCode string
	// Zero-padded codes sort lexicographically == numerically.
	if err := r.DB.Model(&entity.Category{}).
		Select("COALESCE(MAX(code), '')").
		Where("code <> ''").
		Scan(&lastCode).Error; err != nil {
		return "", err
	}
	next := int64(1)
	if seq, err := strconv.ParseInt(strings.TrimPrefix(lastCode, "KAT-"), 10, 64); err == nil && seq > 0 {
		next = seq + 1
	}
	return formatCode(next), nil
}

func (r *categoryRepository) CountDocuments(categoryID uuid.UUID) (int64, error) {
	var count int64
	err := r.DB.Model(&entity.Document{}).Where("category_id = ?", categoryID).Count(&count).Error
	return count, err
}

func (r *categoryRepository) CountFaqs(categoryID uuid.UUID) (int64, error) {
	var count int64
	err := r.DB.Model(&entity.Faq{}).Where("category_id = ?", categoryID).Count(&count).Error
	return count, err
}

func (r *categoryRepository) Create(category *entity.Category) error {
	return r.DB.Create(category).Error
}

func (r *categoryRepository) Save(category *entity.Category) error {
	return r.DB.Save(category).Error
}

func (r *categoryRepository) Delete(id uuid.UUID) error {
	return r.DB.Delete(&entity.Category{}, "id = ?", id).Error
}

func (r *categoryRepository) ListActiveContacts() ([]entity.Category, error) {
	categories := []entity.Category{}
	err := r.DB.Where("status = ?", entity.CategoryActive).Order("name ASC").Find(&categories).Error
	return categories, err
}
