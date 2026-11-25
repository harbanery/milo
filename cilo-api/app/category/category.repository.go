package category

import (
	"strconv"
	"strings"

	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

type CategoryRepository interface {
	FindAll(filter CategoryFilter) ([]entity.Category, int64, error)
	FindByID(id int64) (*entity.Category, error)
	ExistsByName(name string, excludeID int64) (bool, error)
	ExistsByCode(code string, excludeID int64) (bool, error)
	CountDocuments(categoryID int64) (int64, error)
	CountFaqs(categoryID int64) (int64, error)
	NextCode() (string, error)
	Create(category *entity.Category) error
	Save(category *entity.Category) error
	Delete(id int64) error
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

func (r *categoryRepository) FindByID(id int64) (*entity.Category, error) {
	category := new(entity.Category)
	err := r.DB.Where("id = ?", id).First(category).Error
	if err != nil {
		return nil, err
	}
	return category, nil
}

func (r *categoryRepository) ExistsByName(name string, excludeID int64) (bool, error) {
	query := r.DB.Model(&entity.Category{}).Where("LOWER(name) = ?", name)
	if excludeID != 0 {
		query = query.Where("id <> ?", excludeID)
	}
	var count int64
	err := query.Count(&count).Error
	return count > 0, err
}

func (r *categoryRepository) ExistsByCode(code string, excludeID int64) (bool, error) {
	query := r.DB.Model(&entity.Category{}).Where("LOWER(code) = ?", code)
	if excludeID != 0 {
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

func (r *categoryRepository) CountDocuments(categoryID int64) (int64, error) {
	var count int64
	err := r.DB.Model(&entity.Document{}).Where("category_id = ?", categoryID).Count(&count).Error
	return count, err
}

func (r *categoryRepository) CountFaqs(categoryID int64) (int64, error) {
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

// Delete soft-deletes the category (DROID.md fix-list terbaru: deleted_at on
// every table — no hard deletes) while freeing its unique slots so a fresh
// category can reuse them: every unique field keeps its value and gains the
// tombstone suffix "_deleted_on_<epoch>" (DROID.md fix-list terbaru: unique
// fields become {value}_deleted_on_{timestamp}); code stays filled, never
// nulled or emptied.
func (r *categoryRepository) Delete(id int64) error {
	return r.DB.Model(&entity.Category{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"name":       gorm.Expr(`name || '_deleted_on_' || (EXTRACT(EPOCH FROM NOW()))::BIGINT::TEXT`),
			"code":       gorm.Expr(`code || '_deleted_on_' || (EXTRACT(EPOCH FROM NOW()))::BIGINT::TEXT`),
			"updated_at": gorm.Expr("NOW()"),
			"deleted_at": gorm.Expr("NOW()"),
		}).Error
}

func (r *categoryRepository) ListActiveContacts() ([]entity.Category, error) {
	categories := []entity.Category{}
	// DROID.md fix-list terbaru: a master category whose name carries a
	// tombstone marker ("[_deleted_at_]"/_deleted_on_) never shows a
	// contact card even if deleted_at is somehow clear.
	markerWhere, markerArgs := helper.SoftDeleteMarkerWhere("name")
	err := r.DB.Where("status = ?", entity.CategoryActive).
		Where(markerWhere, markerArgs...).
		Order("name ASC").Find(&categories).Error
	return categories, err
}
