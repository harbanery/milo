package config

import (
	"github.com/spf13/viper"
)

// Config holds every environment variable cilo-worker needs (SPEC section 1).
type Config struct {
	AppPort     string
	AppEnv      string
	DatabaseURL string
	RedisURL    string
	// GeminiEmbeddingAPIKey serves LLM-2 (embedding); empty means reuse
	// GEMINI_API_KEY (see NewViper fallback).
	GeminiEmbeddingAPIKey string
	GeminiAPIKey          string
	GeminiModel           string
	GeminiEmbeddingModel  string
}

// NewViper reads configuration from the environment only (SPEC: env-only,
// read via viper with AutomaticEnv). Defaults follow SPEC section 1.
func NewViper() *Config {
	v := viper.New()
	v.AutomaticEnv()

	v.SetDefault("APP_PORT", "3083")
	v.SetDefault("APP_ENV", "development")
	v.SetDefault("GEMINI_MODEL", "gemini-2.0-flash")
	v.SetDefault("GEMINI_EMBEDDING_API_KEY", "")
	v.SetDefault("GEMINI_EMBEDDING_MODEL", "text-embedding-004")

	// LLM-2 (embedding) may use its own key; when empty it falls back to the
	// shared GEMINI_API_KEY.
	embeddingAPIKey := v.GetString("GEMINI_EMBEDDING_API_KEY")
	if embeddingAPIKey == "" {
		embeddingAPIKey = v.GetString("GEMINI_API_KEY")
	}

	return &Config{
		AppPort:               v.GetString("APP_PORT"),
		AppEnv:                v.GetString("APP_ENV"),
		DatabaseURL:           v.GetString("DATABASE_URL"),
		RedisURL:              v.GetString("REDIS_URL"),
		GeminiEmbeddingAPIKey: embeddingAPIKey,
		GeminiAPIKey:          v.GetString("GEMINI_API_KEY"),
		GeminiModel:           v.GetString("GEMINI_MODEL"),
		GeminiEmbeddingModel:  v.GetString("GEMINI_EMBEDDING_MODEL"),
	}
}
