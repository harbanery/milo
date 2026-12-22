package config

import (
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"

	"github.com/milo-chatbot/milo-api/middleware"
)

func NewFiber(viper *viper.Viper, log *logrus.Logger) *fiber.App {
	return fiber.New(fiber.Config{
		AppName:      "milo-api",
		BodyLimit:    32 * 1024 * 1024, // 32MB, allows 25MB document uploads
		ErrorHandler: middleware.NewErrorHandler(log),
	})
}
