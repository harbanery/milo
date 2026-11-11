package config

import (
	"context"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/app/audit"
	"github.com/cilo-chatbot/cilo-api/app/auth"
	"github.com/cilo-chatbot/cilo-api/app/category"
	"github.com/cilo-chatbot/cilo-api/app/chat"
	"github.com/cilo-chatbot/cilo-api/app/conversation"
	"github.com/cilo-chatbot/cilo-api/app/dashboard"
	"github.com/cilo-chatbot/cilo-api/app/document"
	"github.com/cilo-chatbot/cilo-api/app/faq"
	"github.com/cilo-chatbot/cilo-api/app/ingest"
	"github.com/cilo-chatbot/cilo-api/app/notification"
	"github.com/cilo-chatbot/cilo-api/app/quickchat"
	"github.com/cilo-chatbot/cilo-api/app/setting"
	"github.com/cilo-chatbot/cilo-api/helper"
	"github.com/cilo-chatbot/cilo-api/middleware"
	"github.com/cilo-chatbot/cilo-api/route"
)

type BootstrapConfig struct {
	DB       *gorm.DB
	App      *fiber.App
	Log      *logrus.Logger
	Validate *validator.Validate
	Config   *viper.Viper
	Redis    *redis.Client
}

// Bootstrap wires every module, registers routes, and starts the embedded
// ingest worker (merged cilo-worker, DROID.md). It returns a stop function
// that must be called on shutdown: it cancels the worker loop and waits for
// the in-flight job (if any) to finish.
func Bootstrap(config *BootstrapConfig) (stopIngestWorker func()) {
	config.App.Use(middleware.NewRecoverMiddleware())
	config.App.Use(middleware.NewCORSMiddleware(config.Config))

	// Cloudinary client (optional: document upload reports 503 when missing).
	cloudinaryClient, err := helper.NewCloudinaryClient(config.Config.GetString("cloudinary_url"))
	if err != nil {
		config.Log.Warnf("cloudinary disabled: %v", err)
	}

	// Gemini client for chat RAG. Two LLMs (DROID.md): LLM-1 generative
	// (GEMINI_API_KEY + GEMINI_MODEL) answers; LLM-2 embedding
	// (GEMINI_EMBEDDING_API_KEY, optional, falls back to GEMINI_API_KEY +
	// GEMINI_EMBEDDING_MODEL) searches the vector store for LLM-1's context.
	geminiClient := helper.NewGeminiClient(
		config.Config.GetString("gemini_api_key"),
		config.Config.GetString("gemini_embedding_api_key"),
		config.Config.GetString("gemini_model"),
		config.Config.GetString("gemini_embedding_model"),
	)
	if config.Config.GetString("gemini_api_key") == "" {
		config.Log.Warn("GEMINI_API_KEY is empty: chat answers will be limited to the fallback flow")
	}
	if config.Config.GetString("gemini_embedding_api_key") == "" {
		config.Log.Info("GEMINI_EMBEDDING_API_KEY is empty: LLM-2 (embedding) reuses GEMINI_API_KEY")
	}

	// Shared repositories.
	auditRepository := audit.NewAuditRepository(config.Log, config.DB)
	settingRepository := setting.NewSettingRepository(config.Log, config.DB)

	// AUTH MODULE
	authRepository := auth.NewAuthRepository(config.Log, config.DB)
	auditUseCase := audit.NewAuditUseCase(config.Log, auditRepository)
	authUseCase := auth.NewAuthUseCase(config.Log, config.Validate, config.Config, authRepository, config.Redis, auditUseCase)
	authHandler := auth.NewAuthHandler(authUseCase)

	// DOCUMENT MODULE
	documentRepository := document.NewDocumentRepository(config.Log, config.DB)
	documentUseCase := document.NewDocumentUseCase(config.DB, config.Log, config.Validate, config.Config, documentRepository, config.Redis, cloudinaryClient, auditUseCase)
	documentHandler := document.NewDocumentHandler(documentUseCase)

	// FAQ MODULE
	faqRepository := faq.NewFaqRepository(config.Log, config.DB)
	faqUseCase := faq.NewFaqUseCase(config.DB, config.Log, config.Validate, faqRepository, geminiClient, auditUseCase)
	faqHandler := faq.NewFaqHandler(faqUseCase)

	// CONVERSATION MODULE
	conversationRepository := conversation.NewConversationRepository(config.Log, config.DB)
	conversationUseCase := conversation.NewConversationUseCase(config.Log, conversationRepository)
	conversationHandler := conversation.NewConversationHandler(conversationUseCase)

	// AUDIT MODULE
	auditHandler := audit.NewAuditHandler(auditUseCase)

	// CATEGORY MODULE
	categoryRepository := category.NewCategoryRepository(config.Log, config.DB)
	categoryUseCase := category.NewCategoryUseCase(config.DB, config.Log, config.Validate, categoryRepository, auditUseCase)
	categoryHandler := category.NewCategoryHandler(categoryUseCase)

	// QUICK CHAT MODULE
	quickChatRepository := quickchat.NewQuickChatRepository(config.Log, config.DB)
	quickChatUseCase := quickchat.NewQuickChatUseCase(config.DB, config.Log, config.Validate, quickChatRepository, auditUseCase)
	quickChatHandler := quickchat.NewQuickChatHandler(quickChatUseCase)

	// SETTING MODULE
	settingUseCase := setting.NewSettingUseCase(config.DB, config.Log, config.Config, settingRepository, auditUseCase)
	settingHandler := setting.NewSettingHandler(settingUseCase)

	// DASHBOARD MODULE
	dashboardRepository := dashboard.NewDashboardRepository(config.Log, config.DB)
	dashboardUseCase := dashboard.NewDashboardUseCase(config.Log, dashboardRepository, config.Redis)
	dashboardHandler := dashboard.NewDashboardHandler(dashboardUseCase)

	// NOTIFICATION MODULE (DROID.md admin menu 5: Audit Log & Notifikasi)
	notificationRepository := notification.NewNotificationRepository(config.Log, config.DB)
	notificationUseCase := notification.NewNotificationUseCase(config.Log, config.Validate, notificationRepository)
	notificationHandler := notification.NewNotificationHandler(notificationUseCase)

	// CHAT MODULE
	chatRepository := chat.NewChatRepository(config.Log, config.DB)
	chatUseCase := chat.NewChatUseCase(config.DB, config.Log, config.Validate, config.Config, chatRepository, config.Redis, geminiClient, cloudinaryClient, settingRepository)
	chatHandler := chat.NewChatHandler(chatUseCase)

	// INGEST WORKER (merged cilo-worker, DROID.md: background process inside
	// cilo-api). The loop consumes queue:ingest from Redis; counters are
	// exposed at GET /v1/admin/worker.
	ingestService := ingest.NewService(config.DB, config.Log, geminiClient, cloudinaryClient)
	ingestHandler := ingest.NewIngestHandler(ingestService)

	workerCtx, cancelWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	if config.Config.GetBool("ingest_worker_enabled") {
		go func() {
			defer close(workerDone)
			ingest.RunLoop(workerCtx, config.Redis, ingestService, config.Log)
		}()
	} else {
		config.Log.Info("ingest worker disabled (INGEST_WORKER_ENABLED=false)")
		close(workerDone)
	}
	stopIngestWorker = func() {
		cancelWorker()
		<-workerDone
	}

	// MIDDLEWARE
	authMiddleware := middleware.NewAuthMiddleware(config.Log, config.Config)

	routeConfig := route.RouteConfig{
		App:                 config.App,
		AuthMiddleware:      authMiddleware,
		AuthHandler:         authHandler,
		DocumentHandler:     documentHandler,
		FaqHandler:          faqHandler,
		ConversationHandler: conversationHandler,
		AuditHandler:        auditHandler,
		CategoryHandler:     categoryHandler,
		QuickChatHandler:    quickChatHandler,
		SettingHandler:      settingHandler,
		DashboardHandler:    dashboardHandler,
		NotificationHandler: notificationHandler,
		IngestHandler:       ingestHandler,
		ChatHandler:         chatHandler,
	}

	routeConfig.Setup()

	config.App.Use(func(c *fiber.Ctx) error {
		return fiber.NewError(fiber.StatusNotFound, "Rute tidak ditemukan")
	})

	return stopIngestWorker
}
