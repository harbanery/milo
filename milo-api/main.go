package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/milo-chatbot/milo-api/config"
	"github.com/milo-chatbot/milo-api/helper"
)

func main() {
	// Load .env for local development (no-op in Docker/Dokploy where real
	// environment variables are set and always take precedence). The failure
	// is logged through logrus once the logger exists (DROID.md fix-list
	// "logger logrus" #3: every log follows the chat format).
	dotenvErr := helper.LoadDotEnv()

	viperConfig := config.NewViper()
	log := config.NewLogger(viperConfig)
	sessionID := helper.GenerateSessionID()
	module := "MAIN"
	if dotenvErr != nil {
		// Degraded-but-continuing: real environment variables may still be
		// set, so a missing local .env file only warns.
		log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"step": "load .env", "error": dotenvErr.Error()})).Warn("")
	}
	redis := config.NewRedisConfig(viperConfig, log)
	db := config.NewDatabase(viperConfig, log)
	validate := config.NewValidator(viperConfig)
	app := config.NewFiber(viperConfig, log)

	// Bootstrap wires all modules, registers routes, and starts the embedded
	// ingest worker (merged milo-worker, DROID.md). The returned stop function
	// cancels the worker loop and waits for the in-flight job to finish.
	stopIngestWorker := config.Bootstrap(&config.BootstrapConfig{
		DB:       db,
		App:      app,
		Log:      log,
		Validate: validate,
		Config:   viperConfig,
		Redis:    redis,
	})

	webPort := viperConfig.GetInt("app_port")

	// Serve until a termination signal arrives (or Listen fails).
	serverErr := make(chan error, 1)
	go func() {
		// Starting counts as "request" (DROID.md fix-list "logger logrus" #3).
		log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"step": "listen", "port": webPort})).Info("")
		serverErr <- app.Listen(fmt.Sprintf(":%d", webPort))
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		if err != nil {
			log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Fatal("")
		}
	case sig := <-quit:
		log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"step": "shutdown", "signal": sig.String()})).Info("")
	}

	// Graceful shutdown: stop accepting HTTP requests, then wait for the
	// ingest worker to finish its in-flight job before closing connections.
	if err := app.ShutdownWithTimeout(30 * time.Second); err != nil {
		// Degraded-but-continuing: the process still closes the remaining
		// connections below, so a shutdown timeout only warns.
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "http shutdown", "error": err.Error()})).Warn("")
	}
	stopIngestWorker()

	if err := redis.Close(); err != nil {
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "redis close", "error": err.Error()})).Warn("")
	}
	if sqlDB, err := db.DB(); err == nil {
		if err := sqlDB.Close(); err != nil {
			log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "database close", "error": err.Error()})).Warn("")
		}
	}
	log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"status": "stopped"})).Info("")
}
