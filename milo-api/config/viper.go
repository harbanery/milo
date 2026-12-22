package config

import (
	"github.com/spf13/viper"
)

// NewViper loads configuration from environment variables only.
// Env var names match SPEC section 1 exactly (APP_PORT, DATABASE_URL, ...).
func NewViper() *viper.Viper {
	config := viper.New()

	config.AutomaticEnv()

	config.SetDefault("app_port", "3081")
	config.SetDefault("app_env", "development")
	config.SetDefault("database_url", "")
	config.SetDefault("redis_url", "redis://localhost:6379/0")
	config.SetDefault("jwt_secret", "change-me")
	config.SetDefault("jwt_ttl_hours", 24)
	config.SetDefault("sso_dev_mode", true)
	config.SetDefault("sso_base_url", "")
	config.SetDefault("sso_api_key", "")
	config.SetDefault("cloudinary_url", "")
	// MINIO_* is the S3-compatible storage fallback (DROID.md fix-list
	// minio): active only when CLOUDINARY_URL is empty.
	config.SetDefault("minio_endpoint", "")
	config.SetDefault("minio_access_key", "")
	config.SetDefault("minio_secret_key", "")
	config.SetDefault("minio_bucket", "")
	config.SetDefault("minio_ssl", false)
	// Signing region of the MinIO server (presigning stays local with a
	// known region instead of HEADing the bucket first).
	config.SetDefault("minio_region", "us-east-1")
	config.SetDefault("gemini_api_key", "")
	config.SetDefault("gemini_embedding_api_key", "")
	config.SetDefault("gemini_model", "gemini-flash-lite-latest")
	config.SetDefault("gemini_embedding_model", "gemini-embedding-001")
	// GEMINI_BASE_URL routes both LLMs through a custom REST host (e.g. the
	// gemini-bypass.vercel.app proxy) instead of the official endpoint.
	config.SetDefault("gemini_base_url", "https://generativelanguage.googleapis.com")
	config.SetDefault("admin_email", "admin@milo.id")
	// Since the DROID.md fullstack split, milo-portal (3080) talks to
	// PostgreSQL/Cloudinary/Redis directly — only the portal (3082) still
	// calls milo-api cross-origin.
	config.SetDefault("cors_origins", "http://localhost:3082")
	// Merged milo-worker (DROID.md): run the ingest loop inside milo-api.
	// Set false to disable it (e.g. when scaling API replicas).
	config.SetDefault("ingest_worker_enabled", true)
	// DROID.md fix-list (pdf dengan gambar): scanned/image-only PDFs are
	// re-extracted through Gemini vision before chunking; false restores the
	// old behavior of failing such documents.
	config.SetDefault("ingest_vision_fallback", true)

	return config
}
