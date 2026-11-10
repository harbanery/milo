package chat

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

type ChatRepository interface {
	FindConversationByID(id uuid.UUID) (*entity.Conversation, error)
	CreateConversation(conversation *entity.Conversation) error
	UpdateConversationStats(id uuid.UUID, addMessages int, lastAt time.Time) error

	CreateMessage(message *entity.Message) error
	UpdateMessageAnswered(id uuid.UUID, answered bool) error
	FindMessageByID(id uuid.UUID) (*entity.Message, error)
	ListMessages(conversationID uuid.UUID) ([]entity.Message, error)

	CreateCitations(citations []entity.Citation) error
	ListCitationsByMessageIDs(messageIDs []uuid.UUID) ([]entity.Citation, error)

	VectorSearch(embedding pgvector.Vector, limit int) ([]VectorResult, error)
	SearchFAQs(keyword string, limit int) ([]entity.Faq, error)
	FindContactCategory() (*entity.Category, error)

	// FindActiveQuickChatByShortcut resolves an instant-reply command
	// (DROID.md flowchart step A.2); returns gorm.ErrRecordNotFound when
	// no active quick chat uses the shortcut.
	FindActiveQuickChatByShortcut(shortcut string) (*entity.QuickChat, error)
	// IncrementQuickChatUsage bumps usage_count after a shortcut reply.
	IncrementQuickChatUsage(id uuid.UUID) error
	// ListActiveQuickChats returns active quick chats ordered by sort_order
	// (used by the welcome endpoint, DROID.md new-conversation flow).
	ListActiveQuickChats() ([]entity.QuickChat, error)

	ListUserConversations(userID uuid.UUID, limit int) ([]entity.Conversation, error)

	FindFeedbacksByMessageIDs(messageIDs []uuid.UUID) ([]entity.Feedback, error)
	FindFeedbackByMessageID(messageID uuid.UUID) (*entity.Feedback, error)
	CreateFeedback(feedback *entity.Feedback) error
	UpdateFeedbackRating(id uuid.UUID, rating string) error

	// User lookups shared by the portal (internal token) and mobile
	// (external C-Office token, DROID.md) identity resolution.
	FindUserByID(id uuid.UUID) (*entity.User, error)
	FindUserByNIK(nik string) (*entity.User, error)
	FindUserByEmail(email string) (*entity.User, error)
	SaveUser(user *entity.User) error
}

type chatRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewChatRepository(log *logrus.Logger, db *gorm.DB) ChatRepository {
	return &chatRepository{
		Log: log,
		DB:  db,
	}
}

func (r *chatRepository) FindConversationByID(id uuid.UUID) (*entity.Conversation, error) {
	conversation := new(entity.Conversation)
	err := r.DB.Where("id = ?", id).First(conversation).Error
	if err != nil {
		return nil, err
	}
	return conversation, nil
}

func (r *chatRepository) CreateConversation(conversation *entity.Conversation) error {
	return r.DB.Create(conversation).Error
}

func (r *chatRepository) UpdateConversationStats(id uuid.UUID, addMessages int, lastAt time.Time) error {
	return r.DB.Model(&entity.Conversation{}).Where("id = ?", id).Updates(map[string]any{
		"message_count":   gorm.Expr("message_count + ?", addMessages),
		"last_message_at": lastAt,
		"updated_at":      lastAt,
	}).Error
}

func (r *chatRepository) CreateMessage(message *entity.Message) error {
	return r.DB.Create(message).Error
}

func (r *chatRepository) UpdateMessageAnswered(id uuid.UUID, answered bool) error {
	return r.DB.Model(&entity.Message{}).Where("id = ?", id).Update("answered", answered).Error
}

func (r *chatRepository) FindMessageByID(id uuid.UUID) (*entity.Message, error) {
	message := new(entity.Message)
	err := r.DB.Where("id = ?", id).First(message).Error
	if err != nil {
		return nil, err
	}
	return message, nil
}

func (r *chatRepository) ListMessages(conversationID uuid.UUID) ([]entity.Message, error) {
	messages := []entity.Message{}
	err := r.DB.Where("conversation_id = ?", conversationID).Order("created_at ASC").Find(&messages).Error
	return messages, err
}

func (r *chatRepository) CreateCitations(citations []entity.Citation) error {
	if len(citations) == 0 {
		return nil
	}
	return r.DB.Create(&citations).Error
}

func (r *chatRepository) ListCitationsByMessageIDs(messageIDs []uuid.UUID) ([]entity.Citation, error) {
	citations := []entity.Citation{}
	if len(messageIDs) == 0 {
		return citations, nil
	}
	err := r.DB.Where("message_id IN ?", messageIDs).Order("created_at ASC").Find(&citations).Error
	return citations, err
}

func (r *chatRepository) VectorSearch(embedding pgvector.Vector, limit int) ([]VectorResult, error) {
	results := []VectorResult{}
	err := r.DB.Raw(`
		SELECT c.id, c.document_id, c.chunk_index, c.content,
		       d.title AS document_title, d.file_url AS document_url,
		       1 - (e.embedding <=> ?) AS score
		FROM cilo.document_chunks c
		JOIN cilo.chunk_embeddings e ON e.chunk_id = c.id
		JOIN cilo.documents d ON d.id = c.document_id
		WHERE d.index_status = 'indexed'
		ORDER BY e.embedding <=> ?
		LIMIT ?`, embedding, embedding, limit).Scan(&results).Error
	return results, err
}

func (r *chatRepository) SearchFAQs(keyword string, limit int) ([]entity.Faq, error) {
	faqs := []entity.Faq{}
	pattern := "%" + helper.EscapeLike(keyword) + "%"
	err := r.DB.
		Where("status = ? AND (question ILIKE ? OR answer ILIKE ?)", "active", pattern, pattern).
		Limit(limit).
		Find(&faqs).Error
	return faqs, err
}

func (r *chatRepository) FindContactCategory() (*entity.Category, error) {
	category := new(entity.Category)

	err := r.DB.
		Where("status = ? AND name ILIKE ?", "active", "%hrd%").
		Order("name ASC").
		First(category).Error
	if err == nil {
		return category, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	err = r.DB.
		Where("status = ? AND phone <> ''", "active").
		Order("name ASC").
		First(category).Error
	if err != nil {
		return nil, err
	}
	return category, nil
}

func (r *chatRepository) FindActiveQuickChatByShortcut(shortcut string) (*entity.QuickChat, error) {
	quickChat := new(entity.QuickChat)
	err := r.DB.
		Where("status = ? AND LOWER(shortcut) = ?", "active", strings.ToLower(strings.TrimSpace(shortcut))).
		First(quickChat).Error
	if err != nil {
		return nil, err
	}
	return quickChat, nil
}

func (r *chatRepository) IncrementQuickChatUsage(id uuid.UUID) error {
	return r.DB.Model(&entity.QuickChat{}).
		Where("id = ?", id).
		Update("usage_count", gorm.Expr("usage_count + 1")).Error
}

func (r *chatRepository) ListActiveQuickChats() ([]entity.QuickChat, error) {
	quickChats := []entity.QuickChat{}
	err := r.DB.Where("status = ?", "active").Order("sort_order ASC").Find(&quickChats).Error
	return quickChats, err
}

func (r *chatRepository) ListUserConversations(userID uuid.UUID, limit int) ([]entity.Conversation, error) {
	conversations := []entity.Conversation{}
	err := r.DB.
		Where("user_id = ?", userID).
		Order("COALESCE(last_message_at, updated_at) DESC").
		Limit(limit).
		Find(&conversations).Error
	return conversations, err
}

func (r *chatRepository) FindFeedbacksByMessageIDs(messageIDs []uuid.UUID) ([]entity.Feedback, error) {
	feedbacks := []entity.Feedback{}
	if len(messageIDs) == 0 {
		return feedbacks, nil
	}
	err := r.DB.Where("message_id IN ?", messageIDs).Find(&feedbacks).Error
	return feedbacks, err
}

func (r *chatRepository) FindFeedbackByMessageID(messageID uuid.UUID) (*entity.Feedback, error) {
	feedback := new(entity.Feedback)
	err := r.DB.Where("message_id = ?", messageID).First(feedback).Error
	if err != nil {
		return nil, err
	}
	return feedback, nil
}

func (r *chatRepository) CreateFeedback(feedback *entity.Feedback) error {
	return r.DB.Create(feedback).Error
}

func (r *chatRepository) UpdateFeedbackRating(id uuid.UUID, rating string) error {
	return r.DB.Model(&entity.Feedback{}).Where("id = ?", id).Update("rating", rating).Error
}

func (r *chatRepository) FindUserByID(id uuid.UUID) (*entity.User, error) {
	user := new(entity.User)
	if err := r.DB.Where("id = ?", id).First(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

func (r *chatRepository) FindUserByNIK(nik string) (*entity.User, error) {
	user := new(entity.User)
	if err := r.DB.Where("nik = ?", nik).First(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

func (r *chatRepository) FindUserByEmail(email string) (*entity.User, error) {
	user := new(entity.User)
	if err := r.DB.Where("email = ?", email).First(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

func (r *chatRepository) SaveUser(user *entity.User) error {
	return r.DB.Save(user).Error
}
