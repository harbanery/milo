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
	sessionID := helper.GenerateSessionID()
	module := "LIST CONVERSATIONS"

	page, pageSize := helper.GetPagination(c)
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{
		"search":    c.Query("search"),
		"page":      page,
		"page_size": pageSize,
	})).Info("")

	conversations, total, err := u.Repo.FindAll(ConversationFilter{
		Search:   c.Query("search"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat percakapan")
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{
		"total": total,
		"items": len(conversations),
	})).Info("")
	return helper.OKWithMeta(c, "ok", conversations, helper.BuildMeta(page, pageSize, total))
}

// GetDetail handles GET /v1/admin/conversations/:id.
func (u *conversationUseCase) GetDetail(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "GET CONVERSATION"

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "ID percakapan tidak valid"))).Warn("")
		return fiber.NewError(fiber.StatusBadRequest, "ID percakapan tidak valid")
	}
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"id": id})).Info("")

	conversation, err := u.Repo.FindByID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusNotFound, err))).Warn("")
		return fiber.NewError(fiber.StatusNotFound, "Percakapan tidak ditemukan")
	}

	messages, err := u.Repo.FindMessages(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat pesan")
	}

	citations, err := u.Repo.FindCitationsByConversationID(id)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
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

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{
		"id":        id,
		"messages":  len(messageItems),
		"citations": len(citations),
	})).Info("")
	return helper.OK(c, "ok", ConversationDetail{
		Conversation: *conversation,
		Messages:     messageItems,
	})
}
