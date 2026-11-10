package notification

import (
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

type NotificationRepository interface {
	FindAll(page int64, pageSize int64, unreadOnly bool) ([]entity.Notification, int64, error)
	CountUnread() (int64, error)
	FindByID(id uuid.UUID) (*entity.Notification, error)
	MarkRead(id uuid.UUID) error
	MarkAllRead() error
}

type notificationRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewNotificationRepository(log *logrus.Logger, db *gorm.DB) NotificationRepository {
	return &notificationRepository{
		Log: log,
		DB:  db,
	}
}

func (r *notificationRepository) FindAll(page int64, pageSize int64, unreadOnly bool) ([]entity.Notification, int64, error) {
	notifications := []entity.Notification{}
	var total int64

	query := r.DB.Model(&entity.Notification{})
	if unreadOnly {
		query = query.Where("is_read = ?", false)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.
		Order("created_at DESC").
		Offset(helper.PaginationOffset(page, pageSize)).
		Limit(int(pageSize)).
		Find(&notifications).Error
	return notifications, total, err
}

func (r *notificationRepository) CountUnread() (int64, error) {
	var total int64
	err := r.DB.Model(&entity.Notification{}).Where("is_read = ?", false).Count(&total).Error
	return total, err
}

func (r *notificationRepository) FindByID(id uuid.UUID) (*entity.Notification, error) {
	notification := new(entity.Notification)
	err := r.DB.Where("id = ?", id).First(notification).Error
	if err != nil {
		return nil, err
	}
	return notification, nil
}

func (r *notificationRepository) MarkRead(id uuid.UUID) error {
	now := time.Now()
	return r.DB.Model(&entity.Notification{}).
		Where("id = ?", id).
		Updates(map[string]any{"is_read": true, "read_at": now}).Error
}

func (r *notificationRepository) MarkAllRead() error {
	now := time.Now()
	return r.DB.Model(&entity.Notification{}).
		Where("is_read = ?", false).
		Updates(map[string]any{"is_read": true, "read_at": now}).Error
}
