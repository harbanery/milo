// Command dbcheck is a one-off diagnostic (run with `go run ./tools/dbcheck`)
// that lists the migrated tables in the cilo schema and reports whether the
// pgvector extension is available on the target PostgreSQL server, plus the
// server version and whether the current role may create extensions.
package main

import (
	"fmt"
	"os"

	"github.com/cilo-chatbot/cilo-api/helper"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// openDB connects using DATABASE_URL + helper.NormalizeDSN (no migration).
func openDB() (*gorm.DB, error) {
	raw := os.Getenv("DATABASE_URL")
	if raw == "" {
		return nil, fmt.Errorf("DATABASE_URL is not set")
	}
	dsn, _, err := helper.NormalizeDSN(raw)
	if err != nil {
		return nil, fmt.Errorf("normalize dsn: %w", err)
	}
	return gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
}

func main() {
	if err := helper.LoadDotEnv(); err != nil {
		fmt.Printf("warning: .env: %v\n", err)
	}

	db, err := openDB()
	if err != nil {
		fmt.Printf("CONNECT_ERROR: %v\n", err)
		os.Exit(1)
	}

	var serverVersion string
	if err := db.Raw("SHOW server_version").Scan(&serverVersion).Error; err == nil {
		fmt.Printf("SERVER_VERSION: %s\n", serverVersion)
	}

	var user string
	var super bool
	if err := db.Raw("SELECT current_user, (SELECT rolsuper FROM pg_roles WHERE rolname = current_user)").Row().Scan(&user, &super); err == nil {
		fmt.Printf("CURRENT_USER: %s (superuser=%v)\n", user, super)
	}

	var tables []string
	if err := db.Raw(
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema = 'cilo' ORDER BY table_name`).Scan(&tables).Error; err != nil {
		fmt.Printf("QUERY_ERROR: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("TABLES_IN_SCHEMA_CILO (%d):\n", len(tables))
	for _, t := range tables {
		fmt.Printf("  - cilo.%s\n", t)
	}

	var available string
	if err := db.Raw(
		`SELECT COALESCE(string_agg(name, ', '),'(none)')
		 FROM pg_available_extensions WHERE name = 'vector'`).Scan(&available).Error; err == nil {
		if available == "(none)" {
			fmt.Println("PGVECTOR: NOT AVAILABLE on this server — the pgvector binaries are missing at the OS level")
			fmt.Printf("  fix A (Docker/Dokploy): switch the Postgres service image to pgvector/pgvector:pg%s (same major version), keep the data volume\n", majorVersion(serverVersion))
			fmt.Println("  fix B (Debian/Ubuntu VM): sudo apt-get install -y postgresql-<major>-pgvector   (repo PGDG)")
			fmt.Println("  then restart cilo-api: it runs CREATE EXTENSION IF NOT EXISTS vector + creates cilo.chunk_embeddings automatically")
		} else {
			fmt.Printf("PGVECTOR: available (%s)\n", available)
			if err := db.Exec("CREATE EXTENSION IF NOT EXISTS vector").Error; err != nil {
				fmt.Printf("CREATE_EXTENSION_ERROR: %v\n", err)
			} else {
				fmt.Println("PGVECTOR: installed (CREATE EXTENSION IF NOT EXISTS ran OK)")
			}
		}
	}

	var counts []struct {
		Table string `json:"table"`
		Total int64  `json:"total"`
	}
	// Table names must match the entity TableName() values (cilo.users,
	// cilo.system_settings, ...) — "admins"/"settings" no longer exist.
	for _, t := range []string{"users", "system_settings", "categories", "quick_chats"} {
		var n int64
		if err := db.Raw(fmt.Sprintf("SELECT count(*) FROM cilo.%s", t)).Scan(&n).Error; err == nil {
			counts = append(counts, struct {
				Table string `json:"table"`
				Total int64  `json:"total"`
			}{t, n})
		}
	}
	fmt.Println("SEED_COUNTS:")
	for _, c := range counts {
		fmt.Printf("  - %s: %d rows\n", c.Table, c.Total)
	}
}

// majorVersion extracts the major part ("17.11" -> "17") for package/image names.
func majorVersion(serverVersion string) string {
	major := ""
	for _, r := range serverVersion {
		if r >= '0' && r <= '9' {
			major += string(r)
			continue
		}
		break
	}
	if major == "" {
		return "17"
	}
	return major
}
