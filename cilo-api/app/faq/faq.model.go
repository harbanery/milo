package faq

import (
	"github.com/cilo-chatbot/cilo-api/entity"
)

type FaqData struct {
	entity.Faq
	CategoryName *string `json:"category_name"`
}

type CreateFaqRequest struct {
	Question   string `json:"question" validate:"required"`
	Answer     string `json:"answer" validate:"required"`
	CategoryID string `json:"category_id"`
	Status     string `json:"status"`
}

type UpdateFaqRequest struct {
	Question   *string `json:"question"`
	Answer     *string `json:"answer"`
	CategoryID *string `json:"category_id"`
	Status     *string `json:"status"`
}

type FaqFilter struct {
	Search   string
	Status   string
	Page     int64
	PageSize int64
}
