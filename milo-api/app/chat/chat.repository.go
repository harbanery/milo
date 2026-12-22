package chat

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/milo-chatbot/milo-api/entity"
	"github.com/milo-chatbot/milo-api/helper"
)

type ChatRepository interface {
	FindConversationByID(id int64) (*entity.Conversation, error)
	CreateConversation(conversation *entity.Conversation) error
	NextConversationCode() (string, error)
	UpdateConversationStats(id int64, addMessages int, answered bool) error
	// UpdateConversationTopic stores the once-generated opening-discussion
	// label (DROID.md fix-list: history message = pembahasan awal, bukan
	// kategori).
	UpdateConversationTopic(id int64, topic string) error
	// UpdateConversationCategory records the discussed knowledge category of
	// the latest cited answer (DROID.md fix-list: history title = kategori
	// yang sedang dibahas).
	UpdateConversationCategory(id int64, categoryID int64) error

	CreateMessage(message *entity.Message) error
	MarkUserMessageUnanswered(id int64, unanswered bool) error
	FindMessageByID(id int64) (*entity.Message, error)
	// LatestMessages returns the newest `limit` messages of a conversation in
	// ascending order — the first window of the cursor-paginated detail
	// listing (DROID.md item 2: without a last_message_id cursor the 10
	// newest messages load).
	LatestMessages(conversationID int64, limit int) ([]entity.Message, error)
	// ListMessagesBefore returns up to `limit` messages strictly older than
	// the (created_at, id) anchor pair, as one ascending window directly
	// preceding it (DROID.md item 2: cursor pagination via the optional
	// last_message_id param keeps the window stable while new messages
	// arrive).
	ListMessagesBefore(conversationID int64, before time.Time, beforeID int64, limit int) ([]entity.Message, error)
	CountMessages(conversationID int64) (int64, error)
	// CountMessagesBefore counts messages strictly older than the anchor —
	// zero means the window reaches the transcript start (welcome prepend,
	// DROID.md conversations item 2).
	CountMessagesBefore(conversationID int64, before time.Time, beforeID int64) (int64, error)
	// ConversationHasCitations reports whether any stored message of the
	// conversation already carries citations (DROID.md chat item 3: after a
	// cited reply, later out-of-context fallbacks stop attaching citations).
	ConversationHasCitations(conversationID int64) (bool, error)
	// LastCitationsByConversation returns the citations of the
	// conversation's most recent message that carries any (DROID.md
	// fix-list terbaru !IMPORTANT: a follow-up file request must send the
	// documents & citations of the PREVIOUS message, not a fresh
	// retrieval).
	LastCitationsByConversation(conversationID int64) ([]entity.MessageCitation, error)
	// CitationSourceMessage returns the BOT message that carries the
	// conversation's most recent citations (docs/my_concern_sitasi.md
	// Langkah 3): its stored text decides WHICH of those citation rows a
	// follow-up file request replays — only the positions the message's
	// own [n] markers reference. Same newest-first ordering as
	// LastCitationsByConversation; nil when the conversation has no cited
	// message yet.
	CitationSourceMessage(conversationID int64) (*entity.Message, error)

	CreateCitations(citations []entity.MessageCitation) error
	ListCitationsByMessageIDs(messageIDs []int64) ([]entity.MessageCitation, error)

	// FaqAnswersByIDs maps FAQ ids to their current answer text — the
	// runtime snippet fill for legacy FAQ citations whose frozen snippet is
	// empty (docs/my_concern.md §3.6 P7). Read-only, no schema change.
	FaqAnswersByIDs(faqIDs []int64) (map[int64]string, error)

	// SaveFeedback upserts the helpful/not-helpful rating of a BOT message
	// (DROID.md fix-list: fitur feedback; one row per message — a second
	// vote updates the rating instead of failing).
	SaveFeedback(feedback *entity.Feedback) error
	// ListFeedbacksByMessageIDs maps each rated BOT message id to its stored
	// feedback, so history replay knows an answer was already rated.
	ListFeedbacksByMessageIDs(messageIDs []int64) (map[int64]entity.Feedback, error)

	// FindProvenAnswer looks up a previously delivered, citation-backed
	// answer whose preceding USER message normalizes to the same question
	// (DROID.md fix-list: "saat user lain mengirimkan keyword yang sama,
	// maka akan terjawab setidaknya sama"). Only answered RAG turns whose
	// document citations still resolve to an AKTIF, non-deleted document
	// qualify; the newest match wins.
	FindProvenAnswer(question string) (*ProvenAnswerRow, error)

	VectorSearch(embedding pgvector.Vector, limit int) ([]VectorResult, error)
	// SearchDocumentChunks is the keyword rescue for document retrieval
	// (DROID.md fix-list: citation dokumen belum akurat): when the vector
	// search lands nothing above the threshold, chunks of AKTIF documents
	// whose content or title literally contains one of the question terms
	// are still candidates. Score stays 0 here — the caller re-uses the
	// real vector score when the chunk also appears in the vector results.
	SearchDocumentChunks(terms []string, limit int) ([]VectorResult, error)
	// FaqVectorSearch finds the closest embedded FAQs restricted to the
	// given statuses (DROID.md chat item 1): AKTIF + PERLU_TINJAUAN are
	// searched — a reviewed FAQ answers alone, a needs-review FAQ is backed
	// by a document chunk — while NONAKTIF FAQs are never searched so the
	// citations come fully from documents.
	FaqVectorSearch(embedding pgvector.Vector, limit int, statuses ...string) ([]FaqVectorResult, error)
	SearchFAQs(keyword string, limit int) ([]FaqVectorResult, error)
	FindContactCategory() (*entity.Category, error)

	FindActiveQuickChatByShortcut(shortcut string) (*entity.QuickChat, error)
	// FindActiveQuickChatByMatch finds an active quick chat whose title,
	// message (question text) or shortcut equals the given text,
	// case-insensitively. Used to link an opening message to the quick chat
	// it came from (DROID.md: chips send the TITLE when picked, while typed
	// text may be the message or the "/shortcut"; item 11 titles the history
	// by the quick-chat category).
	FindActiveQuickChatByMatch(text string) (*entity.QuickChat, error)
	IncrementQuickChatUsage(id int64) error
	// ListRankedQuickChats returns every AKTIF quick chat ordered by
	// usage_count (DROID.md fix-list terbaru: "diurutkan berdasarkan usage
	// count terbanyak"), then age for a stable order. The usecase slices the
	// display limit.
	ListRankedQuickChats() ([]entity.QuickChat, error)
	// ListRankedQuickChatCategories returns the Master Chat Cepat
	// categories ordered by their canonical sort order (DROID.md fix-list
	// terbaru: "diurutkan berdasarkan sort order di quick chat categories")
	// — (sort_order, name).
	ListRankedQuickChatCategories() ([]entity.QuickChatCategory, error)
	// FindQuickChatCategoryByName loads one Master Chat Cepat category by its
	// exact name, case-insensitively (DROID.md conversations item 1: picking
	// a category chip sends the category NAME through POST /v1/chat).
	FindQuickChatCategoryByName(name string) (*entity.QuickChatCategory, error)
	// ListRankedQuickChatsByCategoryID returns the AKTIF quick chats of one
	// Master Chat Cepat category in the SAME usage_count ranking as
	// ListRankedQuickChats (DROID.md fix-list terbaru: "diurutkan berdasarkan
	// usage count terbanyak") — the topic reply chips.
	ListRankedQuickChatsByCategoryID(categoryID int64) ([]entity.QuickChat, error)
	// ListActiveQuickChatsByTagMatch returns active quick chats whose Master
	// Chat Cepat tag (quick_chat_categories.name) matches the given category
	// name. quick_chats.category_id references quick_chat_categories, NOT
	// categories, so the two are linked by name.
	ListActiveQuickChatsByTagMatch(categoryName string) ([]entity.QuickChat, error)
	FindCategoryByID(id int64) (*entity.Category, error)

	ListUserConversations(nik string, limit int, offset int, search string) ([]entity.Conversation, error)
	CountUserConversations(nik string, search string) (int64, error)
	// DeleteConversation removes a conversation and its messages (cascade)
	// so the user can clear their history (DROID.md).
	DeleteConversation(id int64) error
	// FirstUserMessages returns the opening USER message context of each
	// conversation (text + quick-chat title/category, DROID.md item 11) —
	// the quick-chat CATEGORY becomes the history title and the message text
	// (or quick-chat name for shortcuts) becomes the new `message` key.
	FirstUserMessages(conversationIDs []int64) (map[int64]FirstUserMessage, error)
	// DocumentRefsByChunkIDs maps each chunk id to its document's LIVE
	// metadata (download URL, file name, mime) so replayed citations keep a
	// working "Buka dokumen" link (DROID.md item 3: the URL is not frozen
	// in message_citations) AND carry the complete file name + type
	// (DROID.md fix-list terbaru: "nama file/dokumen harus lengkap" +
	// "tipe dokumennya tolong tampilkan di response baik pdf, pptx atau
	// txt") even for rows persisted before those fields existed.
	DocumentRefsByChunkIDs(chunkIDs []int64) (map[int64]DocumentRef, error)
}

// DocumentRef is the live document metadata a replayed citation resolves
// from its chunk: the current download URL plus the file name and mime
// behind the "nama file/dokumen harus lengkap" + document-type rules.
type DocumentRef struct {
	FileURL  string
	FileName string
	MimeType string
}

type chatRepository struct {
	DB *gorm.DB
}

func NewChatRepository(db *gorm.DB) ChatRepository {
	return &chatRepository{
		DB: db,
	}
}

func (r *chatRepository) FindConversationByID(id int64) (*entity.Conversation, error) {
	conversation := new(entity.Conversation)
	err := r.DB.Where("id = ?", id).First(conversation).Error
	if err != nil {
		return nil, err
	}
	return conversation, nil
}

func (r *chatRepository) CreateConversation(conversation *entity.Conversation) error {
	if conversation.Code == "" {
		code, err := r.NextConversationCode()
		if err != nil {
			return err
		}
		conversation.Code = code
	}
	now := time.Now()
	if conversation.StartedAt == nil {
		conversation.StartedAt = &now
	}
	// Two concurrent creates can derive the same code; retry with the next
	// free sequence instead of failing the request (unique index rejects
	// the duplicate, the loop then continues past it).
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		lastErr = r.DB.Create(conversation).Error
		if lastErr == nil {
			return nil
		}
		if !strings.Contains(lastErr.Error(), "conversations_code_unique") {
			return lastErr
		}
		code, err := r.NextConversationCode()
		if err != nil {
			return err
		}
		conversation.Code = code
	}
	return lastErr
}

// NextConversationCode returns the next sequential code (CB-00001, CB-00002, ...).
// It is derived from MAX(code), not COUNT(*): deleted conversations shrink the
// count and a count-based code would collide with an existing row.
func (r *chatRepository) NextConversationCode() (string, error) {
	var lastCode string
	// Zero-padded codes sort lexicographically == numerically.
	if err := r.DB.Model(&entity.Conversation{}).
		Select("COALESCE(MAX(code), '')").
		Where("code <> ''").
		Scan(&lastCode).Error; err != nil {
		return "", err
	}
	next := int64(1)
	if seq, err := strconv.ParseInt(strings.TrimPrefix(lastCode, "CB-"), 10, 64); err == nil && seq > 0 {
		next = seq + 1
	}
	return "CB-" + padSequence(next, 5), nil
}

func (r *chatRepository) UpdateConversationStats(id int64, addMessages int, answered bool) error {
	status := entity.ConversationUnanswered
	if answered {
		status = entity.ConversationAnswered
	}
	return r.DB.Model(&entity.Conversation{}).Where("id = ?", id).Updates(map[string]any{
		"total_messages": gorm.Expr("total_messages + ?", addMessages),
		"status":         status,
	}).Error
}

// UpdateConversationTopic stores the once-generated opening-discussion label
// (DROID.md fix-list history conversations: message = pembahasan awal).
func (r *chatRepository) UpdateConversationTopic(id int64, topic string) error {
	return r.DB.Model(&entity.Conversation{}).Where("id = ?", id).
		Update("topic", topic).Error
}

// UpdateConversationCategory records the discussed knowledge category of the
// latest cited answer (DROID.md fix-list: history title = kategori yang
// sedang dibahas). The latest cited category wins.
func (r *chatRepository) UpdateConversationCategory(id int64, categoryID int64) error {
	return r.DB.Model(&entity.Conversation{}).Where("id = ?", id).
		Update("category_id", categoryID).Error
}

func (r *chatRepository) CreateMessage(message *entity.Message) error {
	return r.DB.Create(message).Error
}

func (r *chatRepository) MarkUserMessageUnanswered(id int64, unanswered bool) error {
	return r.DB.Model(&entity.Message{}).Where("id = ?", id).Update("unanswered", unanswered).Error
}

func (r *chatRepository) FindMessageByID(id int64) (*entity.Message, error) {
	message := new(entity.Message)
	err := r.DB.Where("id = ?", id).First(message).Error
	if err != nil {
		return nil, err
	}
	return message, nil
}

// LatestMessages returns the newest `limit` messages of a conversation,
// newest-first from the database then reversed to ascending — the first
// window of the cursor-paginated detail listing (DROID.md item 2: an empty
// last_message_id cursor loads the 10 newest messages).
func (r *chatRepository) LatestMessages(conversationID int64, limit int) ([]entity.Message, error) {
	messages := []entity.Message{}
	if limit <= 0 {
		return messages, nil
	}
	err := r.DB.
		Where("conversation_id = ?", conversationID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&messages).Error
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return messages, err
}

func (r *chatRepository) CountMessages(conversationID int64) (int64, error) {
	var count int64
	err := r.DB.Model(&entity.Message{}).Where("conversation_id = ?", conversationID).Count(&count).Error
	return count, err
}

// CountMessagesBefore counts the messages strictly older than the
// (created_at, id) anchor — when zero, the loaded window reaches the start
// of the transcript and the synthetic welcome is prepended (DROID.md
// conversations item 2).
func (r *chatRepository) CountMessagesBefore(conversationID int64, before time.Time, beforeID int64) (int64, error) {
	var count int64
	err := r.DB.Model(&entity.Message{}).
		Where(
			"conversation_id = ? AND (created_at < ? OR (created_at = ? AND id < ?))",
			conversationID, before, before, beforeID,
		).
		Count(&count).Error
	return count, err
}

// ConversationHasCitations reports whether any message of the conversation
// already produced citations (DROID.md chat item 3).
func (r *chatRepository) ConversationHasCitations(conversationID int64) (bool, error) {
	var count int64
	err := r.DB.Raw(`
		SELECT COUNT(*)
		FROM milo.message_citations mc
		JOIN milo.messages m ON m.id = mc.message_id
		WHERE m.conversation_id = ?
		  AND m.deleted_at IS NULL
		  AND mc.deleted_at IS NULL`, conversationID).
		Scan(&count).Error
	return count > 0, err
}

// LastCitationsByConversation returns the citations of the conversation's
// most recent message that carries any (DROID.md fix-list terbaru
// !IMPORTANT: "masih mengirimkan dokumen & sitasi yang tidak sesuai dengan
// message sebelumnya, tolong diperbaiki") — a follow-up file request
// ("kirim file-nya") replays exactly these stored rows instead of a fresh
// retrieval, so the delivered documents match the previous message. Rows
// keep their stored position order.
func (r *chatRepository) LastCitationsByConversation(conversationID int64) ([]entity.MessageCitation, error) {
	citations := []entity.MessageCitation{}
	err := r.DB.Raw(`
		SELECT mc.*
		FROM milo.message_citations mc
		WHERE mc.deleted_at IS NULL
		  AND mc.message_id = (
			SELECT m.id
			FROM milo.messages m
			JOIN milo.message_citations mc2 ON mc2.message_id = m.id AND mc2.deleted_at IS NULL
			WHERE m.conversation_id = ?
			  AND m.deleted_at IS NULL
			ORDER BY m.created_at DESC, m.id DESC
			LIMIT 1)
		ORDER BY mc.position ASC`, conversationID).
		Scan(&citations).Error
	return citations, err
}

// CitationSourceMessage loads the BOT message whose citations
// LastCitationsByConversation returns (docs/my_concern_sitasi.md Langkah
// 3): the replay of a follow-up file request narrows the stored citation
// rows by the [n] markers of THIS text, so only the documents the
// previous answer actually discussed are re-sent. The subquery mirrors
// LastCitationsByConversation's newest-first ordering (created_at DESC,
// id DESC) so the two always agree on the anchor message.
func (r *chatRepository) CitationSourceMessage(conversationID int64) (*entity.Message, error) {
	message := new(entity.Message)
	err := r.DB.Raw(`
		SELECT m.*
		FROM milo.messages m
		WHERE m.deleted_at IS NULL
		  AND m.conversation_id = ?
		  AND EXISTS (SELECT 1 FROM milo.message_citations mc
			WHERE mc.message_id = m.id AND mc.deleted_at IS NULL)
		ORDER BY m.created_at DESC, m.id DESC
		LIMIT 1`, conversationID).Scan(message).Error
	if err != nil {
		return nil, err
	}
	if message.ID == 0 {
		return nil, nil
	}
	return message, nil
}

// ListMessagesBefore implements the last_message_id cursor (DROID.md item 2):
// it selects the `limit` messages immediately preceding the anchor message,
// ordered newest-first then reversed to ascending, so a concurrent insert
// can never shift the window the way an OFFSET page would.
func (r *chatRepository) ListMessagesBefore(conversationID int64, before time.Time, beforeID int64, limit int) ([]entity.Message, error) {
	messages := []entity.Message{}
	if limit <= 0 {
		return messages, nil
	}
	err := r.DB.
		Where(
			"conversation_id = ? AND (created_at < ? OR (created_at = ? AND id < ?))",
			conversationID, before, before, beforeID,
		).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&messages).Error
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return messages, err
}

func (r *chatRepository) CreateCitations(citations []entity.MessageCitation) error {
	if len(citations) == 0 {
		return nil
	}
	return r.DB.Create(&citations).Error
}

func (r *chatRepository) ListCitationsByMessageIDs(messageIDs []int64) ([]entity.MessageCitation, error) {
	citations := []entity.MessageCitation{}
	if len(messageIDs) == 0 {
		return citations, nil
	}
	err := r.DB.Where("message_id IN ?", messageIDs).Order("position ASC").Find(&citations).Error
	return citations, err
}

// SaveFeedback upserts the rating of a BOT message: the unique index on
// message_id turns a second vote into an update of (nik, rating, note,
// updated_at).
func (r *chatRepository) SaveFeedback(feedback *entity.Feedback) error {
	return r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "message_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"nik", "rating", "note", "updated_at"}),
	}).Create(feedback).Error
}

func (r *chatRepository) ListFeedbacksByMessageIDs(messageIDs []int64) (map[int64]entity.Feedback, error) {
	feedbacks := map[int64]entity.Feedback{}
	if len(messageIDs) == 0 {
		return feedbacks, nil
	}
	rows := []entity.Feedback{}
	if err := r.DB.Where("message_id IN ?", messageIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		feedbacks[row.MessageID] = row
	}
	return feedbacks, nil
}

// ProvenAnswerRow is a previously delivered BOT answer eligible for replay
// across users (DROID.md fix-list: same normalized question → at least the
// same answer).
type ProvenAnswerRow struct {
	MessageID      int64   `gorm:"column:message_id"`
	ConversationID int64   `gorm:"column:conversation_id"`
	Text           string  `gorm:"column:text"`
	Source         string  `gorm:"column:source"`
	Confidence     float64 `gorm:"column:confidence"`
}

// FindProvenAnswer pairs every BOT message with the USER message that
// immediately preceded it in the same conversation, keeps the pairs whose
// question normalizes (lowercase, whitespace collapsed) to the incoming
// one, and returns the BEST answered RAG reply that still has a document
// citation resolving to an AKTIF, non-deleted document. "Best" implements
// the DROID.md fix-list "setidaknya sama atau lebih ditingkatkan
// akurasinya **bukan berdasarkan rating tapi confidence**": candidates
// rank by confidence (highest first), then newest — feedback ratings play
// no part. Contact-intent and refusal turns never qualify (unanswered /
// error are filtered here; the contact-hint texts are rejected by the
// usecase).
func (r *chatRepository) FindProvenAnswer(question string) (*ProvenAnswerRow, error) {
	var row ProvenAnswerRow
	err := r.DB.Raw(`
		SELECT bot.id AS message_id, bot.conversation_id, bot.text, bot.source,
		       COALESCE(bot.confidence, 0) AS confidence
		FROM milo.messages bot
		JOIN milo.conversations cv ON cv.id = bot.conversation_id AND cv.deleted_at IS NULL
		JOIN LATERAL (
			SELECT m.text AS question
			FROM milo.messages m
			WHERE m.conversation_id = bot.conversation_id
			  AND m.sender = 'USER'
			  AND m.deleted_at IS NULL
			  AND m.id < bot.id
			ORDER BY m.id DESC
			LIMIT 1
		) q ON TRUE
		WHERE bot.sender = 'BOT'
		  AND bot.deleted_at IS NULL
		  AND bot.unanswered = false
		  AND bot.error = false
		  AND bot.source = 'RAG'
		  AND LOWER(BTRIM(REGEXP_REPLACE(q.question, '\s+', ' ', 'g'))) =
		      LOWER(BTRIM(REGEXP_REPLACE(?, '\s+', ' ', 'g')))
		  AND EXISTS (
			SELECT 1
			FROM milo.message_citations mc
			JOIN milo.document_chunks ch ON ch.id = mc.chunk_id
			JOIN milo.documents d ON d.id = ch.document_id
			WHERE mc.message_id = bot.id
			  AND mc.chunk_id IS NOT NULL
			  AND ch.deleted_at IS NULL
			  AND mc.deleted_at IS NULL
			  AND d.status = 'AKTIF'
			  AND d.deleted_at IS NULL
		  )
		ORDER BY COALESCE(bot.confidence, 0) DESC, bot.id DESC
		LIMIT 1`, question).Scan(&row).Error
	if err != nil {
		return nil, err
	}
	if row.MessageID == 0 {
		return nil, nil
	}
	return &row, nil
}

// VectorSearch runs the cosine similarity search over document_chunks.embedding
// (DROID.md: LLM-2 vector searches active documents).
func (r *chatRepository) VectorSearch(embedding pgvector.Vector, limit int) ([]VectorResult, error) {
	results := []VectorResult{}
	err := r.DB.Raw(`
		SELECT c.id, c.document_id, c.chunk_index, c.page_number, c.bab, c.pasal, c.content,
		       d.title AS document_title, d.version AS document_version,
		       d.file_url AS document_url, d.category_id,
		       d.file_name AS document_file_name, d.mime_type AS document_mime,
		       1 - (c.embedding <=> ?) AS score
		FROM milo.document_chunks c
		JOIN milo.documents d ON d.id = c.document_id
		WHERE d.status = 'AKTIF' AND d.deleted_at IS NULL
		  AND c.deleted_at IS NULL
		  AND c.embedding IS NOT NULL
		ORDER BY c.embedding <=> ?
		LIMIT ?`, embedding, embedding, limit).Scan(&results).Error
	return results, err
}

// SearchDocumentChunks implements ChatRepository.SearchDocumentChunks.
// The ILIKE conditions are expanded explicitly per term (max 6 terms — see
// keywordTerms): binding a Go []string against ANY(?) does not produce a
// valid Postgres array literal through the GORM/pgx stdlib path
// ("malformed array literal" SQLSTATE 22P02), so the array form is avoided.
// DISTINCT ON (c.id) keeps one row per chunk when several terms match.
func (r *chatRepository) SearchDocumentChunks(terms []string, limit int) ([]VectorResult, error) {
	results := []VectorResult{}
	if len(terms) == 0 {
		return results, nil
	}
	conditions := make([]string, 0, len(terms)*2)
	args := make([]interface{}, 0, len(terms)*2+1)
	for _, term := range terms {
		pattern := "%" + helper.EscapeLike(term) + "%"
		conditions = append(conditions, "c.content ILIKE ?", "d.title ILIKE ?")
		args = append(args, pattern, pattern)
	}
	args = append(args, limit)
	err := r.DB.Raw(`
		SELECT DISTINCT ON (c.id)
		       c.id, c.document_id, c.chunk_index, c.page_number, c.bab, c.pasal, c.content,
		       d.title AS document_title, d.version AS document_version,
		       d.file_url AS document_url, d.category_id,
		       d.file_name AS document_file_name, d.mime_type AS document_mime,
		       0.0 AS score
		FROM milo.document_chunks c
		JOIN milo.documents d ON d.id = c.document_id
		WHERE d.status = 'AKTIF' AND d.deleted_at IS NULL
		  AND c.deleted_at IS NULL
		  AND (`+strings.Join(conditions, " OR ")+`)
		ORDER BY c.id
		LIMIT ?`, args...).Scan(&results).Error
	return results, err
}

// FaqVectorResult is a FAQ row plus its similarity score.
type FaqVectorResult struct {
	entity.Faq
	Score float64 `gorm:"column:score" json:"score"`
}

// FaqVectorSearch finds the FAQs with statuses (default AKTIF) whose
// embedding is closest to the query, best match first.
func (r *chatRepository) FaqVectorSearch(embedding pgvector.Vector, limit int, statuses ...string) ([]FaqVectorResult, error) {
	if len(statuses) == 0 {
		statuses = []string{entity.FaqActive}
	}
	results := []FaqVectorResult{}
	err := r.DB.Raw(`
		SELECT f.*, 1 - (f.embedding <=> ?) AS score
		FROM milo.faqs f
		WHERE f.status IN ? AND f.deleted_at IS NULL AND f.embedding IS NOT NULL
		ORDER BY f.embedding <=> ?
		LIMIT ?`, embedding, statuses, embedding, limit).Scan(&results).Error
	return results, err
}

// SearchFAQs is the keyword fallback used when a vector is unavailable. It
// mirrors the vector search statuses (DROID.md chat item 1): AKTIF +
// PERLU_TINJAUAN FAQs match; NONAKTIF never does.
func (r *chatRepository) SearchFAQs(keyword string, limit int) ([]FaqVectorResult, error) {
	faqs := []FaqVectorResult{}
	pattern := "%" + helper.EscapeLike(keyword) + "%"
	err := r.DB.
		Table("milo.faqs").
		Select("milo.faqs.*, 0.9 AS score").
		Where("deleted_at IS NULL AND status IN ? AND (question ILIKE ? OR answer ILIKE ?)", []string{entity.FaqActive, entity.FaqNeedsReview}, pattern, pattern).
		Order("created_at DESC").
		Limit(limit).
		Scan(&faqs).Error
	return faqs, err
}

// FindContactCategory returns the default contact category (DROID.md: the
// contact card shown on fallback), preferring is_default then HR-named rows.
// A master category whose name carries a tombstone marker ([_deleted_at_] /
// _deleted_on_, fix-list terbaru: "master data kategori ada yang
// [_deleted_at_]" tidak tampil) never becomes the contact card.
func (r *chatRepository) FindContactCategory() (*entity.Category, error) {
	category := new(entity.Category)
	markerWhere, markerArgs := helper.SoftDeleteMarkerWhere("name")

	err := r.DB.
		Where("status = ? AND is_default = ?", entity.CategoryActive, true).
		Where(markerWhere, markerArgs...).
		Order("name ASC").
		First(category).Error
	if err == nil {
		return category, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	err = r.DB.
		Where("status = ? AND phone <> ''", entity.CategoryActive).
		Where(markerWhere, markerArgs...).
		Order("name ASC").
		First(category).Error
	if err != nil {
		return nil, err
	}
	return category, nil
}

func (r *chatRepository) FindActiveQuickChatByShortcut(shortcut string) (*entity.QuickChat, error) {
	quickChat := new(entity.QuickChat)
	// Tombstone-marked shortcuts never resolve (DROID.md fix-list terbaru).
	shortcutWhere, shortcutArgs := helper.SoftDeleteMarkerWhere("shortcut")
	err := r.DB.
		Where("status = ? AND LOWER(shortcut) = ?", entity.QuickChatActive, strings.ToLower(strings.TrimSpace(shortcut))).
		Where(shortcutWhere, shortcutArgs...).
		First(quickChat).Error
	if err != nil {
		return nil, err
	}
	return quickChat, nil
}

// FindActiveQuickChatByMatch resolves the quick chat behind an opening
// message: clients send the quick chat's TITLE when a chip is picked
// (DROID.md item 3), while typed text may be the message question or the
// "/shortcut" — all three shapes are matched, case-insensitively.
// Tombstone-marked shortcuts never resolve (fix-list terbaru).
func (r *chatRepository) FindActiveQuickChatByMatch(text string) (*entity.QuickChat, error) {
	normalized := strings.ToLower(strings.TrimSpace(text))
	if normalized == "" {
		return nil, gorm.ErrRecordNotFound
	}
	quickChat := new(entity.QuickChat)
	shortcutWhere, shortcutArgs := helper.SoftDeleteMarkerWhere("shortcut")
	err := r.DB.
		Where(
			"status = ? AND (LOWER(title) = ? OR LOWER(message) = ? OR LOWER(shortcut) = ?)",
			entity.QuickChatActive, normalized, normalized, normalized,
		).
		Where(shortcutWhere, shortcutArgs...).
		First(quickChat).Error
	if err != nil {
		return nil, err
	}
	return quickChat, nil
}

func (r *chatRepository) IncrementQuickChatUsage(id int64) error {
	return r.DB.Model(&entity.QuickChat{}).
		Where("id = ?", id).
		Update("usage_count", gorm.Expr("usage_count + 1")).Error
}

// quickChatCategoryHiddenExpr delegates to the shared chat-surface guard
// (helper.QuickChatCategoryHiddenExpr): a Master Chat Cepat category is
// hidden when a name-related master category is NONAKTIF or carries no
// active knowledge base (DROID.md fix-list terbaru). Kept as a thin local
// alias so the raw queries below stay readable. TRUE = hidden.
func quickChatCategoryHiddenExpr(tagAlias string) string {
	return helper.QuickChatCategoryHiddenExpr(tagAlias)
}

// ListRankedQuickChats returns every AKTIF quick chat ordered by usage_count
// (DROID.md fix-list terbaru: "diurutkan berdasarkan usage count terbanyak"),
// then age for a stable order. No LIMIT here: the usecase slices the display
// limit while grouping still needs the full ranked list per category. Quick
// chats whose quick-chat category is hidden by a NONAKTIF master category
// never surface (fix-list terbaru); uncategorized chats always stay. A
// shortcut carrying a tombstone marker ([_deleted_at_]/_deleted_on_) is not
// displayed either (fix-list terbaru).
func (r *chatRepository) ListRankedQuickChats() ([]entity.QuickChat, error) {
	quickChats := []entity.QuickChat{}
	// Category preloaded: the two-level quick chat (item 9) groups the chips
	// by their Master Chat Cepat category.
	err := r.DB.Raw(`
		SELECT qc.*
		FROM milo.quick_chats qc
		LEFT JOIN milo.quick_chat_categories qcc ON qcc.id = qc.category_id AND qcc.deleted_at IS NULL
		WHERE qc.status = ?
		  AND qc.deleted_at IS NULL
		  AND NOT `+helper.SoftDeleteMarkerExpr("qc", "shortcut")+`
		  AND (qc.category_id IS NULL OR NOT `+quickChatCategoryHiddenExpr("qcc")+`)
		ORDER BY qc.usage_count DESC, qc.created_at ASC, qc.id ASC`,
		entity.QuickChatActive).Scan(&quickChats).Error
	if err != nil {
		return nil, err
	}
	r.attachQuickChatCategories(quickChats)
	return quickChats, nil
}

// attachQuickChatCategories fills each quick chat's Category pointer in one
// extra query — the raw-SQL ranking queries around here cannot use gorm
// Preload (the alias-hungry FROM/ORDER fragments get re-quoted by the query
// builder — the SQLSTATE 42P01 "missing FROM-clause entry" the DROID.md
// fix-list reported for `qc`/`qcc`), so the association is attached here
// instead, mirroring the old Preload("Category") payload.
func (r *chatRepository) attachQuickChatCategories(chats []entity.QuickChat) {
	if len(chats) == 0 {
		return
	}
	ids := make([]int64, 0, len(chats))
	seen := map[int64]bool{}
	for i := range chats {
		if chats[i].CategoryID != nil && !seen[*chats[i].CategoryID] {
			seen[*chats[i].CategoryID] = true
			ids = append(ids, *chats[i].CategoryID)
		}
	}
	if len(ids) == 0 {
		return
	}
	categories := []entity.QuickChatCategory{}
	// Tombstone-marked names never attach (DROID.md fix-list terbaru:
	// "[_deleted_at_]" di nama tidak ditampilkan).
	markerWhere, markerArgs := helper.SoftDeleteMarkerWhere("name")
	if err := r.DB.Where("id IN ?", ids).
		Where(markerWhere, markerArgs...).
		Order("milo.quick_chat_categories.sort_order ASC, milo.quick_chat_categories.name ASC").
		Find(&categories).Error; err != nil {
		// The repository carries no logger; degrade silently — the chips
		// still render, only their category object stays nil.
		return
	}
	byID := make(map[int64]*entity.QuickChatCategory, len(categories))
	for i := range categories {
		byID[categories[i].ID] = &categories[i]
	}
	for i := range chats {
		if chats[i].CategoryID != nil {
			chats[i].Category = byID[*chats[i].CategoryID]
		}
	}
}

// ListRankedQuickChatCategories returns the Master Chat Cepat categories
// ordered by their canonical sort order — (sort_order, name) — per the
// DROID.md fix-list terbaru ("diurutkan berdasarkan sort order di quick chat
// categories"). Categories hidden by a NONAKTIF master category (fix-list
// terbaru) never surface, and neither does a name carrying a tombstone
// marker ([_deleted_at_]/_deleted_on_, fix-list terbaru).
func (r *chatRepository) ListRankedQuickChatCategories() ([]entity.QuickChatCategory, error) {
	categories := []entity.QuickChatCategory{}
	err := r.DB.Raw(`
		SELECT qcc.*
		FROM milo.quick_chat_categories qcc
		WHERE qcc.deleted_at IS NULL
		  AND NOT ` + helper.SoftDeleteMarkerExpr("qcc", "name") + `
		  AND NOT ` + quickChatCategoryHiddenExpr("qcc") + `
		ORDER BY qcc.sort_order ASC, qcc.name ASC`).Scan(&categories).Error
	return categories, err
}

// ListRankedQuickChatsByCategoryID returns the AKTIF quick chats of one
// Master Chat Cepat category in the same usage_count ordering as
// ListRankedQuickChats (DROID.md fix-list terbaru: "diurutkan berdasarkan
// usage count terbanyak"). A category hidden by a NONAKTIF master category
// serves no chips either (fix-list terbaru), and shortcuts carrying a
// tombstone marker ([_deleted_at_]/_deleted_on_) stay hidden.
func (r *chatRepository) ListRankedQuickChatsByCategoryID(categoryID int64) ([]entity.QuickChat, error) {
	quickChats := []entity.QuickChat{}
	err := r.DB.Raw(`
		SELECT qc.*
		FROM milo.quick_chats qc
		JOIN milo.quick_chat_categories qcc ON qcc.id = qc.category_id AND qcc.deleted_at IS NULL
		WHERE qc.status = ?
		  AND qc.deleted_at IS NULL
		  AND NOT `+helper.SoftDeleteMarkerExpr("qc", "shortcut")+`
		  AND qc.category_id = ?
		  AND NOT `+quickChatCategoryHiddenExpr("qcc")+`
		ORDER BY qc.usage_count DESC, qc.created_at ASC, qc.id ASC`,
		entity.QuickChatActive, categoryID).Scan(&quickChats).Error
	if err != nil {
		return nil, err
	}
	r.attachQuickChatCategories(quickChats)
	return quickChats, nil
}

// FindQuickChatCategoryByName loads one Master Chat Cepat category by exact
// name (case-insensitive) — the category pick travels through POST /v1/chat
// as the message text (DROID.md conversations item 1). A name carrying a
// tombstone marker ([_deleted_at_]/_deleted_on_, fix-list terbaru) never
// resolves.
func (r *chatRepository) FindQuickChatCategoryByName(name string) (*entity.QuickChatCategory, error) {
	category := new(entity.QuickChatCategory)
	nameWhere, nameArgs := helper.SoftDeleteMarkerWhere("name")
	err := r.DB.Where("LOWER(name) = LOWER(?)", strings.TrimSpace(name)).
		Where(nameWhere, nameArgs...).
		First(category).Error
	if err != nil {
		return nil, err
	}
	return category, nil
}

// ListActiveQuickChatsByTagMatch returns the active quick chats tagged with a
// Master Chat Cepat group whose name relates to categoryName (exact match
// first, then either name containing the other so "Kepegawaian" matches
// "Kepegawaian & HR"). Returns nil when there is no related tag.
func (r *chatRepository) ListActiveQuickChatsByTagMatch(categoryName string) ([]entity.QuickChat, error) {
	if strings.TrimSpace(categoryName) == "" {
		return nil, nil
	}

	tags := []entity.QuickChatCategory{}
	if err := r.DB.Order("sort_order ASC, name ASC").Find(&tags).Error; err != nil {
		return nil, err
	}

	matched := make([]int64, 0, len(tags))
	for _, tag := range tags {
		// Tombstone-marked tag names never relate to a master category
		// (DROID.md fix-list terbaru: "[_deleted_at_] di nama tidak
		// ditampilkan") — the suffix would otherwise substring-match its
		// clean master name.
		if helper.HasSoftDeleteMarker(tag.Name) {
			continue
		}
		if tagNameMatchesCategory(tag.Name, categoryName) {
			matched = append(matched, tag.ID)
		}
	}
	if len(matched) == 0 {
		return nil, nil
	}

	quickChats := []entity.QuickChat{}
	shortcutWhere, shortcutArgs := helper.SoftDeleteMarkerWhere("shortcut")
	err := r.DB.
		Preload("Category").
		Where("status = ? AND category_id IN ?", entity.QuickChatActive, matched).
		Where(shortcutWhere, shortcutArgs...).
		Order("created_at ASC").
		Find(&quickChats).Error
	return quickChats, err
}

// tagNameMatchesCategory reports whether a Master Chat Cepat tag name relates
// to a document/FAQ category name: equal ignoring case, or either name
// containing the other ("Kepegawaian" ~ "Kepegawaian & HR"). Names shorter
// than 3 characters only match exactly, so a tag like "HR" cannot pull in
// unrelated categories.
func tagNameMatchesCategory(tagName string, categoryName string) bool {
	tag := strings.ToLower(strings.TrimSpace(tagName))
	category := strings.ToLower(strings.TrimSpace(categoryName))
	if tag == "" || category == "" {
		return false
	}
	if tag == category {
		return true
	}
	if len(tag) < 3 {
		return false
	}
	return strings.Contains(category, tag) || strings.Contains(tag, category)
}

// FindCategoryByID loads a category row; used to resolve the matched
// document/FAQ category name for the success-path quick-chat block.
func (r *chatRepository) FindCategoryByID(id int64) (*entity.Category, error) {
	category := new(entity.Category)
	if err := r.DB.Where("id = ?", id).First(category).Error; err != nil {
		return nil, err
	}
	return category, nil
}

// ListUserConversations returns one newest-first page of the employee's
// conversation history keyed on NIK (DROID.md fix-list: users is ADMIN-only,
// conversations.user_id was replaced by nik). search (DROID.md fix-list
// terbaru !IMPORTANT: "berdasarkan code, title (category), dan message
// (topic, bukan text di db message)") filters case-insensitively over the
// fields the history rows display — the CB-##### code, the discussed
// category (title), and the topic label (message); empty search returns
// the plain history.
func (r *chatRepository) ListUserConversations(nik string, limit int, offset int, search string) ([]entity.Conversation, error) {
	conversations := []entity.Conversation{}
	err := r.conversationScope(nik, search).
		Order("COALESCE(started_at, created_at) DESC, id DESC").
		Limit(limit).
		Offset(offset).
		Find(&conversations).Error
	return conversations, err
}

func (r *chatRepository) CountUserConversations(nik string, search string) (int64, error) {
	var count int64
	err := r.conversationScope(nik, search).Count(&count).Error
	return count, err
}

// conversationScope is the shared NIK + search filter of the history list.
// DROID.md fix-list terbaru (!IMPORTANT): search matches the fields the
// history rows display —
//   - code: the CB-##### conversation code;
//   - title (category): the knowledge category behind
//     conversations.category_id (same visibility as the displayed title —
//     soft-deleted categories no longer resolve a name), or the quick-chat
//     category chip the conversation OPENED with (the first user message
//     equals a live quick-chat category name, the same pick the title
//     builder honors);
//   - message (topic): conversations.topic.
//
// The raw text stored in messages is deliberately NOT searched ("bukan
// text di db message") — the pick subquery below only compares the OPENING
// user message with a quick-chat category NAME (exact, trimmed), which is
// title matching, not a message-content search.
func (r *chatRepository) conversationScope(nik string, search string) *gorm.DB {
	db := r.DB.Model(&entity.Conversation{}).Where("nik = ?", nik)
	if pattern := strings.ToLower(strings.TrimSpace(search)); pattern != "" {
		like := "%" + pattern + "%"
		db = db.Where(`(LOWER(COALESCE(topic, '')) LIKE ?
			OR LOWER(code) LIKE ?
			OR EXISTS (SELECT 1 FROM milo.categories cat
				WHERE cat.id = milo.conversations.category_id
				  AND cat.deleted_at IS NULL
				  AND LOWER(cat.name) LIKE ?)
			OR EXISTS (SELECT 1 FROM milo.quick_chat_categories qcc
				WHERE qcc.deleted_at IS NULL
				  AND NOT `+helper.SoftDeleteMarkerExpr("qcc", "name")+`
				  AND NOT `+quickChatCategoryHiddenExpr("qcc")+`
				  AND LOWER(qcc.name) LIKE ?
				  AND EXISTS (SELECT 1 FROM milo.messages msg
					WHERE msg.conversation_id = milo.conversations.id
					  AND msg.sender = ?
					  AND msg.deleted_at IS NULL
					  AND LOWER(BTRIM(msg.text)) = LOWER(BTRIM(qcc.name))
					  AND NOT EXISTS (SELECT 1 FROM milo.messages earlier
						WHERE earlier.conversation_id = msg.conversation_id
						  AND earlier.sender = ?
						  AND earlier.deleted_at IS NULL
						  AND (earlier.created_at, earlier.id) < (msg.created_at, msg.id)))))`,
			like, like, like, like, entity.SenderUser, entity.SenderUser)
	}
	return db
}

// DeleteConversation hides the conversation (DROID.md fix-list terbaru:
// deleted_at on every table — no hard deletes). The messages/message_citations
// cascade never fires, so the transcript rows stay parked in place, and
// feedback rows keep their history as before (no FK on feedbacks.message_id).
// The unique code keeps its value and gains the tombstone suffix
// "_deleted_on_<epoch>" (DROID.md fix-list terbaru: code stays filled and
// unique fields become {value}_deleted_on_{timestamp}).
func (r *chatRepository) DeleteConversation(id int64) error {
	return r.DB.Model(&entity.Conversation{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"code":       gorm.Expr(`code || '_deleted_on_' || (EXTRACT(EPOCH FROM NOW()))::BIGINT::TEXT`),
			"deleted_at": gorm.Expr("NOW()"),
		}).Error
}

// FirstUserMessage is the opening USER message of a conversation plus its
// quick-chat linkage (DROID.md fix-list history conversations): the history
// title is the discussed CATEGORY, and `message` is the opening discussion —
// the quick-chat QUESTION for a chip pick, or the first user text that is
// not a category-pick opener (SecondText covers the pick-then-ask flow).
type FirstUserMessage struct {
	Text                  string  `gorm:"column:text"`
	QuickChatTitle        *string `gorm:"column:quick_chat_title"`
	QuickChatMessage      *string `gorm:"column:quick_chat_message"`
	QuickChatCategoryName *string `gorm:"column:quick_chat_category_name"`
	SecondText            *string `gorm:"column:second_text"`
}

// FirstUserMessages returns the opening USER message context of each
// conversation (first two user rows + quick-chat title/message/category via
// LEFT JOIN), used to build the history rows (conversations carries no
// title column; the topic label lives on conversations.topic).
func (r *chatRepository) FirstUserMessages(conversationIDs []int64) (map[int64]FirstUserMessage, error) {
	result := map[int64]FirstUserMessage{}
	if len(conversationIDs) == 0 {
		return result, nil
	}

	rows := []struct {
		ConversationID        int64   `gorm:"column:conversation_id"`
		Text                  string  `gorm:"column:text"`
		QuickChatTitle        *string `gorm:"column:quick_chat_title"`
		QuickChatMessage      *string `gorm:"column:quick_chat_message"`
		QuickChatCategoryName *string `gorm:"column:quick_chat_category_name"`
		SecondText            *string `gorm:"column:second_text"`
	}{}
	err := r.DB.Raw(`
		WITH user_messages AS (
			SELECT id, conversation_id, text, quick_chat_id,
			       ROW_NUMBER() OVER (PARTITION BY conversation_id ORDER BY created_at ASC, id ASC) AS seq
			FROM milo.messages
			WHERE sender = 'USER' AND conversation_id IN ?
			  AND deleted_at IS NULL
		)
		SELECT f.conversation_id, f.text,
		       qc.title AS quick_chat_title,
		       qc.message AS quick_chat_message,
		       qcc.name AS quick_chat_category_name,
		       s.text AS second_text
		FROM user_messages f
		LEFT JOIN user_messages s
		       ON s.conversation_id = f.conversation_id AND s.seq = 2
		LEFT JOIN milo.quick_chats qc ON qc.id = f.quick_chat_id
		LEFT JOIN milo.quick_chat_categories qcc ON qcc.id = qc.category_id
		WHERE f.seq = 1`, conversationIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ConversationID] = FirstUserMessage{
			Text:                  row.Text,
			QuickChatTitle:        row.QuickChatTitle,
			QuickChatMessage:      row.QuickChatMessage,
			QuickChatCategoryName: row.QuickChatCategoryName,
			SecondText:            row.SecondText,
		}
	}
	return result, nil
}

// DocumentRefsByChunkIDs maps each chunk id to its document's current
// metadata (download URL, file name, mime) so replayed history citations
// still link to the live document (DROID.md item 3 download path) and show
// the complete file name + type (DROID.md fix-list terbaru).
func (r *chatRepository) DocumentRefsByChunkIDs(chunkIDs []int64) (map[int64]DocumentRef, error) {
	result := map[int64]DocumentRef{}
	if len(chunkIDs) == 0 {
		return result, nil
	}

	rows := []struct {
		ChunkID  int64  `gorm:"column:chunk_id"`
		FileURL  string `gorm:"column:file_url"`
		FileName string `gorm:"column:file_name"`
		MimeType string `gorm:"column:mime_type"`
	}{}
	err := r.DB.Raw(`
		SELECT c.id AS chunk_id, d.file_url, d.file_name, d.mime_type
		FROM milo.document_chunks c
		JOIN milo.documents d ON d.id = c.document_id
		-- soft-deleted chunks (re-indexed) are tolerated here on purpose:
		-- old citations still resolve to the live document's download URL
		WHERE c.id IN ? AND d.deleted_at IS NULL`, chunkIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ChunkID] = DocumentRef{
			FileURL:  row.FileURL,
			FileName: row.FileName,
			MimeType: row.MimeType,
		}
	}
	return result, nil
}

// FaqAnswersByIDs maps FAQ ids to their current answer text — the runtime
// fill for LEGACY FAQ citation rows replayed from message_citations whose
// snippet column froze empty (docs/my_concern.md §3.6 P7: "sitasi FAQ tidak
// punya snippet — terlihat seperti data hilang"). Read-only: no schema is
// touched, the fill is recomputed per read exactly like the citation URL.
func (r *chatRepository) FaqAnswersByIDs(faqIDs []int64) (map[int64]string, error) {
	result := map[int64]string{}
	if len(faqIDs) == 0 {
		return result, nil
	}

	rows := []struct {
		ID     int64  `gorm:"column:id"`
		Answer string `gorm:"column:answer"`
	}{}
	err := r.DB.Raw(`SELECT id, answer FROM milo.faqs WHERE id IN ?`, faqIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ID] = row.Answer
	}
	return result, nil
}
