package config

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

var schemaNamePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// NewDatabase connects Postgres, migrates the schema, and runs the idempotent
// seeds. redis (may be nil) is only used by the knowledge-document seed
// (DROID.md item 8) to enqueue the ingest job; pass the shared client so the
// document is registered before the worker loop starts in Bootstrap.
func NewDatabase(viper *viper.Viper, log *logrus.Logger, redis *redis.Client) *gorm.DB {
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
	seedDatabase(db, viper, redis, log)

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

func seedDatabase(db *gorm.DB, viper *viper.Viper, redis *redis.Client, log *logrus.Logger) {
	// DROID.md item 8: take out everything outside the Peraturan
	// Undang-Undang seed set first, then (re)create the seed rows.
	seedKnowledgeBaseCleanup(db, log)
	seedAdminUser(db, viper, log)
	seedSystemSettings(db, log)
	seedCategories(db, log)
	seedQuickChatCategories(db, log)
	seedQuickChats(db, log)
	seedFaqs(db, viper, log)
	seedKnowledgeDocument(db, viper, redis, log)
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
	// DROID.md item 8: the only seeded category is "Peraturan Undang-Undang"
	// (lebih baik peraturan undang-undang saja tidak ada yang lain). It is
	// also the is_default contact card for the fallback flow.
	defaults := []entity.Category{
		{Code: "KAT-005", Name: "Peraturan Undang-Undang", ContactName: "Bagian Hukum & Sekretariat", Phone: "0812-3456-7894", ServiceHours: "Senin - Jumat, 08:00 - 17:00 WIB", Description: "Informasi peraturan perusahaan dan undang-undang ketenagakerjaan.", Status: entity.CategoryActive, Color: "#7c3aed", Icon: "scale", IsDefault: true},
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
	// DROID.md item 8: the only seeded Master Chat Cepat tag is
	// "Peraturan Undang-Undang" (paired with the KAT-005 category above so
	// the success-path quick-chat block matches by name).
	defaults := []entity.QuickChatCategory{
		{Name: "Peraturan Undang-Undang", SortOrder: 1},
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

// uu27QuickChatSeeds is the single source of the UU 27/2026 quick-chat seed
// set (DROID.md item 8); the boot cleanup keeps exactly these shortcuts.
var uu27QuickChatSeeds = []entity.QuickChat{
	{Title: "Ringkasan UU 27/2026", Shortcut: "/uu-27-ringkas", Message: "Apa ringkasan UU Nomor 27 Tahun 2026 tentang Pelindungan Ketenagakerjaan?"},
	{Title: "Latar belakang UU 27/2026", Shortcut: "/uu-27-latar", Message: "Apa latar belakang dibentuknya UU Nomor 27 Tahun 2026 tentang Pelindungan Ketenagakerjaan?"},
	{Title: "Definisi ketenagakerjaan", Shortcut: "/uu-27-definisi", Message: "Apa definisi Ketenagakerjaan dan Tenaga Kerja menurut UU Nomor 27 Tahun 2026?"},
}

func uu27QuickChatShortcuts() []string {
	shortcuts := make([]string, 0, len(uu27QuickChatSeeds))
	for i := range uu27QuickChatSeeds {
		shortcuts = append(shortcuts, uu27QuickChatSeeds[i].Shortcut)
	}
	return shortcuts
}

func seedQuickChats(db *gorm.DB, log *logrus.Logger) {
	peraturanID := quickChatCategoryID(db, uu27CategoryName)

	defaults := make([]entity.QuickChat, 0, len(uu27QuickChatSeeds))
	for i := range uu27QuickChatSeeds {
		seed := uu27QuickChatSeeds[i]
		seed.CategoryID = peraturanID
		seed.Status = entity.QuickChatActive
		defaults = append(defaults, seed)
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

// uu27FaqSeeds is the single source of the UU 27/2026 FAQ seed set (DROID.md
// item 8); the boot cleanup keeps exactly these questions. Answers quote the
// bundled document (Pasal 1 dan bagian menimbang).
var uu27FaqSeeds = []entity.Faq{
	{
		Question: "Apa yang diatur UU Nomor 27 Tahun 2026?",
		Answer: "UU Nomor 27 Tahun 2026 tentang Pelindungan Ketenagakerjaan mengatur pelindungan tenaga kerja di Indonesia, mencakup kepastian dan perlindungan hukum bagi masyarakat serta peningkatan kualitas tenaga kerja yang berkeahlian, tangguh, adaptif, inovatif, dan kompeten. Undang-undang ini menata ulang pengaturan ketenagakerjaan yang sebelumnya terbagi dalam UU Nomor 13 Tahun 2003 tentang Ketenagakerjaan dan UU Nomor 6 Tahun 2023 tentang Penetapan Peraturan Pemerintah Pengganti Undang-Undang Nomor 2 Tahun 2022 tentang Cipta Kerja menjadi Undang-Undang.",
	},
	{
		Question: "Apa definisi Ketenagakerjaan menurut UU Nomor 27 Tahun 2026?",
		Answer:   "Sesuai Pasal 1 UU Nomor 27 Tahun 2026, Ketenagakerjaan adalah segala hal yang berhubungan dengan tenaga kerja dan/atau pemberi kerja pada waktu sebelum, selama, dan sesudah masa kerja.",
	},
	{
		Question: "Apa definisi Tenaga Kerja menurut UU Nomor 27 Tahun 2026?",
		Answer:   "Sesuai Pasal 1 UU Nomor 27 Tahun 2026, Tenaga Kerja adalah setiap orang yang mampu melakukan pekerjaan guna menghasilkan barang dan/atau jasa baik untuk memenuhi kebutuhan sendiri maupun untuk masyarakat.",
	},
	{
		Question: "Apa latar belakang dibentuknya UU Nomor 27 Tahun 2026?",
		Answer: "UU Nomor 27 Tahun 2026 dibentuk karena pengaturan ketenagakerjaan sebelumnya diatur dalam dua undang-undang (UU Nomor 13 Tahun 2003 tentang Ketenagakerjaan dan UU Nomor 6 Tahun 2023 tentang Cipta Kerja) sehingga terbuka kemungkinan materi di antara keduanya tidak sinkron atau tidak harmonis. Pembentukannya juga menjadi tindak lanjut Putusan Mahkamah Konstitusi Nomor 168/PUU-XXII/2023 yang memberikan pertimbangan agar pengaturan ketenagakerjaan ditata ulang dalam undang-undang tersendiri.",
	},
}

func uu27FaqQuestions() []string {
	questions := make([]string, 0, len(uu27FaqSeeds))
	for i := range uu27FaqSeeds {
		questions = append(questions, uu27FaqSeeds[i].Question)
	}
	return questions
}

// seedFaqs registers the UU 27/2026 knowledge-base FAQs (DROID.md item 8).
// Embedding runs best-effort via LLM-2 at boot: a successfully embedded FAQ
// is AKTIF immediately; without a Gemini key (or on failure) the row is
// stored as PERLU_TINJAUAN so an admin can review and re-save it from the
// admin UI (which re-embeds). Idempotent by question.
func seedFaqs(db *gorm.DB, viper *viper.Viper, log *logrus.Logger) {
	createdBy := adminUserID(db, viper)
	categoryID := categoryIDByName(db, uu27CategoryName)

	var gemini *helper.GeminiClient
	if viper.GetString("gemini_api_key") != "" {
		gemini = helper.NewGeminiClient(
			viper.GetString("gemini_api_key"),
			viper.GetString("gemini_embedding_api_key"),
			viper.GetString("gemini_model"),
			viper.GetString("gemini_embedding_model"),
		)
	}

	for i := range uu27FaqSeeds {
		var count int64
		if err := db.Model(&entity.Faq{}).Where("question = ?", uu27FaqSeeds[i].Question).Count(&count).Error; err != nil {
			log.Warnf("failed to query seed faq %q: %v", uu27FaqSeeds[i].Question, err)
			continue
		}
		if count > 0 {
			continue
		}

		faq := uu27FaqSeeds[i]
		faq.CategoryID = categoryID
		faq.CreatedBy = createdBy
		faq.Status = entity.FaqNeedsReview
		if gemini != nil {
			// Same embedding shape as the admin FAQ flow (LLM-2,
			// question + answer, 768 dims).
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			text := strings.TrimSpace(faq.Question + "\n" + faq.Answer)
			vector, err := gemini.EmbedQuery(ctx, text)
			cancel()
			if err != nil || len(vector) == 0 {
				log.Warnf("seed faq %q stored as PERLU_TINJAUAN (embedding failed: %v)", faq.Question, err)
			} else {
				now := time.Now()
				faq.Embedding = pgvector.NewVector(vector)
				faq.EmbeddedAt = &now
				faq.Status = entity.FaqActive
			}
		} else {
			log.Warnf("seed faq %q stored as PERLU_TINJAUAN (GEMINI_API_KEY not configured)", faq.Question)
		}

		if err := db.Create(&faq).Error; err != nil {
			log.Warnf("failed to seed faq %q: %v", faq.Question, err)
		}
	}
	log.Info("default faqs are available")
}

func quickChatCategoryID(db *gorm.DB, name string) *uuid.UUID {
	var category entity.QuickChatCategory
	if err := db.Where("name = ?", name).First(&category).Error; err != nil {
		return nil
	}
	return &category.ID
}
