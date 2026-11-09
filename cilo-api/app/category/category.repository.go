package category

import (
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

type CategoryRepository interface {
	FindAll(filter CategoryFilter) ([]entity.Category, int64, error)
	FindByID(id uuid.UUID) (*entity.Category, error)
	CountDocuments(categoryID uuid.UUID) (int64, error)
	CountFaqs(categoryID uuid.UUID) (int64, error)
	Create(category *entity.Category) error
	Save(category *entity.Category) error
	Delete(id uuid.UUID) error
	ListActiveContacts() ([]entity.Category, error)
}

type categoryRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewCategoryRepository(log *logrus.Logger, db *gorm.DB) CategoryRepository {
	return &categoryRepository{
		Log: log,
		DB:  db,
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
	err := r.DB.Where("status = ?", "active").Order("name ASC").Find(&categories).Error
	return categories, err
}
