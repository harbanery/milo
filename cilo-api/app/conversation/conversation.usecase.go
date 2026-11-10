package conversation

import (
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"github.com/cilo-chatbot/cilo-api/helper"
)

type ConversationUseCase interface {
	List(c *fiber.Ctx) error
	GetDetail(c *fiber.Ctx) error
}

type conversationUseCase struct {
	Log  *logrus.Logger
	Repo ConversationRepository
}

func NewConversationUseCase(log *logrus.Logger, repo ConversationRepository) ConversationUseCase {
	return &conversationUseCase{
		Log:  log,
		Repo: repo,
	}
}

// List handles GET /v1/admin/conversations.
func (u *conversationUseCase) List(c *fiber.Ctx) error {
	page, pageSize := helper.GetPagination(c)

	conversations, total, err := u.Repo.FindAll(ConversationFilter{
		Search:   c.Query("search"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		u.Log.Errorf("failed to list conversations: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat percakapan")
	}

	return helper.OKWithMeta(c, "ok", conversations, helper.BuildMeta(page, pageSize, total))
}

// GetDetail handles GET /v1/admin/conversations/:id.
func (u *conversationUseCase) GetDetail(c *fiber.Ctx) error {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID percakapan tidak valid")
	}

	conversation, err := u.Repo.FindByID(id)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Percakapan tidak ditemukan")
	}

	messages, err := u.Repo.FindMessages(id)
	if err != nil {
		u.Log.Errorf("failed to load messages for conversation %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat pesan")
	}

	citations, err := u.Repo.FindCitationsByConversationID(id)
	if err != nil {
		u.Log.Errorf("failed to load citations for conversation %s: %v", id, err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat sitasi")
	}

	citationsByMessage := map[uuid.UUID][]CitationItem{}
	for _, citation := range citations {
		sourceType := "document"
		sourceID := ""
		if citation.ChunkID != nil {
			sourceType = "document"
			sourceID = citation.ChunkID.String()
		} else if citation.FaqID != nil {
			sourceType = "faq"
			sourceID = citation.FaqID.String()
		}

		citationsByMessage[citation.MessageID] = append(citationsByMessage[citation.MessageID], CitationItem{
			SourceType:      sourceType,
			SourceID:        sourceID,
			DocumentTitle:   citation.DocumentTitle,
			DocumentVersion: citation.DocumentVersion,
			PageNumber:      citation.PageNumber,
			Bab:             citation.Bab,
			Pasal:           citation.Pasal,
			Snippet:         citation.Snippet,
			Position:        citation.Position,
		})
	}

	messageItems := make([]MessageWithCitations, 0, len(messages))
	for _, message := range messages {
		items := citationsByMessage[message.ID]
		if items == nil {
			items = []CitationItem{}
		}
		messageItems = append(messageItems, MessageWithCitations{
			Message:   message,
			Citations: items,
		})
	}

	return helper.OK(c, "ok", ConversationDetail{
		Conversation: *conversation,
		Messages:     messageItems,
	})
}
