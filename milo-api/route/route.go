package route

import (
	"github.com/gofiber/fiber/v2"

	"github.com/milo-chatbot/milo-api/app/auth"
	"github.com/milo-chatbot/milo-api/app/category"
	"github.com/milo-chatbot/milo-api/app/chat"
	"github.com/milo-chatbot/milo-api/app/quickchat"
	"github.com/milo-chatbot/milo-api/app/setting"
	"github.com/milo-chatbot/milo-api/docs"
	"github.com/milo-chatbot/milo-api/middleware"
)

// RouteConfig wires the HTTP surface of milo-api. Since the DROID.md
// fullstack split the admin app (milo-portal) owns every admin feature and
// talks to PostgreSQL/Cloudinary/Redis directly; milo-api keeps the chat/RAG
// API, the portal/mobile endpoints, SSO, and the ingest worker — the
// /v1/admin/* endpoints were removed together with the admin auth routes.
type RouteConfig struct {
	App              *fiber.App
	AuthMiddleware   middleware.AuthMiddleware
	AuthHandler      auth.AuthHandler
	CategoryHandler  category.CategoryHandler
	QuickChatHandler quickchat.QuickChatHandler
	SettingHandler   setting.SettingHandler
	ChatHandler      chat.ChatHandler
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
		c.Chat(base)
	}
}

// Public registers health, version, and API documentation endpoints.
func (c *RouteConfig) Public() {
	c.App.Get("/health", func(ctx *fiber.Ctx) error {
		return ctx.JSON(fiber.Map{"status": "ok"})
	})

	c.App.Get("/version", func(ctx *fiber.Ctx) error {
		return ctx.JSON(fiber.Map{"version": "1.0.0", "service": "milo-api"})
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

// Auth registers the SSO login for the employee portal (public) and the
// user /me endpoint (protected). The admin login lives in milo-portal since
// the fullstack split (DROID.md): it signs its own admin JWTs.
func (c *RouteConfig) Auth(base fiber.Router) {
	authRoute := base.Group("/auth")

	authRoute.Post("/sso", c.AuthHandler.SSO)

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

// Mobile registers the mobile path for the Flutter app (api-mobile.md:
// Base URL /api/v1/mobile/chatbot). The first endpoint of a new
// conversation is welcome (greeting + intro + quick chats served by the
// backend, name taken from the external token body
// {fullname, email, nik, userRole}); chat/conversations reuse the same
// handlers behind MobileAuth. The legacy /mobile prefix stays registered
// as an alias so existing clients keep working.
func (c *RouteConfig) Mobile(base fiber.Router) {
	for _, prefix := range []string{"/mobile", "/mobile/chatbot"} {
		mobileRoute := base.Group(prefix, c.AuthMiddleware.MobileAuth())

		mobileRoute.Get("/welcome", c.ChatHandler.Welcome)
		mobileRoute.Post("/chat", c.ChatHandler.SendMessage)
		mobileRoute.Post("/feedback", c.ChatHandler.Feedback)
		mobileRoute.Get("/conversations", c.ChatHandler.ListConversations)
		mobileRoute.Get("/conversations/:id", c.ChatHandler.GetConversation)
		mobileRoute.Delete("/conversations/:id", c.ChatHandler.DeleteConversation)
	}
}

// Chat registers user chat endpoints behind UserAuth.
func (c *RouteConfig) Chat(base fiber.Router) {
	chatRoute := base.Group("/chat", c.AuthMiddleware.UserAuth())

	chatRoute.Post("/", c.ChatHandler.SendMessage)
	chatRoute.Post("/messages", c.ChatHandler.SendMessage)
	// DROID.md fix-list: diagnostic preview of the retrieval scores (FAQ &
	// document vector similarity vs the system threshold) for Postman &
	// Swagger — no message rows, no cache, no LLM-1 tokens.
	chatRoute.Post("/retrieval-preview", c.ChatHandler.RetrievalPreview)
	// DROID.md fix-list: fitur feedback bermanfaat/tidak bermanfaat.
	chatRoute.Post("/feedback", c.ChatHandler.Feedback)
	chatRoute.Get("/conversations", c.ChatHandler.ListConversations)
	chatRoute.Get("/conversations/:id", c.ChatHandler.GetConversation)
	chatRoute.Delete("/conversations/:id", c.ChatHandler.DeleteConversation)
}
