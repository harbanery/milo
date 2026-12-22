package config

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"

	"github.com/milo-chatbot/milo-api/helper"
)

func NewRedisConfig(viper *viper.Viper, log *logrus.Logger) *redis.Client {
	// DROID.md fix-list (logger logrus #3): config/boot logs follow the
	// chat format too — starting counts as "request", the outcome as
	// "response" (Fatal for a config that stops the process, Warn for a
	// degraded-but-continuing state).
	sessionID := helper.GenerateSessionID()
	module := "REDIS CONFIG"
	log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"redis_url": viper.GetString("redis_url")})).Info("")

	options, err := redis.ParseURL(viper.GetString("redis_url"))
	if err != nil {
		log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Fatal("")
	}

	client := redis.NewClient(options)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = client.Ping(ctx).Result()
	if err != nil {
		log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadGateway, err))).Warn("")
	} else {
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"status": "connected"})).Info("")
	}

	return client
}
