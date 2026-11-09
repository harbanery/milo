package config

import (
	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"

	"github.com/cilo-chatbot/cilo-api/middleware"
)

func NewFiber(viper *viper.Viper, log *logrus.Logger) *fiber.App {
	return fiber.New(fiber.Config{
		AppName:      "cilo-api",
		BodyLimit:    32 * 1024 * 1024, // 32MB, allows 25MB document uploads
		ErrorHandler: middleware.NewErrorHandler(log),
	})
}
