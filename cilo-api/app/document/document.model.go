package document

import (
	"github.com/google/uuid"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// DocumentData is a document row plus the joined category name.
type DocumentData struct {
	entity.Document
	CategoryName *string `json:"category_name"`
}

type CreateDocumentRequest struct {
	Title       string
	CategoryID  string
	Version     string
	Description string
}

type UpdateDocumentRequest struct {
	Title       *string `json:"title"`
	CategoryID  *string `json:"category_id"`
	Version     *string `json:"version"`
	Description *string `json:"description"`
}

type DocumentFilter struct {
	Search     string
	CategoryID *uuid.UUID
	Status     string
	Page       int64
	PageSize   int64
}

// IngestJob is the payload pushed to the Redis queue:ingest list.
type IngestJob struct {
	DocumentID string `json:"document_id"`
	Action     string `json:"action"`
}
