package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cilo-chatbot/cilo-api/config"
	"github.com/cilo-chatbot/cilo-api/helper"
)

func main() {
	// Load .env for local development (no-op in Docker/Dokploy where real
	// environment variables are set and always take precedence).
	if err := helper.LoadDotEnv(); err != nil {
		fmt.Printf("warning: failed to load .env: %v\n", err)
	}

	viperConfig := config.NewViper()
	log := config.NewLogger(viperConfig)
	// Redis is created before the database so the boot-time knowledge seed
	// (DROID.md item 8) can enqueue its ingest job onto the shared client.
	redis := config.NewRedisConfig(viperConfig, log)
	db := config.NewDatabase(viperConfig, log, redis)
	validate := config.NewValidator(viperConfig)
	app := config.NewFiber(viperConfig, log)

	// Bootstrap wires all modules, registers routes, and starts the embedded
	// ingest worker (merged cilo-worker, DROID.md). The returned stop function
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
		log.Infof("cilo-api listening on :%d", webPort)
		serverErr <- app.Listen(fmt.Sprintf(":%d", webPort))
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		if err != nil {
			log.Fatalf("failed to start server: %v", err)
		}
	case sig := <-quit:
		log.Infof("shutdown signal received (%s)", sig)
	}

	// Graceful shutdown: stop accepting HTTP requests, then wait for the
	// ingest worker to finish its in-flight job before closing connections.
	if err := app.ShutdownWithTimeout(30 * time.Second); err != nil {
		log.Warnf("http server shutdown: %v", err)
	}
	stopIngestWorker()

	if err := redis.Close(); err != nil {
		log.Warnf("redis close: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		if err := sqlDB.Close(); err != nil {
			log.Warnf("database close: %v", err)
		}
	}
	log.Info("cilo-api stopped")
}
