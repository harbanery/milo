package conversation

import (
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

type ConversationRepository interface {
	FindAll(filter ConversationFilter) ([]ConversationData, int64, error)
	FindByID(id uuid.UUID) (*ConversationData, error)
	FindMessages(conversationID uuid.UUID) ([]entity.Message, error)
	FindCitationsByConversationID(conversationID uuid.UUID) ([]entity.Citation, error)
}

type conversationRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewConversationRepository(log *logrus.Logger, db *gorm.DB) ConversationRepository {
	return &conversationRepository{
		Log: log,
		DB:  db,
	}
}

func (r *conversationRepository) FindAll(filter ConversationFilter) ([]ConversationData, int64, error) {
	base := r.DB.Table("cilo.conversations").
		Joins("LEFT JOIN cilo.users ON cilo.users.id = cilo.conversations.user_id")
	if filter.Search != "" {
		like := "%" + helper.EscapeLike(filter.Search) + "%"
		base = base.Where(
			"cilo.conversations.title ILIKE ? OR cilo.users.email ILIKE ? OR cilo.users.name ILIKE ?",
			like, like, like,
		)
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	conversations := []ConversationData{}
	err := base.
		Select("cilo.conversations.*, cilo.users.name AS user_name, cilo.users.email AS user_email").
		Order("COALESCE(cilo.conversations.last_message_at, cilo.conversations.updated_at) DESC").
		Offset(helper.PaginationOffset(filter.Page, filter.PageSize)).
		Limit(int(filter.PageSize)).
		Scan(&conversations).Error
	if err != nil {
		return nil, 0, err
	}

	return conversations, total, nil
}

func (r *conversationRepository) FindByID(id uuid.UUID) (*ConversationData, error) {
	conversation := new(ConversationData)
	err := r.DB.
		Table("cilo.conversations").
		Select("cilo.conversations.*, cilo.users.name AS user_name, cilo.users.email AS user_email").
		Joins("LEFT JOIN cilo.users ON cilo.users.id = cilo.conversations.user_id").
		Where("cilo.conversations.id = ?", id).
		First(conversation).Error
	if err != nil {
		return nil, err
	}
	return conversation, nil
}

func (r *conversationRepository) FindMessages(conversationID uuid.UUID) ([]entity.Message, error) {
	messages := []entity.Message{}
	err := r.DB.Where("conversation_id = ?", conversationID).Order("created_at ASC").Find(&messages).Error
	return messages, err
}

func (r *conversationRepository) FindCitationsByConversationID(conversationID uuid.UUID) ([]entity.Citation, error) {
	citations := []entity.Citation{}
	err := r.DB.Where("conversation_id = ?", conversationID).Order("created_at ASC").Find(&citations).Error
	return citations, err
}
