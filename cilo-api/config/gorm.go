package config

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

var schemaNamePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func NewDatabase(viper *viper.Viper, log *logrus.Logger) *gorm.DB {
	rawURL := viper.GetString("database_url")
	if rawURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	dsn, schema, err := helper.NormalizeDSN(rawURL)
	if err != nil {
		log.Fatalf("invalid DATABASE_URL: %v", err)
	}
	log.Infof("database schema: %s", schema)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.New(&logrusWriter{Logger: log}, logger.Config{
			SlowThreshold:             3 * time.Second,
			Colorful:                  false,
			IgnoreRecordNotFoundError: true,
			ParameterizedQueries:      true,
			LogLevel:                  logger.Warn,
		}),
	})
	if err != nil {
		log.Fatalf("failed to connect database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("failed to access underlying database connection: %v", err)
	}
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	ensureSchema(db, schema, log)
	ensureVectorExtension(db, log)
	migrateSchema(db, log)
	seedDatabase(db, viper, log)

	return db
}

type logrusWriter struct {
	Logger *logrus.Logger
}

func (l *logrusWriter) Printf(message string, args ...interface{}) {
	l.Logger.Tracef(message, args...)
}

func ensureSchema(db *gorm.DB, schema string, log *logrus.Logger) {
	if !schemaNamePattern.MatchString(schema) {
		log.Fatalf("invalid database schema name: %s", schema)
	}
	if err := db.Exec(fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", schema)).Error; err != nil {
		log.Fatalf("failed to create schema %s: %v", schema, err)
	}
}

// ensureVectorExtension installs the pgvector extension. The DROID.md schema
// stores the embeddings on document_chunks.embedding and faqs.embedding, so the
// extension is mandatory: without it those tables cannot be created.
func ensureVectorExtension(db *gorm.DB, log *logrus.Logger) {
	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS vector").Error; err != nil {
		log.Errorf("pgvector extension is not available: %v", err)
		log.Fatal("pgvector is required by the cilo schema (document_chunks.embedding, faqs.embedding). " +
			"Install it on the database server: Docker -> use image pgvector/pgvector (same Postgres major version); " +
			"Debian/Ubuntu -> apt-get install postgresql-<major>-pgvector, then restart cilo-api. " +
			"Verify with: go run ./tools/dbcheck")
	}
}

// obsoleteTables are tables created by earlier schema revisions that are no
// longer part of the DROID.md 14-table design. They are dropped on migration
// so the schema stays exact.
var obsoleteTables = []string{
	"cilo.chunk_embeddings",
	"cilo.citations",
	"cilo.feedbacks",
	"cilo.settings",
	"cilo.admins",
}

// migrateSchema brings the cilo schema to the DROID.md 14-table design.
//
// Earlier revisions used different column names (messages.role/content,
// documents.index_status, ...). GORM's AutoMigrate adds columns but never
// renames them, so when an incompatible table is detected the affected schema
// is dropped first and recreated (DROID.md explicitly allows resetting the
// dev database). Detection is idempotent: once the new schema is in place no
// further drops happen.
func migrateSchema(db *gorm.DB, log *logrus.Logger) {
	for _, table := range obsoleteTables {
		if err := db.Migrator().DropTable(table); err != nil {
			log.Warnf("failed to drop obsolete table %s: %v", table, err)
		}
	}

	if needsSchemaReset(db) {
		log.Warn("incompatible cilo schema detected (pre-DROID.md layout): dropping and recreating the 14 tables")
		if err := db.Migrator().DropTable(knownTables()...); err != nil {
			log.Fatalf("failed to reset cilo schema: %v", err)
		}
	}

	targets := knownTables()
	if err := db.AutoMigrate(targets...); err != nil {
		log.Fatalf("failed to migrate database: %v", err)
	}

	// HNSW cosine indexes for fast semantic search (DROID.md: similarity
	// search over document_chunks.embedding and faqs.embedding).
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS document_chunks_embedding_hnsw
		ON cilo.document_chunks USING hnsw (embedding vector_cosine_ops)`).Error; err != nil {
		log.Warnf("could not create document_chunks hnsw index: %v", err)
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS faqs_embedding_hnsw
		ON cilo.faqs USING hnsw (embedding vector_cosine_ops)`).Error; err != nil {
		log.Warnf("could not create faqs hnsw index: %v", err)
	}

	// Partial unique indexes for nullable-unique fields: empty values may
	// repeat, non-empty values must be unique.
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS quick_chats_shortcut_unique
		ON cilo.quick_chats (LOWER(shortcut)) WHERE shortcut <> ''`).Error; err != nil {
		log.Warnf("could not create quick_chats shortcut unique index: %v", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS users_nik_unique
		ON cilo.users (nik) WHERE nik <> ''`).Error; err != nil {
		log.Warnf("could not create users nik unique index: %v", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS categories_code_unique
		ON cilo.categories (code) WHERE code <> ''`).Error; err != nil {
		log.Warnf("could not create categories code unique index: %v", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS conversations_code_unique
		ON cilo.conversations (code) WHERE code <> ''`).Error; err != nil {
		log.Warnf("could not create conversations code unique index: %v", err)
	}

	log.Infof("database migration completed (%d tables)", len(targets))
}

// knownTables returns the 14 DROID.md tables as GORM models.
func knownTables() []any {
	return []any{
		&entity.User{},
		&entity.Category{},
		&entity.QuickChatCategory{},
		&entity.QuickChat{},
		&entity.SystemSetting{},
		&entity.Conversation{},
		&entity.Message{},
		&entity.MessageCitation{},
		&entity.Document{},
		&entity.DocumentChunk{},
		&entity.IngestJob{},
		&entity.Faq{},
		&entity.AuditLog{},
		&entity.Notification{},
	}
}

// needsSchemaReset reports whether cilo.messages exists in the old layout
// (column "role" instead of the DROID.md "sender").
func needsSchemaReset(db *gorm.DB) bool {
	if !db.Migrator().HasTable("cilo.messages") {
		return false
	}
	return !db.Migrator().HasColumn(&entity.Message{}, "sender")
}

func seedDatabase(db *gorm.DB, viper *viper.Viper, log *logrus.Logger) {
	seedAdminUser(db, viper, log)
	seedSystemSettings(db, log)
	seedCategories(db, log)
	seedQuickChatCategories(db, log)
	seedQuickChats(db, log)
}

// seedAdminUser creates the initial ADMIN users row. Admin credentials are
// read from the environment (ADMIN_EMAIL/ADMIN_PASSWORD) because the DROID.md
// users table stores no password hash; the row exists so admin actions can be
// attributed in audit_logs.
func seedAdminUser(db *gorm.DB, viper *viper.Viper, log *logrus.Logger) {
	email := viper.GetString("admin_email")

	var user entity.User
	err := db.Where("role = ? AND sso_id = ?", entity.RoleAdmin, email).First(&user).Error
	if err == nil {
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		log.Fatalf("failed to query seed admin: %v", err)
	}

	admin := entity.User{
		SsoID:    email,
		Name:     "Super Admin",
		Role:     entity.RoleAdmin,
		IsActive: true,
	}
	if err := db.Create(&admin).Error; err != nil {
		log.Fatalf("failed to seed admin user: %v", err)
	}
	log.Infof("seeded admin user: %s", email)
}

// seedSystemSettings ensures the single system_settings row (id = 1) exists.
func seedSystemSettings(db *gorm.DB, log *logrus.Logger) {
	var count int64
	if err := db.Model(&entity.SystemSetting{}).Where("id = ?", 1).Count(&count).Error; err != nil {
		log.Fatalf("failed to query system_settings: %v", err)
	}
	if count > 0 {
		return
	}

	setting := entity.SystemSetting{
		ID:             1,
		Threshold:      85,
		TimeoutSeconds: 5,
		PageSize:       10,
		UpdatedAt:      time.Now(),
	}
	if err := db.Create(&setting).Error; err != nil {
		log.Fatalf("failed to seed system_settings: %v", err)
	}
	log.Info("default system settings are available")
}

func seedCategories(db *gorm.DB, log *logrus.Logger) {
	defaults := []entity.Category{
		{Code: "KAT-001", Name: "Kepegawaian & HR", ContactName: "Bapak Budi Santoso", Phone: "0812-3456-7890", ServiceHours: "Senin - Jumat, 08:00 - 17:00 WIB", Description: "Layanan administrasi dan konsultasi pegawai.", Status: entity.CategoryActive, Color: "#4f46e5", Icon: "users", IsDefault: true},
		{Code: "KAT-002", Name: "IT Helpdesk", ContactName: "Bapak Andi Wijaya", Phone: "0812-3456-7891", ServiceHours: "Senin - Jumat, 08:00 - 17:00 WIB", Description: "Dukungan teknis, akun, perangkat, dan aplikasi kantor.", Status: entity.CategoryActive, Color: "#0ea5e9", Icon: "monitor"},
		{Code: "KAT-003", Name: "Penggajian", ContactName: "Ibu Sari Dewi", Phone: "0812-3456-7892", ServiceHours: "Senin - Jumat, 08:00 - 17:00 WIB", Description: "Gaji, tunjangan, slip gaji, dan reimbursement.", Status: entity.CategoryActive, Color: "#10b981", Icon: "wallet"},
		{Code: "KAT-004", Name: "Fasilitas", ContactName: "Bapak Rudi Hartono", Phone: "0812-3456-7893", ServiceHours: "Senin - Jumat, 08:00 - 17:00 WIB", Description: "Fasilitas kantor, ruang rapat, dan aset perusahaan.", Status: entity.CategoryActive, Color: "#f59e0b", Icon: "building"},
	}

	for i := range defaults {
		var count int64
		if err := db.Model(&entity.Category{}).Where("name = ?", defaults[i].Name).Count(&count).Error; err != nil {
			log.Fatalf("failed to query seed category %s: %v", defaults[i].Name, err)
		}
		if count > 0 {
			continue
		}
		if err := db.Create(&defaults[i]).Error; err != nil {
			log.Fatalf("failed to seed category %s: %v", defaults[i].Name, err)
		}
	}
	log.Info("default categories are available")
}

func seedQuickChatCategories(db *gorm.DB, log *logrus.Logger) {
	defaults := []entity.QuickChatCategory{
		{Name: "Kepegawaian", SortOrder: 1},
		{Name: "Umum", SortOrder: 2},
	}

	for i := range defaults {
		var count int64
		if err := db.Model(&entity.QuickChatCategory{}).Where("name = ?", defaults[i].Name).Count(&count).Error; err != nil {
			log.Fatalf("failed to query seed quick chat category %s: %v", defaults[i].Name, err)
		}
		if count > 0 {
			continue
		}
		if err := db.Create(&defaults[i]).Error; err != nil {
			log.Fatalf("failed to seed quick chat category %s: %v", defaults[i].Name, err)
		}
	}
	log.Info("default quick chat categories are available")
}

func seedQuickChats(db *gorm.DB, log *logrus.Logger) {
	kepegawaianID := quickChatCategoryID(db, "Kepegawaian")
	umumID := quickChatCategoryID(db, "Umum")

	defaults := []entity.QuickChat{
		{Title: "Aturan cuti tahunan", Shortcut: "/cuti-tahunan", Message: "Bagaimana aturan cuti tahunan di perusahaan?", CategoryID: kepegawaianID, Status: entity.QuickChatActive},
		{Title: "Pengajuan izin sakit", Shortcut: "/izin-sakit", Message: "Bagaimana cara mengajukan izin sakit?", CategoryID: kepegawaianID, Status: entity.QuickChatActive},
		{Title: "Slip gaji", Shortcut: "/slip-gaji", Message: "Bagaimana cara mendapatkan slip gaji saya?", CategoryID: kepegawaianID, Status: entity.QuickChatActive},
		{Title: "Jam kerja kantor", Shortcut: "/jam-kerja", Message: "Apa jam kerja kantor saat ini?", CategoryID: umumID, Status: entity.QuickChatActive},
		{Title: "Salam", Shortcut: "/salam", Message: "Halo! Saya Cilo, asisten kepegawaian Anda. Silakan tanyakan hal seputar kebijakan kantor, cuti, izin, atau fasilitas perusahaan. 😊", CategoryID: umumID, Status: entity.QuickChatActive},
	}

	// Match on the (partial-unique) shortcut, not the title, so a renamed
	// seed row is reconciled instead of colliding with the unique index.
	for i := range defaults {
		var existing entity.QuickChat
		err := db.Where("LOWER(shortcut) = ?", defaults[i].Shortcut).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := db.Create(&defaults[i]).Error; err != nil {
				log.Fatalf("failed to seed quick chat %s: %v", defaults[i].Shortcut, err)
			}
			continue
		}
		if err != nil {
			log.Fatalf("failed to query seed quick chat %s: %v", defaults[i].Shortcut, err)
		}
		if existing.Title == defaults[i].Title {
			continue
		}
		if err := db.Model(&entity.QuickChat{}).Where("id = ?", existing.ID).
			Update("title", defaults[i].Title).Error; err != nil {
			log.Fatalf("failed to refresh quick chat title %s: %v", defaults[i].Shortcut, err)
		}
	}
	log.Info("default quick chats are available")
}

func quickChatCategoryID(db *gorm.DB, name string) *uuid.UUID {
	var category entity.QuickChatCategory
	if err := db.Where("name = ?", name).First(&category).Error; err != nil {
		return nil
	}
	return &category.ID
}
