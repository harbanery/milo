package audit

import (
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

type AuditRepository interface {
	Create(entry *entity.AuditLog) error
	FindAll(filter AuditFilter) ([]entity.AuditLog, int64, error)
}

type auditRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewAuditRepository(log *logrus.Logger, db *gorm.DB) AuditRepository {
	return &auditRepository{
		Log: log,
		DB:  db,
	}
}

func (r *auditRepository) Create(entry *entity.AuditLog) error {
	return r.DB.Create(entry).Error
}

func (r *auditRepository) FindAll(filter AuditFilter) ([]entity.AuditLog, int64, error) {
	query := r.DB.Model(&entity.AuditLog{})
	if filter.Module != "" {
		query = query.Where("module = ?", filter.Module)
	}
	if filter.Action != "" {
		query = query.Where("action = ?", filter.Action)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.StartTime != nil {
		query = query.Where("created_at >= ?", filter.StartTime)
	}
	if filter.EndTime != nil {
		query = query.Where("created_at <= ?", filter.EndTime)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	entries := []entity.AuditLog{}
	err := query.
		Order("created_at DESC").
		Offset(helper.PaginationOffset(filter.Page, filter.PageSize)).
		Limit(int(filter.PageSize)).
		Find(&entries).Error
	if err != nil {
		return nil, 0, err
	}

	return entries, total, nil
}
