package config

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const (
	dbMaxOpenConns    = 5
	dbMaxIdleConns    = 2
	dbConnMaxLifetime = 30 * time.Minute
)

// NewDatabase connects Gorm to PostgreSQL using the normalized DSN.
// It does NOT run AutoMigrate — cilo-api owns all migrations (SPEC section 6).
// On boot it only ensures the schema exists, tries to enable pgvector, and
// warns clearly when the cilo tables (cilo-api migrations) are still missing.
func NewDatabase(cfg *Config, log *logrus.Logger) *gorm.DB {
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		log.Fatal("DATABASE_URL is required")
	}

	dsn, schema := NormalizeDSN(cfg.DatabaseURL)
	log.Debugf("database schema in use: %s", schema)

	level := gormlogger.Warn
	if cfg.AppEnv == "development" {
		level = gormlogger.Info
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: gormlogger.Default.LogMode(level),
	})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("failed to obtain database handle: %v", err)
	}
	sqlDB.SetMaxOpenConns(dbMaxOpenConns)
	sqlDB.SetMaxIdleConns(dbMaxIdleConns)
	sqlDB.SetConnMaxLifetime(dbConnMaxLifetime)

	pingCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		log.Fatalf("failed to ping database: %v", err)
	}
	log.Infof("connected to database (schema %s)", schema)

	// SPEC section 1 DSN note: ensure the schema exists on boot.
	if err := db.Exec(fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", quoteIdent(schema))).Error; err != nil {
		log.Fatalf("failed to ensure schema %s exists: %v", schema, err)
	}

	// SPEC section 1: enable pgvector; log a clear warning and continue if unavailable.
	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS vector").Error; err != nil {
		log.Warnf("pgvector extension is not available: %v — embedding writes will fail until it is installed", err)
	}

	// cilo-api owns migrations; warn (do not fail) when its tables are absent.
	var regclass *string
	if err := db.Raw("SELECT to_regclass($1)", schema+".documents").Scan(&regclass).Error; err == nil && regclass == nil {
		log.Warnf("table %s.documents not found — start cilo-api first so migrations run; ingest jobs will fail until then", schema)
	}

	return db
}

// NormalizeDSN converts a Prisma-style DATABASE_URL
// (postgres://user:pass@host:5432/db?schema=cilo&connection_limit=5) into a
// pgx-compatible DSN: it strips the `schema` and `connection_limit` params,
// extracts the schema name (default "cilo"), and appends the URL-encoded
// options=-c search_path=<schema>,public parameter (SPEC section 1).
func NormalizeDSN(raw string) (dsn string, schema string) {
	const defaultSchema = "cilo"

	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", defaultSchema
	}

	u, err := url.Parse(raw)
	if err != nil {
		// Not a URL: hand it over untouched and let the driver decide.
		return raw, defaultSchema
	}

	schema = defaultSchema
	q := u.Query()
	if s := strings.TrimSpace(q.Get("schema")); s != "" {
		schema = s
	}
	q.Del("schema")
	q.Del("connection_limit")
	q.Del("options") // search_path is (re)appended below on purpose
	u.RawQuery = q.Encode()

	options := fmt.Sprintf("-c search_path=%s,public", schema)
	if u.RawQuery != "" {
		u.RawQuery += "&"
	}
	// Escape exactly as the SPEC example shows:
	// options=-c%20search_path%3Dcilo%2Cpublic
	encoded := url.QueryEscape(options)               // -c+search_path%3Dcilo%2Cpublic
	encoded = strings.ReplaceAll(encoded, "+", "%20") // + → %20
	u.RawQuery += "options=" + encoded

	return u.String(), schema
}

// quoteIdent wraps s as a safely quoted PostgreSQL identifier.
func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
