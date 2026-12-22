package config

import (
	"context"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/gorm"

	"github.com/milo-chatbot/milo-api/app/audit"
	"github.com/milo-chatbot/milo-api/app/auth"
	"github.com/milo-chatbot/milo-api/app/category"
	"github.com/milo-chatbot/milo-api/app/chat"
	"github.com/milo-chatbot/milo-api/app/ingest"
	"github.com/milo-chatbot/milo-api/app/quickchat"
	"github.com/milo-chatbot/milo-api/app/setting"
	"github.com/milo-chatbot/milo-api/helper"
	"github.com/milo-chatbot/milo-api/middleware"
	"github.com/milo-chatbot/milo-api/route"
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
// ingest worker (merged milo-worker, DROID.md). It returns a stop function
// that must be called on shutdown: it cancels the worker loop and waits for
// the in-flight job (if any) to finish.
//
// Since the DROID.md fullstack split, milo-portal owns every admin feature
// (it talks to PostgreSQL/Cloudinary/Redis directly), so milo-api wires only
// the chat/RAG API, the portal/mobile endpoints, SSO, and the ingest worker
// (which now also embeds FAQ rows pushed by the admin app).
func Bootstrap(config *BootstrapConfig) (stopIngestWorker func()) {
	// DROID.md fix-list (logger logrus #3): every bootstrap step logs in the
	// chat format — starting counts as "request", each outcome as "response"
	// (Info success / Warn degraded-but-continuing).
	bootSession := helper.GenerateSessionID()
	bootModule := "BOOTSTRAP"
	config.Log.WithFields(helper.LogFields(bootSession, bootModule, "request", fiber.Map{"step": "bootstrap"})).Info("")

	config.App.Use(middleware.NewRecoverMiddleware())
	config.App.Use(middleware.NewCORSMiddleware(config.Config))
	// DROID.md fix-list: settings di-cache ke Redis dan disuntikkan ke
	// Locals tiap request (pagination page_size, chat threshold/timeout).
	config.App.Use(middleware.NewSettingMiddleware(config.DB, config.Redis, config.Log))

	// File storage (DROID.md fix-list minio): Cloudinary when CLOUDINARY_URL
	// is set, otherwise the S3-compatible MinIO provider from the MINIO_*
	// values (chat image uploads here; document uploads live in the
	// fullstack milo-portal but the worker still downloads files by URL —
	// rows tagged minio:// are presigned per download).
	storage, err := helper.NewStorage(
		config.Config.GetString("cloudinary_url"),
		config.Config.GetString("minio_endpoint"),
		config.Config.GetString("minio_access_key"),
		config.Config.GetString("minio_secret_key"),
		config.Config.GetString("minio_bucket"),
		config.Config.GetBool("minio_ssl"),
		config.Config.GetString("minio_region"),
	)
	if err != nil {
		config.Log.WithFields(helper.LogFields(bootSession, bootModule, "response", fiber.Map{"step": "storage", "error": err.Error()})).Warn("")
	} else {
		config.Log.WithFields(helper.LogFields(bootSession, bootModule, "response", fiber.Map{"step": "storage", "provider": storage.Provider()})).Info("")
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
		config.Config.GetString("gemini_base_url"),
	)
	if config.Config.GetString("gemini_api_key") == "" {
		config.Log.WithFields(helper.LogFields(bootSession, bootModule, "response", fiber.Map{"step": "gemini", "warning": "GEMINI_API_KEY is empty: chat answers will be limited to the fallback flow"})).Warn("")
	}
	if config.Config.GetString("gemini_embedding_api_key") == "" {
		config.Log.WithFields(helper.LogFields(bootSession, bootModule, "response", fiber.Map{"step": "gemini", "note": "GEMINI_EMBEDDING_API_KEY is empty: LLM-2 (embedding) reuses GEMINI_API_KEY"})).Info("")
	}

	// Shared repositories.
	auditRepository := audit.NewAuditRepository(config.DB)
	settingRepository := setting.NewSettingRepository(config.DB)

	// Refresh the Redis settings snapshot at boot so the cache always
	// mirrors the DB (a stale cache could survive a DB reset otherwise).
	if err := helper.StoreSystemSettingsCache(context.Background(), config.Redis, middleware.LoadAppSettingsFromDB(config.DB, config.Log)); err != nil {
		config.Log.WithFields(helper.LogFields(bootSession, bootModule, "response", fiber.Map{"step": "settings cache", "error": err.Error()})).Warn("")
	} else {
		config.Log.WithFields(helper.LogFields(bootSession, bootModule, "response", fiber.Map{"step": "settings cache", "status": "refreshed"})).Info("")
	}

	// Audit recorder is still used by the portal-facing master modules
	// (category/quick-chat/setting mutations performed by milo-portal now
	// audit directly, but these usecases keep the recorder wired).
	auditUseCase := audit.NewAuditUseCase(config.Log, auditRepository)

	// AUTH MODULE (employee SSO; the admin login lives in milo-portal).
	// DROID.md fix-list: users is ADMIN-only — the employee identity rides
	// the token, so the auth module needs no repository anymore.
	authUseCase := auth.NewAuthUseCase(config.Log, config.Validate, config.Config, config.Redis)
	authHandler := auth.NewAuthHandler(authUseCase)

	// CATEGORY MODULE (portal contact cards).
	categoryRepository := category.NewCategoryRepository(config.DB)
	categoryUseCase := category.NewCategoryUseCase(config.DB, config.Log, config.Validate, categoryRepository, auditUseCase)
	categoryHandler := category.NewCategoryHandler(categoryUseCase)

	// QUICK CHAT MODULE (portal quick chats).
	quickChatRepository := quickchat.NewQuickChatRepository(config.DB)
	quickChatUseCase := quickchat.NewQuickChatUseCase(config.DB, config.Log, config.Validate, quickChatRepository, auditUseCase)
	quickChatHandler := quickchat.NewQuickChatHandler(quickChatUseCase)

	// SETTING MODULE (portal config).
	settingUseCase := setting.NewSettingUseCase(config.DB, config.Log, config.Config, settingRepository, config.Redis, auditUseCase)
	settingHandler := setting.NewSettingHandler(settingUseCase)

	// CHAT MODULE (threshold/timeout dari settings ter-cache Redis via
	// middleware, bukan lagi pembacaan system_settings per request).
	chatRepository := chat.NewChatRepository(config.DB)
	chatUseCase := chat.NewChatUseCase(config.DB, config.Log, config.Validate, config.Config, chatRepository, config.Redis, geminiClient, storage)
	chatHandler := chat.NewChatHandler(chatUseCase)

	// INGEST WORKER (merged milo-worker, DROID.md: background process inside
	// milo-api). The loop consumes chatbot:worker:ingest from Redis — jobs are pushed
	// by the fullstack milo-portal (document ingest/delete + faq_embed); the
	// counters are mirrored to Redis (chatbot:worker:*) for the admin dashboard.
	ingestService := ingest.NewService(config.DB, config.Log, geminiClient, storage, config.Redis, config.Config.GetBool("ingest_vision_fallback"))

	// DROID.md fix-list "takeout seed-nya (tanpa menghapus datanya)": the
	// boot-time knowledge-base seed is TAKEN OUT — no categories, documents,
	// FAQs, or quick chats are ever created by boot again. The rows already
	// in the database stay untouched and keep serving traffic; new knowledge
	// is managed from the admin UI.

	workerCtx, cancelWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	if config.Config.GetBool("ingest_worker_enabled") {
		go func() {
			defer close(workerDone)
			ingest.RunLoop(workerCtx, config.Redis, ingestService, config.Log)
		}()
		// Local recovery pass: index pending documents & FAQ embeddings
		// straight from the database (the Redis queue may be shared with — and
		// drained by — another milo-api instance, and jobs lost to a crash
		// never come back). Runs once at boot, then on a 10-minute ticker; the
		// stale-job reaper additionally fails jobs stuck mid-process (crashed
		// worker, expired lease) so the admin sees a clear retry signal
		// instead of a document stuck at DIPROSES forever.
		go ingest.RunPendingSweep(workerCtx, ingestService, config.DB, config.Redis, config.Log)
		go ingest.RunStaleJobReaper(workerCtx, ingestService)
	} else {
		config.Log.WithFields(helper.LogFields(bootSession, bootModule, "response", fiber.Map{"step": "ingest worker", "status": "disabled (INGEST_WORKER_ENABLED=false)"})).Info("")
		close(workerDone)
	}
	stopIngestWorker = func() {
		cancelWorker()
		<-workerDone
	}

	// MIDDLEWARE
	authMiddleware := middleware.NewAuthMiddleware(config.Log, config.Config)

	routeConfig := route.RouteConfig{
		App:              config.App,
		AuthMiddleware:   authMiddleware,
		AuthHandler:      authHandler,
		CategoryHandler:  categoryHandler,
		QuickChatHandler: quickChatHandler,
		SettingHandler:   settingHandler,
		ChatHandler:      chatHandler,
	}

	routeConfig.Setup()

	config.App.Use(func(c *fiber.Ctx) error {
		return fiber.NewError(fiber.StatusNotFound, "Rute tidak ditemukan")
	})

	return stopIngestWorker
}
