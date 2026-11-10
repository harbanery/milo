package quickchat

import (
	"strings"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
)

type QuickChatRepository interface {
	FindAll() ([]entity.QuickChat, error)
	ListActive() ([]entity.QuickChat, error)
	FindByID(id uuid.UUID) (*entity.QuickChat, error)
	// FindActiveByShortcut resolves an instant-reply command (DROID.md
	// flowchart step A.2); returns gorm.ErrRecordNotFound when unknown.
	FindActiveByShortcut(shortcut string) (*entity.QuickChat, error)
	// ShortcutTaken reports whether another quick chat already uses the
	// shortcut (excludeID empty on create).
	ShortcutTaken(shortcut string, excludeID uuid.UUID) (bool, error)
	// IncrementUsage bumps usage_count after a shortcut reply is served.
	IncrementUsage(id uuid.UUID) error
	Create(quickChat *entity.QuickChat) error
	Save(quickChat *entity.QuickChat) error
	Delete(id uuid.UUID) error
}

type quickChatRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewQuickChatRepository(log *logrus.Logger, db *gorm.DB) QuickChatRepository {
	return &quickChatRepository{
		Log: log,
		DB:  db,
	}
}

func (r *quickChatRepository) FindAll() ([]entity.QuickChat, error) {
	quickChats := []entity.QuickChat{}
	err := r.DB.Order("sort_order ASC").Find(&quickChats).Error
	return quickChats, err
}

func (r *quickChatRepository) ListActive() ([]entity.QuickChat, error) {
	quickChats := []entity.QuickChat{}
	err := r.DB.Where("status = ?", "active").Order("sort_order ASC").Find(&quickChats).Error
	return quickChats, err
}

func (r *quickChatRepository) FindByID(id uuid.UUID) (*entity.QuickChat, error) {
	quickChat := new(entity.QuickChat)
	err := r.DB.Where("id = ?", id).First(quickChat).Error
	if err != nil {
		return nil, err
	}
	return quickChat, nil
}

func (r *quickChatRepository) FindActiveByShortcut(shortcut string) (*entity.QuickChat, error) {
	quickChat := new(entity.QuickChat)
	err := r.DB.Where("status = ? AND LOWER(shortcut) = ?", "active", strings.ToLower(shortcut)).First(quickChat).Error
	if err != nil {
		return nil, err
	}
	return quickChat, nil
}

func (r *quickChatRepository) ShortcutTaken(shortcut string, excludeID uuid.UUID) (bool, error) {
	var count int64
	query := r.DB.Model(&entity.QuickChat{}).
		Where("LOWER(shortcut) = ?", strings.ToLower(shortcut))
	if excludeID != uuid.Nil {
		query = query.Where("id <> ?", excludeID)
	}
	err := query.Count(&count).Error
	return count > 0, err
}

func (r *quickChatRepository) IncrementUsage(id uuid.UUID) error {
	return r.DB.Model(&entity.QuickChat{}).
		Where("id = ?", id).
		Update("usage_count", gorm.Expr("usage_count + 1")).Error
}

func (r *quickChatRepository) Create(quickChat *entity.QuickChat) error {
	return r.DB.Create(quickChat).Error
}

func (r *quickChatRepository) Save(quickChat *entity.QuickChat) error {
	return r.DB.Save(quickChat).Error
}

func (r *quickChatRepository) Delete(id uuid.UUID) error {
	return r.DB.Delete(&entity.QuickChat{}, "id = ?", id).Error
}
