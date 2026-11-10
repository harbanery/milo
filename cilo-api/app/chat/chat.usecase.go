package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/app/setting"
	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
	"github.com/cilo-chatbot/cilo-api/middleware"
)

const (
	answerCacheTTL    = 600 * time.Second
	vectorSearchLimit = 6
	faqSearchLimit    = 3
	historyLimit      = 100
	faqMatchScore     = 0.9
)

const systemInstruction = "Kamu adalah Cilo, asisten HR internal perusahaan. " +
	"Jawab dengan ringkas dan sopan dalam Bahasa Indonesia. " +
	"Gunakan HANYA konteks yang diberikan untuk menjawab. " +
	"Sebutkan nomor sumber seperti [1] pada bagian jawaban yang relevan. " +
	"Jika konteks tidak cukup, katakan dengan jujur bahwa kamu tidak yakin. " +
	"Jangan mengarang informasi di luar konteks."

type ChatUseCase interface {
	Welcome(c *fiber.Ctx) error
	SendMessage(c *fiber.Ctx) error
	ListConversations(c *fiber.Ctx) error
	GetConversation(c *fiber.Ctx) error
	Feedback(c *fiber.Ctx) error
}

type chatUseCase struct {
	DB          *gorm.DB
	Log         *logrus.Logger
	Validate    *validator.Validate
	Config      *viper.Viper
	Repo        ChatRepository
	Redis       *redis.Client
	Gemini      *helper.GeminiClient
	SettingRepo setting.SettingRepository
}

func NewChatUseCase(
	db *gorm.DB,
	log *logrus.Logger,
	validate *validator.Validate,
	config *viper.Viper,
	repo ChatRepository,
	redis *redis.Client,
	gemini *helper.GeminiClient,
	settingRepo setting.SettingRepository,
) ChatUseCase {
	return &chatUseCase{
		DB:          db,
		Log:         log,
		Validate:    validate,
		Config:      config,
		Repo:        repo,
		Redis:       redis,
		Gemini:      gemini,
		SettingRepo: settingRepo,
	}
}

// Welcome handles GET /v1/portal/welcome and GET /v1/mobile/welcome
// (DROID.md): the opening messages of a new conversation and the quick-chat
// chips, both served by the backend (not a "/salam" command). The
// greeting/intro texts come from settings (welcome_greeting, welcome_intro)
// with {first_name}/{name} placeholders rendered from the requester's
// identity: "ARIF RACHMAN" is addressed as "Halo, Arif! 👋".
func (u *chatUseCase) Welcome(c *fiber.Ctx) error {
	user, err := u.resolveRequester(c)
	if err != nil {
		return err
	}

	quickChats, err := u.Repo.ListActiveQuickChats()
	if err != nil {
		u.Log.Errorf("failed to list quick chats for welcome: %v", err)
		quickChats = []entity.QuickChat{}
	}

	greeting := renderWelcomeTemplate(u.settingString("welcome_greeting", "Halo, {first_name}! 👋"), user.Name)
	intro := renderWelcomeTemplate(u.settingString("welcome_intro", "Aku Cilo, asisten kepegawaianmu. Ada yang bisa aku bantu seputar kepegawaian hari ini? Kamu juga bisa kirim foto atau dokumen ya! 😊"), user.Name)

	return helper.OK(c, "ok", WelcomeResponse{
		Greeting:   greeting,
		Intro:      intro,
		QuickChats: quickChats,
	})
}

// resolveRequester maps the request identity to a users row for both token
// kinds (DROID.md): the mobile path sends the external C-Office token whose
// body holds {fullname, email, nik, userRole} (unverified decode, users are
// copied on first sight like an SSO login); portal requests carry the
// internal verified token whose sub is the user uuid.
func (u *chatUseCase) resolveRequester(c *fiber.Ctx) (*entity.User, error) {
	if mobile := middleware.GetMobileClaims(c); mobile != nil {
		user, err := u.Repo.FindUserByNIK(mobile.NIK)
		if err == nil {
			if mobile.Fullname != "" && mobile.Fullname != user.Name {
				user.Name = mobile.Fullname
			}
			if mobile.Email != "" && mobile.Email != user.Email {
				user.Email = mobile.Email
			}
			if err := u.Repo.SaveUser(user); err != nil {
				u.Log.Warnf("failed to refresh mobile user profile: %v", err)
			}
			return user, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			u.Log.Errorf("failed to find user by nik: %v", err)
			return nil, fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat profil pengguna")
		}

		email := strings.ToLower(mobile.Email)
		if email != "" {
			if user, err := u.Repo.FindUserByEmail(email); err == nil {
				user.NIK = mobile.NIK
				if mobile.Fullname != "" {
					user.Name = mobile.Fullname
				}
				if err := u.Repo.SaveUser(user); err != nil {
					u.Log.Warnf("failed to attach nik to existing user: %v", err)
				}
				return user, nil
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				u.Log.Errorf("failed to find user by email: %v", err)
				return nil, fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat profil pengguna")
			}
		}

		if email == "" {
			email = mobile.NIK + "@mobile.cilo.local"
		}
		user = &entity.User{
			SsoID:    "c-office:" + mobile.NIK,
			Email:    email,
			NIK:      mobile.NIK,
			Name:     mobile.Fullname,
			IsActive: true,
		}
		if err := u.Repo.SaveUser(user); err != nil {
			u.Log.Errorf("failed to create mobile user: %v", err)
			return nil, fiber.NewError(fiber.StatusInternalServerError, "Gagal membuat profil pengguna")
		}
		return user, nil
	}

	claims := middleware.GetClaims(c)
	if claims == nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "Token tidak ditemukan")
	}
	userID, err := uuid.Parse(claims.Sub)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "Token tidak valid")
	}
	user, err := u.Repo.FindUserByID(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fiber.NewError(fiber.StatusUnauthorized, "Pengguna tidak ditemukan")
		}
		u.Log.Errorf("failed to find user by id: %v", err)
		return nil, fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat profil pengguna")
	}
	return user, nil
}

// settingString reads a string setting, falling back to def when missing.
func (u *chatUseCase) settingString(key string, def string) string {
	setting, err := u.SettingRepo.FindByKey(key)
	if err != nil || strings.TrimSpace(setting.Value) == "" {
		return def
	}
	return setting.Value
}

// renderWelcomeTemplate substitutes {first_name}/{name} placeholders; the
// display first name is title-cased so "ARIF RACHMAN" greets as "Arif".
func renderWelcomeTemplate(template string, name string) string {
	full := strings.TrimSpace(name)
	replacer := strings.NewReplacer("{first_name}", helper.FirstName(full), "{name}", full)
	return replacer.Replace(template)
}

// SendMessage handles POST /v1/chat and POST /v1/mobile/chat (SPEC section
// 4 RAG flow).
func (u *chatUseCase) SendMessage(c *fiber.Ctx) error {
	user, err := u.resolveRequester(c)
	if err != nil {
		return err
	}
	userID := user.ID

	request := new(ChatRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	if err := u.Validate.Struct(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, helper.ValidationError(err))
	}

	message := strings.TrimSpace(request.Message)
	if message == "" {
		return fiber.NewError(fiber.StatusBadRequest, "Pesan tidak boleh kosong")
	}

	conversation, err := u.resolveConversation(userID, request.ConversationID, message)
	if err != nil {
		return err
	}

	userMessage := &entity.Message{
		ConversationID: conversation.ID,
		Role:           "user",
		Content:        message,
		Answered:       false,
	}
	if err := u.Repo.CreateMessage(userMessage); err != nil {
		u.Log.Errorf("failed to save user message: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan pesan")
	}

	// DROID.md flowchart step A.2: an exact active shortcut command ("/xxx")
	// is answered instantly with the quick-chat template (bypasses cache and
	// RAG) and increments usage_count.
	if strings.HasPrefix(message, "/") {
		quickChat, err := u.Repo.FindActiveQuickChatByShortcut(message)
		if err == nil {
			return u.replyShortcut(c, conversation, userMessage, quickChat)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			u.Log.Warnf("failed to resolve shortcut %q: %v", message, err)
		}
	}

	cacheKey := "chat:ans:" + helper.Sha256Hex(strings.ToLower(message))
	answer, hit := u.readAnswerCache(c.Context(), cacheKey)
	if !hit {
		answer, err = u.generateAnswer(c.Context(), message)
		if err != nil {
			u.Log.Errorf("failed to generate answer: %v", err)
			return fiber.NewError(fiber.StatusBadGateway, "Gagal menghasilkan jawaban, silakan coba lagi")
		}
		u.writeAnswerCache(context.Background(), cacheKey, answer)
	} else {
		// DROID.md source enum: a cached reply is always tagged CACHE,
		// whatever produced it originally.
		answer.Source = "cache"
	}

	assistantMessage := &entity.Message{
		ConversationID: conversation.ID,
		Role:           "assistant",
		Content:        answer.Answer,
		Answered:       answer.Answered,
		Source:         answer.Source,
	}
	if err := u.Repo.CreateMessage(assistantMessage); err != nil {
		u.Log.Errorf("failed to save assistant message: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan jawaban")
	}

	if err := u.Repo.CreateCitations(toCitations(assistantMessage.ID, conversation.ID, answer.Citations)); err != nil {
		u.Log.Errorf("failed to save citations: %v", err)
	}

	if err := u.Repo.UpdateMessageAnswered(userMessage.ID, answer.Answered); err != nil {
		u.Log.Warnf("failed to update answered flag: %v", err)
	}

	now := time.Now()
	if err := u.Repo.UpdateConversationStats(conversation.ID, 2, now); err != nil {
		u.Log.Warnf("failed to update conversation stats: %v", err)
	}

	return helper.OK(c, "Jawaban berhasil dibuat", ChatResponse{
		ConversationID: conversation.ID.String(),
		MessageID:      assistantMessage.ID.String(),
		Answer:         answer.Answer,
		Answered:       answer.Answered,
		Source:         answer.Source,
		Citations:      withCitations(answer.Citations),
		Fallback:       answer.Fallback,
	})
}

// replyShortcut serves the instant template reply of a quick-chat shortcut
// (DROID.md flowchart step A.2) and increments usage_count.
func (u *chatUseCase) replyShortcut(c *fiber.Ctx, conversation *entity.Conversation, userMessage *entity.Message, quickChat *entity.QuickChat) error {
	if err := u.Repo.IncrementQuickChatUsage(quickChat.ID); err != nil {
		u.Log.Warnf("failed to increment quick chat usage: %v", err)
	}

	assistantMessage := &entity.Message{
		ConversationID: conversation.ID,
		Role:           "assistant",
		Content:        quickChat.Answer,
		Answered:       true,
		Source:         "shortcut",
	}
	if err := u.Repo.CreateMessage(assistantMessage); err != nil {
		u.Log.Errorf("failed to save shortcut answer: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan jawaban")
	}

	if err := u.Repo.UpdateMessageAnswered(userMessage.ID, true); err != nil {
		u.Log.Warnf("failed to update answered flag: %v", err)
	}

	if err := u.Repo.UpdateConversationStats(conversation.ID, 2, time.Now()); err != nil {
		u.Log.Warnf("failed to update conversation stats: %v", err)
	}

	return helper.OK(c, "Jawaban berhasil dibuat", ChatResponse{
		ConversationID: conversation.ID.String(),
		MessageID:      assistantMessage.ID.String(),
		Answer:         quickChat.Answer,
		Answered:       true,
		Source:         "shortcut",
		Citations:      []CitationData{},
	})
}

func (u *chatUseCase) resolveConversation(userID uuid.UUID, conversationID *string, message string) (*entity.Conversation, error) {
	if conversationID != nil && strings.TrimSpace(*conversationID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(*conversationID))
		if err != nil {
			return nil, fiber.NewError(fiber.StatusBadRequest, "conversation_id tidak valid")
		}
		conversation, err := u.Repo.FindConversationByID(id)
		if err != nil {
			return nil, fiber.NewError(fiber.StatusNotFound, "Percakapan tidak ditemukan")
		}
		if conversation.UserID != userID {
			return nil, fiber.NewError(fiber.StatusNotFound, "Percakapan tidak ditemukan")
		}
		return conversation, nil
	}

	conversation := &entity.Conversation{
		UserID: userID,
		Title:  helper.Truncate(message, 40),
		Status: "open",
	}
	if err := u.Repo.CreateConversation(conversation); err != nil {
		u.Log.Errorf("failed to create conversation: %v", err)
		return nil, fiber.NewError(fiber.StatusInternalServerError, "Gagal membuat percakapan")
	}
	return conversation, nil
}

func (u *chatUseCase) readAnswerCache(ctx context.Context, key string) (cachedAnswer, bool) {
	var answer cachedAnswer
	if u.Redis == nil {
		return answer, false
	}
	raw, err := u.Redis.Get(ctx, key).Bytes()
	if err != nil || len(raw) == 0 {
		return answer, false
	}
	if err := json.Unmarshal(raw, &answer); err != nil || answer.Answer == "" {
		return cachedAnswer{}, false
	}
	return answer, true
}

func (u *chatUseCase) writeAnswerCache(ctx context.Context, key string, answer cachedAnswer) {
	if u.Redis == nil {
		return
	}
	encoded, err := json.Marshal(answer)
	if err != nil {
		return
	}
	cacheCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := u.Redis.SetEx(cacheCtx, key, encoded, answerCacheTTL).Err(); err != nil {
		u.Log.Warnf("failed to cache answer: %v", err)
	}
}

// generateAnswer runs the RAG pipeline: embed, vector search, FAQ match,
// threshold check, then Gemini generation (or the fallback answer).
func (u *chatUseCase) generateAnswer(ctx context.Context, message string) (cachedAnswer, error) {
	threshold := float64(u.getSettingInt("answer_threshold", 55))

	chunks := []VectorResult{}
	if embedding, err := u.Gemini.EmbedQuery(ctx, message); err != nil {
		u.Log.Warnf("embedding failed, falling back to FAQ matching: %v", err)
	} else if len(embedding) > 0 {
		results, err := u.Repo.VectorSearch(pgvector.NewVector(embedding), vectorSearchLimit)
		if err != nil {
			u.Log.Warnf("vector search failed (pgvector unavailable?), falling back to FAQ matching: %v", err)
		} else {
			chunks = results
		}
	}

	matchedChunks := make([]VectorResult, 0, len(chunks))
	for _, chunk := range chunks {
		if chunk.Score*100 >= threshold {
			matchedChunks = append(matchedChunks, chunk)
		}
	}

	faqs, err := u.Repo.SearchFAQs(message, faqSearchLimit)
	if err != nil {
		u.Log.Warnf("faq search failed: %v", err)
		faqs = nil
	}

	if len(matchedChunks) == 0 && len(faqs) == 0 {
		return u.buildFallbackAnswer(message)
	}

	prompt := buildPrompt(message, matchedChunks, faqs)

	timeout := time.Duration(u.getSettingInt("response_timeout", 30)) * time.Second
	genCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	answer, err := u.Gemini.GenerateAnswer(genCtx, systemInstruction, prompt, 0.2, 1024)
	if err != nil {
		return cachedAnswer{}, fmt.Errorf("gemini generateContent failed: %w", err)
	}

	citations := make([]CitationData, 0, len(matchedChunks)+len(faqs))
	for _, chunk := range matchedChunks {
		citations = append(citations, CitationData{
			SourceType: "document",
			SourceID:   chunk.DocumentID.String(),
			Title:      chunk.DocumentTitle,
			Snippet:    helper.Truncate(chunk.Content, 300),
			URL:        chunk.DocumentURL,
			Score:      chunk.Score,
		})
	}
	for _, faq := range faqs {
		citations = append(citations, CitationData{
			SourceType: "faq",
			SourceID:   faq.ID.String(),
			Title:      faq.Question,
			Snippet:    helper.Truncate(faq.Answer, 300),
			URL:        "",
			Score:      faqMatchScore,
		})
	}

	// DROID.md source enum: rag when document chunks matched, faq when only
	// FAQ entries matched.
	source := "faq"
	if len(matchedChunks) > 0 {
		source = "rag"
	}

	return cachedAnswer{
		Answer:    answer,
		Answered:  true,
		Source:    source,
		Citations: citations,
	}, nil
}

// Fallback bubble copy (DROID.md): the apology quotes the user's question;
// the quick-chat hint embeds the ACTUAL quick-chat labels via the
// {quick_chats} placeholder (not the literal words "Quick Chat"); the last
// part offers the SDM contact route.
const (
	fallbackApologyFormat = "Mohon maaf ya, Bpk. 🙏 Data atau informasi mengenai %q saat ini belum tersedia di sistem basis data Cilo."
	fallbackQuickChatHint = "Kamu bisa coba tanyakan seputar {quick_chats}! 😊"
	fallbackContactHint   = "Jika informasi yang Anda cari memerlukan konfirmasi khusus dari bagian Human Capital, Anda dapat langsung mengajukan tiket ke tim SDM"
)

// renderQuickChatHint replaces the {quick_chats} placeholder with the actual
// quick-chat labels ("data-data Quick Chat", DROID.md) for plain-text use.
func renderQuickChatHint(template string, quickChats []entity.QuickChat) string {
	if len(quickChats) == 0 {
		return strings.ReplaceAll(template, "{quick_chats}", "Quick Chat")
	}
	labels := make([]string, 0, len(quickChats))
	for _, quickChat := range quickChats {
		labels = append(labels, quickChat.Label)
	}
	return strings.ReplaceAll(template, "{quick_chats}", strings.Join(labels, ", "))
}

// buildFallbackAnswer composes the unanswered reply (DROID.md flowchart step
// A.5): AI does not guess below the threshold — the bubble apologizes
// quoting the question, suggests the quick chats (their labels embedded in
// the hint), and points to the SDM contact card. Answer carries all parts
// as plain text (storage + simple clients); Fallback carries the same parts
// structured for rich clients (quick_chat_hint keeps the {quick_chats}
// placeholder for inline-link rendering).
func (u *chatUseCase) buildFallbackAnswer(message string) (cachedAnswer, error) {
	apology := fmt.Sprintf(fallbackApologyFormat, strings.TrimSpace(message))
	fallback := &FallbackData{
		Apology:       apology,
		QuickChatHint: fallbackQuickChatHint,
		ContactHint:   fallbackContactHint,
	}
	if quickChats, err := u.Repo.ListActiveQuickChats(); err == nil {
		fallback.QuickChats = quickChats
	} else {
		u.Log.Warnf("failed to list quick chats for fallback: %v", err)
		fallback.QuickChats = []entity.QuickChat{}
	}

	answer := cachedAnswer{
		Answer:    apology + "\n\n" + renderQuickChatHint(fallbackQuickChatHint, fallback.QuickChats) + "\n\n" + fallbackContactHint + ".",
		Answered:  false,
		Source:    "fallback",
		Citations: []CitationData{},
		Fallback:  fallback,
	}

	contact, err := u.Repo.FindContactCategory()
	if err != nil {
		return answer, nil
	}

	fallback.Contact = &FallbackContact{
		ID:          contact.ID.String(),
		Name:        contact.Name,
		Description: contact.Description,
		Phone:       contact.Phone,
	}
	answer.Citations = append(answer.Citations, CitationData{
		SourceType: "contact",
		SourceID:   contact.ID.String(),
		Title:      contact.Name,
		Snippet:    strings.TrimSpace(contact.Description + " — " + contact.Phone),
		URL:        "",
		Score:      0,
	})

	return answer, nil
}

func buildPrompt(message string, chunks []VectorResult, faqs []entity.Faq) string {
	var builder strings.Builder

	sourceIndex := 0
	for _, chunk := range chunks {
		sourceIndex++
		fmt.Fprintf(&builder, "[Sumber %d] %s (chunk %d)\n%s\n\n", sourceIndex, chunk.DocumentTitle, chunk.ChunkIndex, chunk.Content)
	}
	for _, faq := range faqs {
		sourceIndex++
		fmt.Fprintf(&builder, "[Sumber %d] FAQ: %s\n%s\n\n", sourceIndex, faq.Question, faq.Answer)
	}

	return "Pertanyaan: " + message + "\n\nKonteks:\n" + strings.TrimRight(builder.String(), "\n")
}

func (u *chatUseCase) getSettingInt(key string, fallback int) int {
	setting, err := u.SettingRepo.FindByKey(key)
	if err != nil || setting == nil {
		return fallback
	}
	value, err := strconv.Atoi(strings.TrimSpace(setting.Value))
	if err != nil {
		return fallback
	}
	return value
}

func toCitations(messageID uuid.UUID, conversationID uuid.UUID, data []CitationData) []entity.Citation {
	citations := make([]entity.Citation, 0, len(data))
	for _, item := range data {
		sourceID := uuid.Nil
		if parsed, err := uuid.Parse(item.SourceID); err == nil {
			sourceID = parsed
		}
		citations = append(citations, entity.Citation{
			MessageID:      messageID,
			ConversationID: conversationID,
			SourceType:     item.SourceType,
			SourceID:       sourceID,
			Title:          item.Title,
			Snippet:        item.Snippet,
			URL:            item.URL,
			Score:          item.Score,
		})
	}
	return citations
}

func withCitations(data []CitationData) []CitationData {
	if data == nil {
		return []CitationData{}
	}
	return data
}

// ListConversations handles GET /v1/chat/conversations and
// GET /v1/mobile/conversations.
func (u *chatUseCase) ListConversations(c *fiber.Ctx) error {
	user, err := u.resolveRequester(c)
	if err != nil {
		return err
	}
	userID := user.ID

	conversations, err := u.Repo.ListUserConversations(userID, historyLimit)
	if err != nil {
		u.Log.Errorf("failed to list conversations: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat riwayat percakapan")
	}

	items := make([]ChatHistoryItem, 0, len(conversations))
	for _, conversation := range conversations {
		items = append(items, ChatHistoryItem{
			ID:            conversation.ID,
			Title:         conversation.Title,
			LastMessageAt: conversation.LastMessageAt,
			MessageCount:  conversation.MessageCount,
		})
	}

	return helper.OK(c, "ok", items)
}

// GetConversation handles GET /v1/chat/conversations/:id and
// GET /v1/mobile/conversations/:id.
func (u *chatUseCase) GetConversation(c *fiber.Ctx) error {
	user, err := u.resolveRequester(c)
	if err != nil {
		return err
	}
	userID := user.ID

	conversationID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "ID percakapan tidak valid")
	}

	conversation, err := u.Repo.FindConversationByID(conversationID)
	if err != nil || conversation.UserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "Percakapan tidak ditemukan")
	}

	messages, err := u.Repo.ListMessages(conversationID)
	if err != nil {
		u.Log.Errorf("failed to list messages: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat pesan")
	}

	messageIDs := make([]uuid.UUID, 0, len(messages))
	for _, message := range messages {
		messageIDs = append(messageIDs, message.ID)
	}

	citations, err := u.Repo.ListCitationsByMessageIDs(messageIDs)
	if err != nil {
		u.Log.Errorf("failed to list citations: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat sitasi")
	}
	citationsByMessage := map[uuid.UUID][]CitationData{}
	for _, citation := range citations {
		citationsByMessage[citation.MessageID] = append(citationsByMessage[citation.MessageID], CitationData{
			SourceType: citation.SourceType,
			SourceID:   citation.SourceID.String(),
			Title:      citation.Title,
			Snippet:    citation.Snippet,
			URL:        citation.URL,
			Score:      citation.Score,
		})
	}

	feedbacks, err := u.Repo.FindFeedbacksByMessageIDs(messageIDs)
	if err != nil {
		u.Log.Warnf("failed to list feedbacks: %v", err)
	}
	feedbackByMessage := map[uuid.UUID]string{}
	for _, feedback := range feedbacks {
		feedbackByMessage[feedback.MessageID] = feedback.Rating
	}

	items := make([]MessageItem, 0, len(messages))
	for _, message := range messages {
		messageCitations := citationsByMessage[message.ID]
		if messageCitations == nil {
			messageCitations = []CitationData{}
		}

		var feedback *string
		if rating, ok := feedbackByMessage[message.ID]; ok {
			feedback = &rating
		}

		items = append(items, MessageItem{
			Message:   message,
			Citations: messageCitations,
			Feedback:  feedback,
		})
	}

	return helper.OK(c, "ok", ConversationDetailResponse{
		Conversation: *conversation,
		Messages:     items,
	})
}

// Feedback handles POST /v1/chat/feedback and POST /v1/mobile/feedback.
func (u *chatUseCase) Feedback(c *fiber.Ctx) error {
	user, err := u.resolveRequester(c)
	if err != nil {
		return err
	}
	userID := user.ID

	request := new(FeedbackRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	if err := u.Validate.Struct(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, helper.ValidationError(err))
	}

	messageID, err := uuid.Parse(request.MessageID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "message_id tidak valid")
	}

	message, err := u.Repo.FindMessageByID(messageID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Pesan tidak ditemukan")
	}

	conversation, err := u.Repo.FindConversationByID(message.ConversationID)
	if err != nil || conversation.UserID != userID {
		return fiber.NewError(fiber.StatusNotFound, "Pesan tidak ditemukan")
	}

	if existing, err := u.Repo.FindFeedbackByMessageID(messageID); err == nil && existing != nil {
		if err := u.Repo.UpdateFeedbackRating(existing.ID, request.Rating); err != nil {
			u.Log.Errorf("failed to update feedback: %v", err)
			return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan feedback")
		}
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		u.Log.Errorf("failed to query feedback: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan feedback")
	} else {
		feedback := &entity.Feedback{
			MessageID:      messageID,
			ConversationID: message.ConversationID,
			Rating:         request.Rating,
		}
		if err := u.Repo.CreateFeedback(feedback); err != nil {
			u.Log.Errorf("failed to create feedback: %v", err)
			return fiber.NewError(fiber.StatusInternalServerError, "Gagal menyimpan feedback")
		}
	}

	return helper.OK(c, "Feedback berhasil disimpan", fiber.Map{
		"message_id": messageID.String(),
		"rating":     request.Rating,
	})
}
