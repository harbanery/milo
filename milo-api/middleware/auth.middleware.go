package middleware

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"

	"github.com/milo-chatbot/milo-api/helper"
)

const claimsLocalKey = "milo.claims"
const mobileClaimsLocalKey = "milo.mobile_claims"

type AuthMiddleware interface {
	AdminAuth() fiber.Handler
	UserAuth() fiber.Handler
	MobileAuth() fiber.Handler
}

type authMiddleware struct {
	Log    *logrus.Logger
	Config *viper.Viper
}

func NewAuthMiddleware(log *logrus.Logger, config *viper.Viper) AuthMiddleware {
	return &authMiddleware{
		Log:    log,
		Config: config,
	}
}

func (m *authMiddleware) AdminAuth() fiber.Handler {
	return m.requireRole("admin")
}

func (m *authMiddleware) UserAuth() fiber.Handler {
	return m.requireRole("user")
}

// MobileAuth guards the mobile routes (api-mobile.md: Base URL
// /api/v1/mobile/chatbot). It follows the coffice-chatbot smart-JWT
// pattern: the external C-Office token (body holds
// fullname/email/nik/userRole) is decoded WITHOUT verification first; when
// that fails it falls back to the internal verified user token so the web
// portal can call the same endpoints. Error messages mirror the api-mobile
// middleware contract verbatim ("Missing Authorization header",
// "Invalid Authorization headerExpected 'Bearer <token>'",
// "Invalid token format<detail>", "Invalid token payloadMissing or empty
// nik in token").
func (m *authMiddleware) MobileAuth() fiber.Handler {
	return func(c *fiber.Ctx) error {
		header := c.Get("Authorization")
		if header == "" {
			return fiber.NewError(fiber.StatusUnauthorized, "Missing Authorization header")
		}
		if !strings.HasPrefix(header, "Bearer ") {
			return fiber.NewError(fiber.StatusUnauthorized, "Invalid Authorization headerExpected 'Bearer <token>'")
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))

		mobileClaims, mobileErr := helper.DecodeMobileToken(token)
		if mobileErr == nil {
			c.Locals(mobileClaimsLocalKey, mobileClaims)
			return c.Next()
		}

		claims, err := helper.ParseToken(m.Config.GetString("jwt_secret"), token)
		if err == nil {
			if claims.Role != "user" {
				return fiber.NewError(fiber.StatusForbidden, "Akses ditolak untuk peran ini")
			}
			c.Locals(claimsLocalKey, claims)
			return c.Next()
		}

		// Neither token kind parsed — report the external-token failure per
		// the api-mobile.md middleware contract.
		if errors.Is(mobileErr, helper.ErrMobileTokenPayload) {
			return fiber.NewError(fiber.StatusUnauthorized, "Invalid token payload"+mobileErr.Error())
		}
		return fiber.NewError(fiber.StatusUnauthorized, "Invalid token format"+mobileErr.Error())
	}
}

func (m *authMiddleware) requireRole(role string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		header := c.Get("Authorization")
		if header == "" || !strings.HasPrefix(header, "Bearer ") {
			return fiber.NewError(fiber.StatusUnauthorized, "Token tidak ditemukan")
		}

		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		claims, err := helper.ParseToken(m.Config.GetString("jwt_secret"), token)
		if err != nil {
			return fiber.NewError(fiber.StatusUnauthorized, "Token tidak valid atau kedaluwarsa")
		}

		if claims.Role != role {
			return fiber.NewError(fiber.StatusForbidden, "Akses ditolak untuk peran ini")
		}

		c.Locals(claimsLocalKey, claims)
		return c.Next()
	}
}

// GetClaims extracts JWT claims set by the auth middleware (nil when absent).
func GetClaims(c *fiber.Ctx) *helper.JwtClaims {
	claims, ok := c.Locals(claimsLocalKey).(*helper.JwtClaims)
	if !ok {
		return nil
	}
	return claims
}

// GetMobileClaims extracts the external C-Office token body set by
// MobileAuth (nil when the request used an internal token instead).
func GetMobileClaims(c *fiber.Ctx) *helper.MobileClaims {
	claims, ok := c.Locals(mobileClaimsLocalKey).(*helper.MobileClaims)
	if !ok {
		return nil
	}
	return claims
}
