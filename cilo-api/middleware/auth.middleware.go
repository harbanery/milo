package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"

	"github.com/cilo-chatbot/cilo-api/helper"
)

const claimsLocalKey = "cilo.claims"

type AuthMiddleware interface {
	AdminAuth() fiber.Handler
	UserAuth() fiber.Handler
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
