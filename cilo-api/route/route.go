package route

import (
	"github.com/gofiber/fiber/v2"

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
	"github.com/cilo-chatbot/cilo-api/docs"
	"github.com/cilo-chatbot/cilo-api/middleware"
)

type RouteConfig struct {
	App                 *fiber.App
	AuthMiddleware      middleware.AuthMiddleware
	AuthHandler         auth.AuthHandler
	DocumentHandler     document.DocumentHandler
	FaqHandler          faq.FaqHandler
	ConversationHandler conversation.ConversationHandler
	AuditHandler        audit.AuditHandler
	CategoryHandler     category.CategoryHandler
	QuickChatHandler    quickchat.QuickChatHandler
	SettingHandler      setting.SettingHandler
	DashboardHandler    dashboard.DashboardHandler
	NotificationHandler notification.NotificationHandler
	IngestHandler       ingest.IngestHandler
	ChatHandler         chat.ChatHandler
}

func (c *RouteConfig) Setup() {
	c.Public()
	// Every versioned endpoint is registered under both /v1 (used by the web
	// frontends and DEPLOY.md) and /api/v1 (the URL prefix written in the
	// DROID.md API spec, e.g. POST /api/v1/chat/messages for the Flutter
	// client). Both prefixes serve the exact same handlers.
	for _, prefix := range []string{"/v1", "/api/v1"} {
		base := c.App.Group(prefix)
		c.Auth(base)
		c.Portal(base)
		c.Mobile(base)
		c.Admin(base)
		c.Chat(base)
	}
}

// Public registers health, version, and API documentation endpoints.
func (c *RouteConfig) Public() {
	c.App.Get("/health", func(ctx *fiber.Ctx) error {
		return ctx.JSON(fiber.Map{"status": "ok"})
	})

	c.App.Get("/version", func(ctx *fiber.Ctx) error {
		return ctx.JSON(fiber.Map{"version": "1.0.0", "service": "cilo-api"})
	})

	// API documentation (DROID.md: swagger + postman).
	c.App.Get("/swagger.json", func(ctx *fiber.Ctx) error {
		ctx.Set(fiber.HeaderContentType, "application/json")
		return ctx.Send(docs.OpenAPISpec)
	})
	c.App.Get("/swagger", func(ctx *fiber.Ctx) error {
		ctx.Set(fiber.HeaderContentType, "text/html; charset=utf-8")
		return ctx.SendString(docs.SwaggerUIPage)
	})
}

// Auth registers login/SSO endpoints (public) and /me endpoints (protected).
func (c *RouteConfig) Auth(base fiber.Router) {
	authRoute := base.Group("/auth")

	authRoute.Post("/admin/login", c.AuthHandler.AdminLogin)
	authRoute.Post("/sso", c.AuthHandler.SSO)

	authRoute.Get("/admin/me", c.AuthMiddleware.AdminAuth(), c.AuthHandler.AdminMe)
	authRoute.Get("/me", c.AuthMiddleware.UserAuth(), c.AuthHandler.UserMe)
}

// Portal registers public portal endpoints (no auth) and the authenticated
// welcome payload for new conversations (DROID.md).
func (c *RouteConfig) Portal(base fiber.Router) {
	portalRoute := base.Group("/portal")

	portalRoute.Get("/quick-chats", c.QuickChatHandler.PortalList)
	portalRoute.Get("/contacts", c.CategoryHandler.PortalContacts)
	portalRoute.Get("/config", c.SettingHandler.PortalConfig)
	portalRoute.Get("/welcome", c.AuthMiddleware.UserAuth(), c.ChatHandler.Welcome)
}

// Mobile registers the /mobile path for the Flutter app (DROID.md). The
// first endpoint of a new conversation is welcome (greeting + intro + quick
// chats served by the backend, name taken from the external token body
// {fullname, email, nik, userRole}); chat/conversations reuse the same
// handlers behind MobileAuth.
func (c *RouteConfig) Mobile(base fiber.Router) {
	mobileRoute := base.Group("/mobile", c.AuthMiddleware.MobileAuth())

	mobileRoute.Get("/welcome", c.ChatHandler.Welcome)
	mobileRoute.Post("/chat", c.ChatHandler.SendMessage)
	mobileRoute.Post("/feedback", c.ChatHandler.Feedback)
	mobileRoute.Get("/conversations", c.ChatHandler.ListConversations)
	mobileRoute.Get("/conversations/:id", c.ChatHandler.GetConversation)
	mobileRoute.Delete("/conversations/:id", c.ChatHandler.DeleteConversation)
}

// Admin registers all admin endpoints behind AdminAuth.
func (c *RouteConfig) Admin(base fiber.Router) {
	adminRoute := base.Group("/admin", c.AuthMiddleware.AdminAuth())

	// Documents
	documentRoute := adminRoute.Group("/documents")
	documentRoute.Get("/", c.DocumentHandler.List)
	documentRoute.Post("/", c.DocumentHandler.Create)
	documentRoute.Get("/:id", c.DocumentHandler.GetByID)
	documentRoute.Put("/:id", c.DocumentHandler.Update)
	documentRoute.Delete("/:id", c.DocumentHandler.Delete)
	documentRoute.Post("/:id/reindex", c.DocumentHandler.Reindex)

	// FAQs
	faqRoute := adminRoute.Group("/faqs")
	faqRoute.Get("/", c.FaqHandler.List)
	faqRoute.Post("/", c.FaqHandler.Create)
	faqRoute.Get("/:id", c.FaqHandler.GetByID)
	faqRoute.Put("/:id", c.FaqHandler.Update)
	faqRoute.Delete("/:id", c.FaqHandler.Delete)

	// Conversations
	conversationRoute := adminRoute.Group("/conversations")
	conversationRoute.Get("/", c.ConversationHandler.List)
	conversationRoute.Get("/:id", c.ConversationHandler.GetDetail)

	// Audit logs
	adminRoute.Get("/audit-logs", c.AuditHandler.List)

	// Categories
	categoryRoute := adminRoute.Group("/categories")
	categoryRoute.Get("/", c.CategoryHandler.List)
	categoryRoute.Post("/", c.CategoryHandler.Create)
	categoryRoute.Get("/:id", c.CategoryHandler.GetByID)
	categoryRoute.Put("/:id", c.CategoryHandler.Update)
	categoryRoute.Delete("/:id", c.CategoryHandler.Delete)

	// Quick chats
	quickChatRoute := adminRoute.Group("/quick-chats")
	quickChatRoute.Get("/", c.QuickChatHandler.List)
	quickChatRoute.Post("/", c.QuickChatHandler.Create)
	quickChatRoute.Put("/:id", c.QuickChatHandler.Update)
	quickChatRoute.Delete("/:id", c.QuickChatHandler.Delete)

	// Quick chat categories (Master Chat Cepat tags)
	quickChatCategoryRoute := adminRoute.Group("/quick-chat-categories")
	quickChatCategoryRoute.Get("/", c.QuickChatHandler.ListCategories)
	quickChatCategoryRoute.Post("/", c.QuickChatHandler.CreateCategory)
	quickChatCategoryRoute.Put("/:id", c.QuickChatHandler.UpdateCategory)
	quickChatCategoryRoute.Delete("/:id", c.QuickChatHandler.DeleteCategory)

	// Settings
	settingRoute := adminRoute.Group("/settings")
	settingRoute.Get("/", c.SettingHandler.List)
	settingRoute.Put("/", c.SettingHandler.Update)

	// Dashboard
	adminRoute.Get("/dashboard", c.DashboardHandler.GetMetrics)

	// Embedded ingest worker status (merged cilo-worker, DROID.md)
	adminRoute.Get("/worker", c.IngestHandler.WorkerStatus)

	// Notifications (DROID.md admin menu 5)
	notificationRoute := adminRoute.Group("/notifications")
	notificationRoute.Get("/", c.NotificationHandler.List)
	notificationRoute.Get("/unread-count", c.NotificationHandler.UnreadCount)
	notificationRoute.Put("/read-all", c.NotificationHandler.MarkAllRead)
	notificationRoute.Put("/:id/read", c.NotificationHandler.MarkRead)
}

// Chat registers user chat endpoints behind UserAuth.
func (c *RouteConfig) Chat(base fiber.Router) {
	chatRoute := base.Group("/chat", c.AuthMiddleware.UserAuth())

	chatRoute.Post("/", c.ChatHandler.SendMessage)
	chatRoute.Post("/messages", c.ChatHandler.SendMessage)
	// DROID.md fix-list: fitur feedback bermanfaat/tidak bermanfaat.
	chatRoute.Post("/feedback", c.ChatHandler.Feedback)
	chatRoute.Get("/conversations", c.ChatHandler.ListConversations)
	chatRoute.Get("/conversations/:id", c.ChatHandler.GetConversation)
	chatRoute.Delete("/conversations/:id", c.ChatHandler.DeleteConversation)
}
