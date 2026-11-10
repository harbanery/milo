package category

import "github.com/google/uuid"

type CreateCategoryRequest struct {
	Code         string `json:"code"`
	Name         string `json:"name" validate:"required"`
	ContactName  string `json:"contact_name"`
	Phone        string `json:"phone"`
	ServiceHours string `json:"service_hours"`
	Description  string `json:"description"`
	Status       string `json:"status"`
	Color        string `json:"color"`
	Icon         string `json:"icon"`
	IsDefault    bool   `json:"is_default"`
}

type UpdateCategoryRequest struct {
	Code         *string `json:"code"`
	Name         *string `json:"name"`
	ContactName  *string `json:"contact_name"`
	Phone        *string `json:"phone"`
	ServiceHours *string `json:"service_hours"`
	Description  *string `json:"description"`
	Status       *string `json:"status"`
	Color        *string `json:"color"`
	Icon         *string `json:"icon"`
	IsDefault    *bool   `json:"is_default"`
}

type CategoryFilter struct {
	Page     int64
	PageSize int64
}

// ContactCard is the public contact representation for the portal.
type ContactCard struct {
	ID           uuid.UUID `json:"id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	ContactName  string    `json:"contact_name"`
	Description  string    `json:"description"`
	Phone        string    `json:"phone"`
	ServiceHours string    `json:"service_hours"`
	Color        string    `json:"color"`
	Icon         string    `json:"icon"`
	IsDefault    bool      `json:"is_default"`
}
