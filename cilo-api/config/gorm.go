package config

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

var schemaNamePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// NewDatabase connects Postgres, migrates the schema, and ensures the core
// bootstrap rows exist (admin user + system_settings; insert-only). The
// knowledge-base seed is TAKEN OUT (DROID.md fix-list: "takeout seed-nya
// tanpa menghapus datanya") — boot never creates or touches knowledge
// content; the rows already in the database stay as they are.
func NewDatabase(viper *viper.Viper, log *logrus.Logger) *gorm.DB {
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
	bootstrapCoreRows(db, viper, log)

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
// stays exact. (cilo.feedbacks was resurrected by the DROID.md fix-list â€”
// the chat feedback feature â€” so it is no longer dropped.)
var obsoleteTables = []string{
	"cilo.chunk_embeddings",
	"cilo.citations",
	"cilo.settings",
	"cilo.admins",
}

// schemaColumnExists reports whether a column is present on a table of the
// cilo schema (information_schema, safe against entity drift).
func schemaColumnExists(db *gorm.DB, table string, column string) bool {
	var count int
	if err := db.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = 'cilo' AND table_name = $1 AND column_name = $2`,
		strings.TrimPrefix(table, "cilo."), column).Scan(&count).Error; err != nil {
		return false
	}
	return count > 0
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

	if needsSchemaReset(db) || hasUUIDIDs(db) {
		fmt.Println("incompatible cilo schema detected (pre-DROID.md layout / uuid ids): dropping and recreating the tables")
		if err := db.Migrator().DropTable(knownTables()...); err != nil {
			log.Fatalf("failed to reset cilo schema: %v", err)
		}
	}

	targets := knownTables()

	// Feedback rating became a boolean (DROID.md fix-list: puas = true,
	// tidak puas = false; older dev rows stored the varchar PUAS/TIDAK_PUAS,
	// even older BERGUNA/TIDAK_BERGUNA). Postgres cannot cast varchar to
	// boolean automatically and AutoMigrate never supplies a USING clause,
	// so convert the column BEFORE AutoMigrate while it is still text.
	if db.Migrator().HasTable("cilo.feedbacks") {
		var ratingType string
		if err := db.Raw(`SELECT data_type FROM information_schema.columns
			WHERE table_schema = 'cilo' AND table_name = 'feedbacks' AND column_name = 'rating'`).
			Scan(&ratingType).Error; err != nil {
			fmt.Printf("could not inspect feedbacks.rating type: %v\n", err)
		} else if ratingType == "character varying" || ratingType == "varchar" || ratingType == "text" {
			if err := db.Exec(`ALTER TABLE cilo.feedbacks ALTER COLUMN rating TYPE boolean
				USING CASE UPPER(btrim(rating)) WHEN 'PUAS' THEN true WHEN 'BERGUNA' THEN true ELSE false END`).Error; err != nil {
				fmt.Printf("could not convert feedbacks.rating to boolean: %v\n", err)
			}
		}
	}

	// DROID.md fix-list (users ADMIN-only): employee identity is bypassed
	// from the decoded JWT, so conversations.user_id and feedbacks.user_id
	// were REPLACED by nik. Convert the columns BEFORE AutoMigrate (GORM
	// never renames): add nik (+ the user_name display snapshot on
	// conversations), backfill from the legacy users rows, drop user_id
	// (its FK constraint goes with the column in Postgres), then take the
	// EMPLOYEE rows out of users — admins stay.
	for _, step := range []struct {
		table string
		ddl   []string
	}{
		{
			table: "cilo.conversations",
			ddl: []string{
				`ALTER TABLE cilo.conversations ADD COLUMN nik varchar(64), ADD COLUMN user_name varchar(255)`,
				`UPDATE cilo.conversations cv SET nik = COALESCE(NULLIF(u.nik, ''), 'sso:' || u.sso_id), user_name = u.name
				 FROM cilo.users u WHERE u.id = cv.user_id`,
				`ALTER TABLE cilo.conversations ALTER COLUMN nik SET NOT NULL`,
				`ALTER TABLE cilo.conversations DROP COLUMN user_id`,
			},
		},
		{
			table: "cilo.feedbacks",
			ddl: []string{
				`ALTER TABLE cilo.feedbacks ADD COLUMN nik varchar(64)`,
				`UPDATE cilo.feedbacks fb SET nik = COALESCE(NULLIF(u.nik, ''), 'sso:' || u.sso_id)
				 FROM cilo.users u WHERE u.id = fb.user_id`,
				`ALTER TABLE cilo.feedbacks ALTER COLUMN nik SET NOT NULL`,
				`ALTER TABLE cilo.feedbacks DROP COLUMN user_id`,
			},
		},
	} {
		if schemaColumnExists(db, step.table, "user_id") && !schemaColumnExists(db, step.table, "nik") {
			for _, statement := range step.ddl {
				if err := db.Exec(statement).Error; err != nil {
					fmt.Printf("could not convert %s user_id -> nik: %v\n", step.table, err)
					break
				}
			}
		}
	}
	if err := db.Exec(`DELETE FROM cilo.users WHERE role = 'EMPLOYEE'`).Error; err != nil {
		fmt.Printf("could not take EMPLOYEE rows out of cilo.users: %v\n", err)
	}

	// DROID.md fix-list ("untuk nik table users, not null dan unique"):
	// remaining rows are admins only, so give every empty nik a stable
	// unique value derived from the unique sso_id, then enforce NOT NULL.
	// The partial users_nik_unique is swapped for a full unique index after
	// AutoMigrate (see below) — order matters: backfill first, index later.
	if schemaColumnExists(db, "cilo.users", "nik") {
		if err := db.Exec(`UPDATE cilo.users SET nik = 'admin:' || sso_id
			WHERE COALESCE(btrim(nik), '') = ''`).Error; err != nil {
			fmt.Printf("could not backfill empty cilo.users.nik: %v\n", err)
		}
		if err := db.Exec(`ALTER TABLE cilo.users ALTER COLUMN nik SET NOT NULL`).Error; err != nil {
			fmt.Printf("could not set cilo.users.nik NOT NULL: %v\n", err)
		}
	}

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

	// DROID.md fix-list ("untuk feedback, walaupun chat/message sudah
	// dihapus namun data tidak ikut terhapus"): feedbacks.message_id is a
	// plain column on the entity (no association), but AutoMigrate never
	// drops constraints created by earlier runs — remove whatever FK is
	// still attached to cilo.feedbacks so deleting a conversation (cascade
	// conversations -> messages) no longer reaches the feedback rows. The
	// kepuasan aggregate on the admin dashboard reads feedbacks directly,
	// so orphaned ratings keep counting.
	dropFeedbackFKs := []string{}
	if err := db.Raw(`SELECT format('ALTER TABLE cilo.feedbacks DROP CONSTRAINT IF EXISTS %I', conname) AS ddl
		FROM pg_constraint
		WHERE connamespace = 'cilo'::regnamespace
		  AND conrelid = 'cilo.feedbacks'::regclass
		  AND contype = 'f'`).Scan(&dropFeedbackFKs).Error; err != nil {
		fmt.Printf("could not list feedbacks foreign keys: %v\n", err)
	}
	for _, ddl := range dropFeedbackFKs {
		if err := db.Exec(ddl).Error; err != nil {
			fmt.Printf("could not drop feedbacks foreign key: %v\n", err)
		}
	}

	// (Legacy feedback wordings BERGUNA/TIDAK_BERGUNA and the varchar
	// PUAS/TIDAK_PUAS enum are normalized by the boolean conversion above.)
	// Legacy full unique indexes created by earlier AutoMigrate runs (entity
	// tags) include empty strings, so two rows with nik=''/code='' collide
	// (SSO dev users have no NIK). Uniqueness is enforced by the partial
	// indexes below instead; drop the full ones when they still exist.
	for _, legacy := range []string{
		"DROP INDEX IF EXISTS cilo.idx_cilo_users_nik",
		"DROP INDEX IF EXISTS cilo.idx_cilo_conversations_code",
		"DROP INDEX IF EXISTS cilo.idx_cilo_categories_code",
		"DROP INDEX IF EXISTS cilo.idx_cilo_quick_chats_shortcut",
	} {
		if err := db.Exec(legacy).Error; err != nil {
			fmt.Printf("could not drop legacy unique index: %v\n", err)
		}
	}

	// Partial unique indexes for nullable-unique fields: empty values may
	// repeat, non-empty values must be unique.
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS quick_chats_shortcut_unique
		ON cilo.quick_chats (LOWER(shortcut)) WHERE shortcut <> ''`).Error; err != nil {
		fmt.Printf("could not create quick_chats shortcut unique index: %v\n", err)
	}
	// users.nik is NOT NULL (backfilled above), so its uniqueness is a FULL
	// unique index (DROID.md fix-list) — drop the old partial index first:
	// CREATE ... IF NOT EXISTS would keep the partial one alive by name.
	if err := db.Exec(`DROP INDEX IF EXISTS cilo.users_nik_unique`).Error; err != nil {
		fmt.Printf("could not drop partial users_nik_unique: %v\n", err)
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS users_nik_unique
		ON cilo.users (nik)`).Error; err != nil {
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

// hasUUIDIDs reports whether any cilo table still carries the legacy uuid
// "id" column (DROID.md fix-list db campion: uuid ganti BIGINT, hanya
// system_settings yang tetap smallint). GORM AutoMigrate never changes a
// column type, so the schema is dropped once and recreated with bigint ids —
// the same dev-database reset policy as needsSchemaReset above.
func hasUUIDIDs(db *gorm.DB) bool {
	var count int
	if err := db.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = 'cilo' AND column_name = 'id' AND data_type = 'uuid'`).
		Scan(&count).Error; err != nil {
		return false
	}
	return count > 0
}

// bootstrapCoreRows ensures the two rows the application cannot run without
// exist: the initial ADMIN users row (login attribution) and the single
// system_settings row (id = 1). It is INSERT-ONLY — existing rows are never
// modified or deleted. The knowledge-base seed is taken out (DROID.md
// fix-list: "takeout seed-nya tanpa menghapus datanya"); knowledge content
// lives in the database and is managed entirely from the admin UI.
func bootstrapCoreRows(db *gorm.DB, viper *viper.Viper, log *logrus.Logger) {
	ensureAdminUser(db, viper, log)
	ensureSystemSettings(db, log)
}

// ensureAdminUser creates the initial ADMIN users row when missing. The
// admin login is email-only (no password, DROID.md fix-list); the row exists
// so admin actions can be attributed in audit_logs.
//
// DROID.md fix-list (boot "duplicate key value violates unique constraint
// idx_cilo_users_sso_id"): the row is looked up by its UNIQUE key (sso_id)
// alone — never by (role, sso_id). An existing row whose role drifted from
// the documented ADMIN value (e.g. a legacy SUPERADMIN/employee-era value)
// used to miss the role-filtered lookup, so the bootstrap tried to INSERT
// the same sso_id and collided with the unique index. When the row exists
// but its role is not ADMIN it is normalized back to ADMIN (the only
// documented users.role value, DROID.md enum EMPLOYEE|ADMIN after the
// EMPLOYEE takeout), and empty nik / is_active are self-healed.
func ensureAdminUser(db *gorm.DB, viper *viper.Viper, log *logrus.Logger) {
	email := viper.GetString("admin_email")

	// Unscoped: the unique index on sso_id is FULL (ignores deleted_at), so a
	// soft-deleted row still occupies the slot. Looking it up unscoped lets
	// the repair revive it instead of colliding on INSERT.
	var user entity.User
	err := db.Unscoped().Where("sso_id = ?", email).First(&user).Error
	if err == nil {
		repairAdminUser(db, &user, email, log)
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		log.Fatalf("failed to query admin bootstrap: %v", err)
	}

	admin := entity.User{
		SsoID:    email,
		NIK:      "admin:" + email,
		Name:     "Super Admin",
		Role:     entity.RoleAdmin,
		IsActive: true,
	}
	// Race-safe insert: a parallel instance (or the cilo-admin fallback) may
	// have created the row between the SELECT above and this INSERT. The
	// unique index on sso_id turns the duplicate into a no-op instead of a
	// fatal 23505.
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "sso_id"}}, DoNothing: true}).
		Create(&admin).Error; err != nil {
		log.Fatalf("failed to create admin user: %v", err)
	}
	if admin.ID == 0 {
		// The row already existed (conflict) — load and repair it.
		if err := db.Unscoped().Where("sso_id = ?", email).First(&user).Error; err != nil {
			log.Fatalf("failed to load admin user after conflict: %v", err)
		}
		repairAdminUser(db, &user, email, log)
		return
	}
	fmt.Printf("admin user available: %s\n", email)
}

// repairAdminUser self-heals the bootstrap admin row in place when it exists
// under a drifted role, a soft-deleted state, or with missing NOT NULL /
// activity values — without touching a healthy row (no writes at all in the
// common case).
func repairAdminUser(db *gorm.DB, user *entity.User, email string, log *logrus.Logger) {
	updates := map[string]any{}
	if user.DeletedAt.Valid {
		log.Warnf("admin user %s is soft-deleted; reviving it", email)
		updates["deleted_at"] = nil
	}
	if !strings.EqualFold(strings.TrimSpace(user.Role), entity.RoleAdmin) {
		log.Warnf("admin user %s has role %q (expected %s); normalizing", email, user.Role, entity.RoleAdmin)
		updates["role"] = entity.RoleAdmin
	}
	if strings.TrimSpace(user.NIK) == "" {
		updates["nik"] = "admin:" + email
	}
	if !user.IsActive {
		updates["is_active"] = true
	}
	if len(updates) == 0 {
		return
	}
	// Unscoped so a soft-deleted row can be updated (and revived).
	if err := db.Unscoped().Model(&entity.User{}).Where("id = ?", user.ID).Updates(updates).Error; err != nil {
		log.Warnf("failed to repair admin user %s: %v", email, err)
		return
	}
	fmt.Printf("admin user repaired: %s\n", email)
}

// defaultBootstrapThreshold mirrors the system_settings default (50 = the
// pgvector cosine-similarity percent scale; see the calibration notes in
// app/setting/setting.repository.go).
const defaultBootstrapThreshold = 50

// ensureSystemSettings creates the single system_settings row (id = 1) with
// the documented defaults when missing. An existing row is NEVER touched —
// threshold recalibration and every other change belongs to
// PUT /v1/admin/settings (DROID.md fix-list: takeout seed).
func ensureSystemSettings(db *gorm.DB, log *logrus.Logger) {
	var count int64
	if err := db.Model(&entity.SystemSetting{}).Where("id = ?", 1).Count(&count).Error; err != nil {
		log.Fatalf("failed to query system_settings: %v", err)
	}
	if count > 0 {
		return
	}
	setting := entity.SystemSetting{
		ID:             1,
		Threshold:      defaultBootstrapThreshold,
		TimeoutSeconds: 5,
		PageSize:       10,
		UpdatedAt:      time.Now(),
	}
	if err := db.Create(&setting).Error; err != nil {
		log.Fatalf("failed to create system_settings: %v", err)
	}
	fmt.Println("default system settings are available")
}
