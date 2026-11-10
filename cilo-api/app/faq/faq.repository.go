package faq

import (
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

type FaqRepository interface {
	FindAll(filter FaqFilter) ([]FaqData, int64, error)
	FindByID(id uuid.UUID) (*entity.Faq, error)
	Create(faq *entity.Faq) error
	Save(faq *entity.Faq) error
	Delete(id uuid.UUID) error
}

type faqRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewFaqRepository(log *logrus.Logger, db *gorm.DB) FaqRepository {
	return &faqRepository{
		Log: log,
		DB:  db,
	}
}

func (r *faqRepository) FindAll(filter FaqFilter) ([]FaqData, int64, error) {
	base := r.DB.Table("cilo.faqs")
	if filter.Search != "" {
		like := "%" + helper.EscapeLike(filter.Search) + "%"
		base = base.Where("cilo.faqs.question ILIKE ? OR cilo.faqs.answer ILIKE ?", like, like)
	}
	if filter.Status != "" {
		base = base.Where("cilo.faqs.status = ?", filter.Status)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	faqs := []FaqData{}
	err := base.
		Select("cilo.faqs.*, cilo.categories.name AS category_name").
		Joins("LEFT JOIN cilo.categories ON cilo.categories.id = cilo.faqs.category_id").
		Order("cilo.faqs.created_at DESC").
		Offset(helper.PaginationOffset(filter.Page, filter.PageSize)).
		Limit(int(filter.PageSize)).
		Scan(&faqs).Error
	if err != nil {
		return nil, 0, err
	}

	return faqs, total, nil
}

func (r *faqRepository) FindByID(id uuid.UUID) (*entity.Faq, error) {
	faq := new(entity.Faq)
	err := r.DB.Where("id = ?", id).First(faq).Error
	if err != nil {
		return nil, err
	}
	return faq, nil
}

func (r *faqRepository) Create(faq *entity.Faq) error {
	return r.DB.Create(faq).Error
}

func (r *faqRepository) Save(faq *entity.Faq) error {
	return r.DB.Save(faq).Error
}

func (r *faqRepository) Delete(id uuid.UUID) error {
	return r.DB.Delete(&entity.Faq{}, "id = ?", id).Error
}
