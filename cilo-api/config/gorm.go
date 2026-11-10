package config

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"golang.org/x/crypto/bcrypt"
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
	vectorOK := ensureVectorExtension(db, log)
	migrateSchema(db, log, vectorOK)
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

func ensureVectorExtension(db *gorm.DB, log *logrus.Logger) bool {
	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS vector").Error; err != nil {
		log.Warnf("pgvector extension is not available: %v", err)
		log.Warn("continuing WITHOUT vector support: chunk embeddings table is skipped and semantic search will fall back to FAQ matching")
		return false
	}
	return true
}

func migrateSchema(db *gorm.DB, log *logrus.Logger, vectorOK bool) {
	targets := []any{
		&entity.Admin{},
		&entity.User{},
		&entity.Category{},
		&entity.Document{},
		&entity.DocumentChunk{},
		&entity.Faq{},
		&entity.Conversation{},
		&entity.Message{},
		&entity.Citation{},
		&entity.AuditLog{},
		&entity.QuickChat{},
		&entity.Setting{},
		&entity.Feedback{},
		&entity.Notification{},
	}
	if vectorOK {
		targets = append(targets, &entity.ChunkEmbedding{})
	}

	if err := db.AutoMigrate(targets...); err != nil {
		log.Fatalf("failed to migrate database: %v", err)
	}

	// Partial unique index for quick-chat shortcuts: an empty shortcut means
	// "no instant reply" and may repeat; non-empty shortcuts must be unique
	// (case-insensitive, DROID.md flowchart step A.2).
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS quick_chats_shortcut_unique ON cilo.quick_chats (LOWER(shortcut)) WHERE shortcut <> ''`).Error; err != nil {
		log.Warnf("could not create quick_chats shortcut unique index: %v", err)
	}

	log.Infof("database migration completed (%d tables)", len(targets))
}

func seedDatabase(db *gorm.DB, viper *viper.Viper, log *logrus.Logger) {
	seedAdmin(db, viper, log)
	seedSettings(db, log)
	seedCategories(db, log)
	seedQuickChats(db, log)
}

func seedAdmin(db *gorm.DB, viper *viper.Viper, log *logrus.Logger) {
	email := viper.GetString("admin_email")

	var admin entity.Admin
	err := db.Where("email = ?", email).First(&admin).Error
	if err == nil {
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		log.Fatalf("failed to query seed admin: %v", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(viper.GetString("admin_password")), 10)
	if err != nil {
		log.Fatalf("failed to hash seed admin password: %v", err)
	}

	admin = entity.Admin{
		Email:        email,
		Name:         "Super Admin",
		PasswordHash: string(hash),
		Role:         "superadmin",
	}
	if err := db.Create(&admin).Error; err != nil {
		log.Fatalf("failed to seed admin: %v", err)
	}
	log.Infof("seeded admin: %s", email)
}

func seedSettings(db *gorm.DB, log *logrus.Logger) {
	defaults := []entity.Setting{
		{Key: "app_name", Value: "Cilo", ValueType: "string"},
		{Key: "app_description", Value: "Asisten HR berbasis AI untuk membantu pertanyaan karyawan.", ValueType: "string"},
		{Key: "timezone", Value: "Asia/Jakarta", ValueType: "string"},
		{Key: "answer_threshold", Value: "55", ValueType: "number"},
		{Key: "response_timeout", Value: "30", ValueType: "number"},
		{Key: "log_unanswered", Value: "true", ValueType: "boolean"},
		{Key: "quality_alert", Value: "true", ValueType: "boolean"},
		// New-conversation welcome messages served by the backend
		// (DROID.md). Placeholders: {first_name}, {name}.
		{Key: "welcome_greeting", Value: "Halo, {first_name}! 👋", ValueType: "string"},
		{Key: "welcome_intro", Value: "Aku Cilo, asisten kepegawaianmu. Ada yang bisa aku bantu seputar kepegawaian hari ini? Kamu juga bisa kirim foto atau dokumen ya! 😊", ValueType: "string"},
	}

	for i := range defaults {
		var count int64
		if err := db.Model(&entity.Setting{}).Where("key = ?", defaults[i].Key).Count(&count).Error; err != nil {
			log.Fatalf("failed to query seed setting %s: %v", defaults[i].Key, err)
		}
		if count > 0 {
			continue
		}
		if err := db.Create(&defaults[i]).Error; err != nil {
			log.Fatalf("failed to seed setting %s: %v", defaults[i].Key, err)
		}
	}
	log.Info("default settings are available")
}

func seedCategories(db *gorm.DB, log *logrus.Logger) {
	defaults := []entity.Category{
		{Name: "HRD", Description: "Kebijakan HR, cuti, izin, dan hubungan karyawan", Phone: "021-5551", Status: "active"},
		{Name: "IT Helpdesk", Description: "Dukungan teknis, akun, perangkat, dan aplikasi kantor", Phone: "021-5552", Status: "active"},
		{Name: "Payroll", Description: "Gaji, tunjangan, slip gaji, dan reimbursement", Phone: "021-5553", Status: "active"},
		{Name: "Fasilitas", Description: "Fasilitas kantor, ruang rapat, dan aset perusahaan", Phone: "021-5554", Status: "active"},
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

func seedQuickChats(db *gorm.DB, log *logrus.Logger) {
	defaults := []entity.QuickChat{
		{Label: "Aturan cuti tahunan", Prompt: "Bagaimana aturan cuti tahunan di perusahaan?", SortOrder: 1, Status: "active"},
		{Label: "Pengajuan izin sakit", Prompt: "Bagaimana cara mengajukan izin sakit?", SortOrder: 2, Status: "active"},
		{Label: "Slip gaji", Prompt: "Bagaimana cara mendapatkan slip gaji saya?", SortOrder: 3, Status: "active"},
		{Label: "Jam kerja kantor", Prompt: "Apa jam kerja kantor saat ini?", SortOrder: 4, Status: "active"},
		{Label: "Kontak IT Helpdesk", Prompt: "Bagaimana cara menghubungi IT Helpdesk?", SortOrder: 5, Status: "active"},
		// Instant-reply shortcuts (DROID.md flowchart step A.2): sending the
		// shortcut command answers with the template immediately.
		{
			Label: "Sapa Cilo", Prompt: "Halo", Shortcut: "/salam",
			Answer:    "Halo! Saya Cilo, asisten HR. Silakan tanyakan hal seputar kebijakan kantor, cuti, izin, atau fasilitas perusahaan. Ketik pesan Anda di bawah ini.",
			SortOrder: 6,
			Status:    "active",
		},
		{
			Label: "Kontak penting", Prompt: "Siapa kontak penting HR?", Shortcut: "/kontak",
			Answer:    "Kontak penting: HRD 021-5551 · IT Helpdesk 021-5552 · Payroll 021-5553 · Fasilitas 021-5554. Anda juga bisa menekan tombol Kontak di kanan atas untuk melihat kartu kontak lengkap.",
			SortOrder: 7,
			Status:    "active",
		},
	}

	for i := range defaults {
		var count int64
		if err := db.Model(&entity.QuickChat{}).Where("label = ?", defaults[i].Label).Count(&count).Error; err != nil {
			log.Fatalf("failed to query seed quick chat %s: %v", defaults[i].Label, err)
		}
		if count > 0 {
			continue
		}
		if err := db.Create(&defaults[i]).Error; err != nil {
			log.Fatalf("failed to seed quick chat %s: %v", defaults[i].Label, err)
		}
	}
	log.Info("default quick chats are available")
}
