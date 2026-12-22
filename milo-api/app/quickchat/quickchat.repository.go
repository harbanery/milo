package quickchat

import (
	"strings"

	"gorm.io/gorm"

	"github.com/milo-chatbot/milo-api/entity"
	"github.com/milo-chatbot/milo-api/helper"
)

type QuickChatRepository interface {
	FindAll() ([]entity.QuickChat, error)
	ListActive() ([]entity.QuickChat, error)
	FindByID(id int64) (*entity.QuickChat, error)
	// FindActiveByShortcut resolves an instant-reply command (DROID.md
	// flowchart step A.2); returns gorm.ErrRecordNotFound when unknown.
	FindActiveByShortcut(shortcut string) (*entity.QuickChat, error)
	// ShortcutTaken reports whether another quick chat already uses the
	// shortcut (excludeID 0 on create).
	ShortcutTaken(shortcut string, excludeID int64) (bool, error)
	// IncrementUsage bumps usage_count after a shortcut reply is served.
	IncrementUsage(id int64) error
	Create(quickChat *entity.QuickChat) error
	Save(quickChat *entity.QuickChat) error
	Delete(id int64) error

	// Quick-chat categories (Master Chat Cepat tags).
	FindAllCategories() ([]entity.QuickChatCategory, error)
	FindCategoryByID(id int64) (*entity.QuickChatCategory, error)
	CategoryNameTaken(name string, excludeID int64) (bool, error)
	CreateCategory(category *entity.QuickChatCategory) error
	SaveCategory(category *entity.QuickChatCategory) error
	DeleteCategory(id int64) error
}

type quickChatRepository struct {
	DB *gorm.DB
}

func NewQuickChatRepository(db *gorm.DB) QuickChatRepository {
	return &quickChatRepository{
		DB: db,
	}
}

func (r *quickChatRepository) FindAll() ([]entity.QuickChat, error) {
	quickChats := []entity.QuickChat{}
	err := r.DB.Order("created_at ASC").Find(&quickChats).Error
	return quickChats, err
}

func (r *quickChatRepository) ListActive() ([]entity.QuickChat, error) {
	quickChats := []entity.QuickChat{}
	// Public portal surface (GET /v1/portal/quick-chats). DROID.md fix-list
	// terbaru: quick chats (and their quick-chat categories) only surface
	// when the name-related master category is AKTIF and carries an active
	// knowledge base — the same guard the chat surfaces use
	// (helper.QuickChatCategoryHiddenExpr). Uncategorized chats stay.
	// Tombstone markers ([_deleted_at_]/_deleted_on_) hide a shortcut and
	// its category name too (fix-list terbaru).
	err := r.DB.Raw(`
		SELECT qc.*
		FROM milo.quick_chats qc
		LEFT JOIN milo.quick_chat_categories qcc ON qcc.id = qc.category_id AND qcc.deleted_at IS NULL
		WHERE qc.status = ?
		  AND qc.deleted_at IS NULL
		  AND NOT `+helper.SoftDeleteMarkerExpr("qc", "shortcut")+`
		  AND (qc.category_id IS NULL
		       OR (NOT `+helper.SoftDeleteMarkerExpr("qcc", "name")+`
		           AND NOT `+helper.QuickChatCategoryHiddenExpr("qcc")+`))
		ORDER BY qc.created_at ASC, qc.id ASC`,
		entity.QuickChatActive).Scan(&quickChats).Error
	return quickChats, err
}

func (r *quickChatRepository) FindByID(id int64) (*entity.QuickChat, error) {
	quickChat := new(entity.QuickChat)
	err := r.DB.Where("id = ?", id).First(quickChat).Error
	if err != nil {
		return nil, err
	}
	return quickChat, nil
}

func (r *quickChatRepository) FindActiveByShortcut(shortcut string) (*entity.QuickChat, error) {
	quickChat := new(entity.QuickChat)
	err := r.DB.Where("status = ? AND LOWER(shortcut) = ?", entity.QuickChatActive, strings.ToLower(shortcut)).First(quickChat).Error
	if err != nil {
		return nil, err
	}
	return quickChat, nil
}

func (r *quickChatRepository) ShortcutTaken(shortcut string, excludeID int64) (bool, error) {
	var count int64
	query := r.DB.Model(&entity.QuickChat{}).
		Where("LOWER(shortcut) = ?", strings.ToLower(shortcut))
	if excludeID != 0 {
		query = query.Where("id <> ?", excludeID)
	}
	err := query.Count(&count).Error
	return count > 0, err
}

func (r *quickChatRepository) IncrementUsage(id int64) error {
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

// Delete soft-deletes the quick chat (DROID.md fix-list terbaru: deleted_at
// on every table — no hard deletes). The unique shortcut keeps its value and
// gains the tombstone suffix "_deleted_on_<epoch>" (DROID.md fix-list
// terbaru: unique fields become {value}_deleted_on_{timestamp}) so a fresh
// chip can reuse the shortcut.
func (r *quickChatRepository) Delete(id int64) error {
	return r.DB.Model(&entity.QuickChat{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"shortcut":   gorm.Expr(`shortcut || '_deleted_on_' || (EXTRACT(EPOCH FROM NOW()))::BIGINT::TEXT`),
			"updated_at": gorm.Expr("NOW()"),
			"deleted_at": gorm.Expr("NOW()"),
		}).Error
}

func (r *quickChatRepository) FindAllCategories() ([]entity.QuickChatCategory, error) {
	categories := []entity.QuickChatCategory{}
	err := r.DB.Order("sort_order ASC").Find(&categories).Error
	return categories, err
}

func (r *quickChatRepository) FindCategoryByID(id int64) (*entity.QuickChatCategory, error) {
	category := new(entity.QuickChatCategory)
	err := r.DB.Where("id = ?", id).First(category).Error
	if err != nil {
		return nil, err
	}
	return category, nil
}

func (r *quickChatRepository) CategoryNameTaken(name string, excludeID int64) (bool, error) {
	var count int64
	query := r.DB.Model(&entity.QuickChatCategory{}).Where("LOWER(name) = ?", strings.ToLower(name))
	if excludeID != 0 {
		query = query.Where("id <> ?", excludeID)
	}
	err := query.Count(&count).Error
	return count > 0, err
}

func (r *quickChatRepository) CreateCategory(category *entity.QuickChatCategory) error {
	return r.DB.Create(category).Error
}

func (r *quickChatRepository) SaveCategory(category *entity.QuickChatCategory) error {
	return r.DB.Save(category).Error
}

// DeleteCategory soft-deletes the Master Chat Cepat category (DROID.md
// fix-list terbaru: no hard deletes) and frees its unique name slot with the
// tombstone suffix "_deleted_on_<epoch>" (DROID.md fix-list terbaru: unique
// fields become {value}_deleted_on_{timestamp}).
func (r *quickChatRepository) DeleteCategory(id int64) error {
	return r.DB.Model(&entity.QuickChatCategory{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"name":       gorm.Expr(`name || '_deleted_on_' || (EXTRACT(EPOCH FROM NOW()))::BIGINT::TEXT`),
			"deleted_at": gorm.Expr("NOW()"),
		}).Error
}
