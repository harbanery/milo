package main

import (
	"fmt"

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
	db := config.NewDatabase(viperConfig, log)
	validate := config.NewValidator(viperConfig)
	redis := config.NewRedisConfig(viperConfig, log)
	app := config.NewFiber(viperConfig, log)

	config.Bootstrap(&config.BootstrapConfig{
		DB:       db,
		App:      app,
		Log:      log,
		Validate: validate,
		Config:   viperConfig,
		Redis:    redis,
	})

	webPort := viperConfig.GetInt("app_port")
	err := app.Listen(fmt.Sprintf(":%d", webPort))
	if err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}
