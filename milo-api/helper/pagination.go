package helper

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
)

// Meta is the standard pagination metadata nested inside data on paginated
// endpoints: {"page", "page_size", "total", "total_pages"} (DROID.md
// fix-list: kembali ke penamaan semula).
type Meta struct {
	Page       int64 `json:"page"`
	PageSize   int64 `json:"page_size"`
	Total      int64 `json:"total"`
	TotalPages int64 `json:"total_pages"`
}

// GetPagination reads the 1-based `page` query param; the page size comes
// from system_settings (DROID.md fix-list: page_size tidak lagi diambil dari
// params karena sudah tersedia di settings), injected per request by the
// setting middleware and clamped to 1..100.
func GetPagination(c *fiber.Ctx) (page int64, pageSize int64) {
	page, err := strconv.ParseInt(c.Query("page", "1"), 10, 64)
	if err != nil || page < 1 {
		page = 1
	}

	pageSize = int64(GetAppSettings(c).PageSize)
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}

	return page, pageSize
}

// PaginationOffset returns the SQL offset for the given page.
func PaginationOffset(page int64, pageSize int64) int {
	return int((page - 1) * pageSize)
}

// BuildMeta creates pagination metadata.
func BuildMeta(page int64, pageSize int64, total int64) Meta {
	totalPages := int64(0)
	if pageSize > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	return Meta{
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
	}
}
