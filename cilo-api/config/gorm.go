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
	fmt.Printf("database schema: %s\n", schema)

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
		fmt.Printf("pgvector extension is not available: %v\n", err)
		log.Fatal("pgvector is required by the cilo schema (document_chunks.embedding, faqs.embedding). " +
			"Install it on the database server: Docker -> use image pgvector/pgvector (same Postgres major version); " +
			"Debian/Ubuntu -> apt-get install postgresql-<major>-pgvector, then restart cilo-api. " +
			"Verify with: go run ./tools/dbcheck")
	}
}

// obsoleteTables are tables created by earlier schema revisions that are no
// longer part of the design. They are dropped on migration so the schema
// stays exact. (cilo.feedbacks was resurrected by the DROID.md fix-list —
// the chat feedback feature — so it is no longer dropped.)
var obsoleteTables = []string{
	"cilo.chunk_embeddings",
	"cilo.citations",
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
			fmt.Printf("failed to drop obsolete table %s: %v\n", table, err)
		}
	}

	if needsSchemaReset(db) {
		fmt.Println("incompatible cilo schema detected (pre-DROID.md layout): dropping and recreating the 14 tables")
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
		fmt.Printf("could not create document_chunks hnsw index: %v\n", err)
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS faqs_embedding_hnsw
		ON cilo.faqs USING hnsw (embedding vector_cosine_ops)`).Error; err != nil {
		fmt.Printf("could not create faqs hnsw index: %v\n", err)
	}

	// Partial unique indexes for nullable-unique fields: empty values may
	// repeat, non-empty values must be unique.
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS quick_chats_shortcut_unique
		ON cilo.quick_chats (LOWER(shortcut)) WHERE shortcut <> ''`).Error; err != nil {
		fmt.Printf("could not create quick_chats shortcut unique index: %v\n", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS users_nik_unique
		ON cilo.users (nik) WHERE nik <> ''`).Error; err != nil {
		fmt.Printf("could not create users nik unique index: %v\n", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS categories_code_unique
		ON cilo.categories (code) WHERE code <> ''`).Error; err != nil {
		fmt.Printf("could not create categories code unique index: %v\n", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS conversations_code_unique
		ON cilo.conversations (code) WHERE code <> ''`).Error; err != nil {
		fmt.Printf("could not create conversations code unique index: %v\n", err)
	}

	fmt.Printf("database migration completed (%d tables)\n", len(targets))
}

// knownTables returns the 14 DROID.md tables plus the Feedback table
// (DROID.md fix-list: chat feedback bermanfaat/tidak bermanfaat).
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
		&entity.Feedback{},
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
	// DROID.md seed kategori "Time Management", "Peraturan Perusahaan", dan
	// "CTOD" (Time Management is NOT taken out): remove everything outside
	// the seed set first, then (re)create the seed rows.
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
	fmt.Printf("seeded admin user: %s\n", email)
}

// Threshold calibration (DROID.md chat fix): the score compared against
// system_settings.threshold is pgvector cosine similarity as a percent
// (1 - distance). Relevant question↔context pairs score ~45–80 on that
// scale, so the original default 85 was unreachable — every in-context
// question fell back without FAQ/document citations. New installs seed 50;
// rows still carrying the legacy 85 default are recalibrated once (admin
// customizations are preserved).
const (
	defaultSeedThreshold = 50
	legacyThreshold      = 85
)

// seedSystemSettings ensures the single system_settings row (id = 1) exists,
// recalibrating a legacy threshold default once when it does.
func seedSystemSettings(db *gorm.DB, log *logrus.Logger) {
	var count int64
	if err := db.Model(&entity.SystemSetting{}).Where("id = ?", 1).Count(&count).Error; err != nil {
		log.Fatalf("failed to query system_settings: %v", err)
	}
	if count == 0 {
		setting := entity.SystemSetting{
			ID:             1,
			Threshold:      defaultSeedThreshold,
			TimeoutSeconds: 5,
			PageSize:       10,
			UpdatedAt:      time.Now(),
		}
		if err := db.Create(&setting).Error; err != nil {
			log.Fatalf("failed to seed system_settings: %v", err)
		}
		fmt.Println("default system settings are available")
		return
	}

	var setting entity.SystemSetting
	if err := db.Where("id = ?", 1).First(&setting).Error; err != nil {
		fmt.Printf("failed to load system_settings for threshold recalibration: %v\n", err)
		return
	}
	if setting.Threshold == legacyThreshold {
		if err := db.Model(&entity.SystemSetting{}).Where("id = ?", 1).
			Update("threshold", defaultSeedThreshold).Error; err != nil {
			fmt.Printf("failed to recalibrate threshold %d -> %d: %v\n", legacyThreshold, defaultSeedThreshold, err)
		} else {
			fmt.Printf("system_settings.threshold recalibrated %d -> %d (cosine similarity scale)\n", legacyThreshold, defaultSeedThreshold)
		}
	}
}

func seedCategories(db *gorm.DB, log *logrus.Logger) {
	// DROID.md seed kategori "Time Management", "Peraturan Perusahaan", dan
	// "CTOD". Time Management stays the is_default contact card for the
	// fallback flow; the two new categories pair 1:1 with their knowledge
	// documents ("Peraturan Perusahaan" has no FAQ/quick chat, "CTOD" has
	// FAQs where one is PERLU_TINJAUAN).
	defaults := []entity.Category{
		{Code: "KAT-005", Name: "Time Management", ContactName: "Bagian Pengembangan SDM", Phone: "0812-3456-7895", ServiceHours: "Senin - Jumat, 08:00 - 17:00 WIB", Description: "Panduan dan konsultasi manajemen waktu kerja.", Status: entity.CategoryActive, Color: "#7c3aed", Icon: "clock", IsDefault: true},
		{Code: "KAT-006", Name: "Peraturan Perusahaan", ContactName: "Bagian Hukum & Hubungan Industrial", Phone: "0812-3456-7896", ServiceHours: "Senin - Jumat, 08:00 - 17:00 WIB", Description: "Konsultasi PKWT, cuti, lembur, dan pesangon (ringkasan UU 27/2026).", Status: entity.CategoryActive, Color: "#b91c1c", Icon: "gavel", IsDefault: false},
		{Code: "KAT-007", Name: "CTOD", ContactName: "Pusat Pengendalian Operasi", Phone: "0812-3456-7897", ServiceHours: "Senin - Jumat, 08:00 - 17:00 WIB", Description: "Pengelolaan data operasi dan CTOD KAI Commuter.", Status: entity.CategoryActive, Color: "#0ea5e9", Icon: "train", IsDefault: false},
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
	fmt.Println("default categories are available")
}

func seedQuickChatCategories(db *gorm.DB, log *logrus.Logger) {
	// DROID.md seed kategori "Time Management", "Peraturan Perusahaan", dan
	// "CTOD": the seeded Master Chat Cepat tags (each paired with the
	// same-named KAT-00x category above so the success-path quick-chat block
	// matches by name). "Peraturan Perusahaan" deliberately has NO quick
	// chats (DROID.md item 4): its chip opens the topic invitation and the
	// user directly asks, answered with document citations.
	defaults := []entity.QuickChatCategory{
		{Name: "Time Management", SortOrder: 1},
		{Name: "Peraturan Perusahaan", SortOrder: 2},
		{Name: "CTOD", SortOrder: 3},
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
	fmt.Println("default quick chat categories are available")
}

// tmQuickChatSeeds is the Time Management quick-chat seed set (DROID.md seed
// kategori "Time Management", isi quick chat bebas).
var tmQuickChatSeeds = []entity.QuickChat{
	{Title: "Ringkasan Time Management", Shortcut: "/tm-ringkas", Message: "Apa itu time management dan apa saja prinsip utamanya?"},
	{Title: "Matriks Eisenhower", Shortcut: "/tm-eisenhower", Message: "Bagaimana cara menggunakan matriks Eisenhower untuk menyusun prioritas tugas?"},
	{Title: "Teknik Pomodoro", Shortcut: "/tm-pomodoro", Message: "Bagaimana cara menerapkan teknik Pomodoro saat bekerja?"},
	{Title: "Aturan Dua Menit", Shortcut: "/tm-dua-menit", Message: "Apa itu aturan dua menit dalam manajemen waktu?"},
}

// ctodQuickChatSeeds is the CTOD quick-chat seed set (DROID.md seed kategori
// "CTOD", isi quick chat bebas; questions mirror the CTOD FAQs so the RAG
// flow answers them from the one-page CTOD guide).
var ctodQuickChatSeeds = []entity.QuickChat{
	{Title: "Apa itu CTOD?", Shortcut: "/ctod-apa", Message: "Apa itu CTOD?"},
	{Title: "Data di CTOD", Shortcut: "/ctod-data", Message: "Data apa saja yang dikelola CTOD?"},
	{Title: "Akses CTOD", Shortcut: "/ctod-akses", Message: "Bagaimana cara pegawai mengakses data CTOD?"},
}

// seedQuickChatSeedsAll pairs every quick-chat seed set with its Master Chat
// Cepat tag. "Peraturan Perusahaan" is intentionally absent (DROID.md item 4:
// no quick chats, only the quick-chat category).
func seedQuickChatSeedsAll() []struct {
	category string
	chats    []entity.QuickChat
} {
	return []struct {
		category string
		chats    []entity.QuickChat
	}{
		{category: tmCategoryName, chats: tmQuickChatSeeds},
		{category: ctodCategoryName, chats: ctodQuickChatSeeds},
	}
}

// seedQuickChatShortcutsAll lists every seeded shortcut; the boot cleanup
// keeps exactly these quick chats.
func seedQuickChatShortcutsAll() []string {
	var shortcuts []string
	for _, set := range seedQuickChatSeedsAll() {
		for i := range set.chats {
			shortcuts = append(shortcuts, set.chats[i].Shortcut)
		}
	}
	return shortcuts
}

func seedQuickChats(db *gorm.DB, log *logrus.Logger) {
	defaults := make([]entity.QuickChat, 0, len(seedQuickChatShortcutsAll()))
	for _, set := range seedQuickChatSeedsAll() {
		categoryID := quickChatCategoryID(db, set.category)
		for i := range set.chats {
			seed := set.chats[i]
			seed.CategoryID = categoryID
			seed.Status = entity.QuickChatActive
			defaults = append(defaults, seed)
		}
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
	fmt.Println("default quick chats are available")
}

// tmFaqSeeds is the Time Management FAQ seed set (DROID.md seed kategori
// "Time Management", isi FAQ bebas); answers quote the bundled one-page
// guide (Panduan Time Management untuk Karyawan).
var tmFaqSeeds = []entity.Faq{
	{
		Question: "Apa itu time management?",
		Answer:   "Time management (manajemen waktu) adalah kemampuan merencanakan dan mengendalikan alokasi waktu pada tugas-tugas penting agar pekerjaan selesai tepat waktu dengan kualitas terbaik dan beban stres yang minimal.",
	},
	{
		Question: "Apa saja prinsip utama time management?",
		Answer:   "Prinsip utama time management: menyusun prioritas tugas sebelum mulai bekerja setiap hari; menetapkan batas waktu (deadline) yang realistis untuk setiap tugas; menghindari multitasking dan menyelesaikan satu tugas secara tuntas; serta meninjau ulang jadwal dan capaian pada akhir hari kerja.",
	},
	{
		Question: "Bagaimana cara menggunakan matriks Eisenhower?",
		Answer:   "Matriks Eisenhower mengurutkan tugas berdasarkan sisi penting dan mendesak: penting dan mendesak dikerjakan segera; penting tapi tidak mendesak dijadwalkan; tidak penting tetapi mendesak didelegasikan; tidak penting dan tidak mendesak dieliminasi.",
	},
	{
		Question: "Bagaimana cara menerapkan teknik Pomodoro?",
		Answer:   "Teknik Pomodoro diterapkan dengan bekerja fokus selama 25 menit lalu beristirahat 5 menit; setelah empat siklus, ambil istirahat panjang 15-30 menit.",
	},
	{
		Question: "Apa itu aturan dua menit dalam manajemen waktu?",
		Answer:   "Aturan dua menit menyatakan bahwa tugas yang bisa diselesaikan kurang dari dua menit dikerjakan segera tanpa ditunda.",
	},
}

func tmFaqQuestions() []string {
	questions := make([]string, 0, len(tmFaqSeeds))
	for i := range tmFaqSeeds {
		questions = append(questions, tmFaqSeeds[i].Question)
	}
	return questions
}

// ctodFaqSeed marks whether a CTOD FAQ must STAY PERLU_TINJAUAN even after a
// successful LLM-2 embedding (DROID.md item 3: "untuk CTOD, faqnya ada yang
// perlu tinjauan") — the admin review workflow decides when to activate it.
// PERLU_TINJAUAN FAQs are still vector-searched (chat item 1), so they cite
// while awaiting review.
type ctodFaqSeed struct {
	faq         entity.Faq
	needsReview bool
}

// ctodFaqSeeds is the CTOD FAQ seed set (DROID.md: "data faq tidak terlalu
// banyak"). Answers quote the bundled one-page Panduan CTOD KAI Commuter.
var ctodFaqSeeds = []ctodFaqSeed{
	{
		faq: entity.Faq{
			Question: "Apa itu CTOD?",
			Answer:   "CTOD (Commuter Train Operation Data) adalah sistem data operasi KAI Commuter yang mencatat jadwal (grafik perjalanan kereta), realisasi perjalanan, ketepatan waktu, ketersediaan armada dan rangkaian, serta insiden dan gangguan operasi sebagai satu sumber data laporan dan evaluasi layanan.",
		},
	},
	{
		faq: entity.Faq{
			Question: "Data apa saja yang dikelola CTOD?",
			Answer:   "CTOD mengelola jadwal operasi (grafik perjalanan kereta) beserta perubahan hariannya, realisasi perjalanan per rangkaian, ketepatan waktu layanan, ketersediaan armada dan rangkaian cadangan, serta catatan insiden dan gangguan yang direkap harian, mingguan, dan bulanan.",
		},
	},
	{
		faq: entity.Faq{
			Question: "Bagaimana cara pegawai mengakses data CTOD?",
			Answer:   "Pegawai mengakses CTOD melalui portal internal sesuai hak akses jabatan; laporan stasiun dan pusat pengendalian operasi direkap otomatis ke dalam sistem, sedangkan permintaan data khusus diajukan ke pengelola CTOD di Pusat Pengendalian Operasi.",
		},
		needsReview: true,
	},
}

func ctodFaqQuestions() []string {
	questions := make([]string, 0, len(ctodFaqSeeds))
	for i := range ctodFaqSeeds {
		questions = append(questions, ctodFaqSeeds[i].faq.Question)
	}
	return questions
}

// ctodFaqQuestionsNeedingReview lists the seeded questions whose status must
// survive every boot as PERLU_TINJAUAN; the embedding reconciliation below
// never auto-activates them.
func ctodFaqQuestionsNeedingReview() map[string]struct{} {
	questions := make(map[string]struct{}, len(ctodFaqSeeds))
	for i := range ctodFaqSeeds {
		if ctodFaqSeeds[i].needsReview {
			questions[ctodFaqSeeds[i].faq.Question] = struct{}{}
		}
	}
	return questions
}

// seedFaqQuestionsAll lists every seeded FAQ question; the boot cleanup keeps
// exactly these. "Peraturan Perusahaan" contributes none (DROID.md item 4).
func seedFaqQuestionsAll() []string {
	questions := make([]string, 0, len(tmFaqSeeds)+len(ctodFaqSeeds))
	questions = append(questions, tmFaqQuestions()...)
	questions = append(questions, ctodFaqQuestions()...)
	return questions
}

// seedFaqs registers the knowledge-base FAQs (DROID.md: Time Management 5
// AKTIF; CTOD 3 with "Bagaimana cara pegawai mengakses data CTOD?" seeded as
// PERLU_TINJAUAN; Peraturan Perusahaan none). Embedding runs best-effort via
// LLM-2 at boot: a successfully embedded FAQ is AKTIF immediately unless its
// seed marks needsReview (kept PERLU_TINJAUAN for admin review); without a
// Gemini key (or on failure) the row is stored as PERLU_TINJAUAN so an admin
// can review and re-save it from the admin UI (which re-embeds). Idempotent
// by question.
func seedFaqs(db *gorm.DB, viper *viper.Viper, log *logrus.Logger) {
	createdBy := adminUserID(db, viper)

	var gemini *helper.GeminiClient
	if viper.GetString("gemini_api_key") != "" {
		gemini = helper.NewGeminiClient(
			viper.GetString("gemini_api_key"),
			viper.GetString("gemini_embedding_api_key"),
			viper.GetString("gemini_model"),
			viper.GetString("gemini_embedding_model"),
		)
	}

	// seedFaqRow pairs one FAQ seed with its category and review intent.
	type seedFaqRow struct {
		faq         entity.Faq
		category    string
		needsReview bool
	}
	rows := make([]seedFaqRow, 0, len(tmFaqSeeds)+len(ctodFaqSeeds))
	for i := range tmFaqSeeds {
		rows = append(rows, seedFaqRow{faq: tmFaqSeeds[i], category: tmCategoryName})
	}
	for i := range ctodFaqSeeds {
		rows = append(rows, seedFaqRow{faq: ctodFaqSeeds[i].faq, category: ctodCategoryName, needsReview: ctodFaqSeeds[i].needsReview})
	}

	for _, row := range rows {
		question := row.faq.Question
		var count int64
		if err := db.Model(&entity.Faq{}).Where("question = ?", question).Count(&count).Error; err != nil {
			fmt.Printf("failed to query seed faq %q: %v\n", question, err)
			continue
		}
		if count > 0 {
			continue
		}

		faq := entity.Faq{
			Question:   question,
			Answer:     row.faq.Answer,
			CategoryID: categoryIDByName(db, row.category),
			CreatedBy:  createdBy,
			Status:     entity.FaqNeedsReview,
		}
		if gemini != nil {
			// Same embedding shape as the admin FAQ flow (LLM-2,
			// question + answer, 768 dims).
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			text := strings.TrimSpace(faq.Question + "\n" + faq.Answer)
			vector, err := gemini.EmbedQuery(ctx, text)
			cancel()
			if err != nil || len(vector) == 0 {
				fmt.Printf("seed faq %q stored as PERLU_TINJAUAN (embedding failed: %v)\n", faq.Question, err)
			} else {
				now := time.Now()
				faq.Embedding = pgvector.NewVector(vector)
				faq.EmbeddedAt = &now
				// DROID.md item 3: an intentionally reviewed FAQ keeps
				// PERLU_TINJAUAN for admin review; it is still searchable
				// in that status (chat item 1).
				faq.Status = entity.FaqActive
				if row.needsReview {
					faq.Status = entity.FaqNeedsReview
				}
			}
		} else {
			fmt.Printf("seed faq %q stored as PERLU_TINJAUAN (GEMINI_API_KEY not configured)\n", faq.Question)
		}

		if err := db.Create(&faq).Error; err != nil {
			fmt.Printf("failed to seed faq %q: %v\n", faq.Question, err)
		}
	}

	// Reconciliation (DROID.md chat fix): FAQs stored WITHOUT an embedding
	// (e.g. seeded before GEMINI_API_KEY was configured → PERLU_TINJAUAN)
	// never match the vector search, so in-context questions got no FAQ
	// citations. Retry their embedding at boot (best-effort) and activate
	// them on success — mirroring what an admin re-save does. The CTOD FAQs
	// seeded intentionally as PERLU_TINJAUAN (DROID.md item 3) keep that
	// status; only their embedding is backfilled.
	if gemini != nil {
		var pending []entity.Faq
		if err := db.Where("embedding IS NULL").Find(&pending).Error; err != nil {
			fmt.Printf("failed to load unembedded faqs: %v\n", err)
			pending = nil
		}
		keepReview := ctodFaqQuestionsNeedingReview()
		for i := range pending {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			text := strings.TrimSpace(pending[i].Question + "\n" + pending[i].Answer)
			vector, err := gemini.EmbedQuery(ctx, text)
			cancel()
			if err != nil || len(vector) == 0 {
				continue
			}
			updates := map[string]any{
				"embedding":   pgvector.NewVector(vector),
				"embedded_at": time.Now(),
			}
			if _, keep := keepReview[pending[i].Question]; pending[i].Status == entity.FaqNeedsReview && !keep {
				updates["status"] = entity.FaqActive
			}
			if err := db.Model(&entity.Faq{}).Where("id = ?", pending[i].ID).Updates(updates).Error; err != nil {
				fmt.Printf("failed to backfill faq embedding %q: %v\n", pending[i].Question, err)
			} else if _, keep := keepReview[pending[i].Question]; keep {
				fmt.Printf("seed faq %q embedded (kept PERLU_TINJAUAN by seed)\n", pending[i].Question)
			} else {
				fmt.Printf("seed faq %q embedded and activated\n", pending[i].Question)
			}
		}
	}

	fmt.Println("default faqs are available")
}

func quickChatCategoryID(db *gorm.DB, name string) *uuid.UUID {
	var category entity.QuickChatCategory
	if err := db.Where("name = ?", name).First(&category).Error; err != nil {
		return nil
	}
	return &category.ID
}
