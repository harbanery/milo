package middleware

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/sirupsen/logrus"

	"github.com/cilo-chatbot/cilo-api/helper"
)

// NewRecoverMiddleware recovers from panics inside handlers.
func NewRecoverMiddleware() fiber.Handler {
	return recover.New()
}

// NewErrorHandler renders every error using the standard response envelope.
func NewErrorHandler(log *logrus.Logger) fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error {
		code := fiber.StatusInternalServerError
		message := "Terjadi kesalahan pada server"

		var fiberErr *fiber.Error
		if errors.As(err, &fiberErr) {
			code = fiberErr.Code
			message = fiberErr.Message
			if message == "" {
				message = http.StatusText(code)
			}
		} else {
			// DROID.md fix-list (logger logrus #3): unhandled errors follow
			// the chat log format — a failed response, so Error (not Warn).
			log.WithFields(helper.LogFields(helper.GenerateSessionID(), "ERROR MIDDLEWARE", "response", fiber.Map{
				"method": c.Method(),
				"path":   c.Path(),
				"error":  err.Error(),
			})).Error("")
		}

		return helper.Fail(c, code, message)
	}
}
