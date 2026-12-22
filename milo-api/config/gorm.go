package config

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"github.com/milo-chatbot/milo-api/entity"
	"github.com/milo-chatbot/milo-api/helper"
)

var schemaNamePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// dbBootLog emits one database-bootstrap log line in the standard chat
// format (DROID.md fix-list "logger logrus" #3): "request" marks a starting
// step, "response" its outcome — the caller picks the level (Info success,
// Warn degraded-but-continuing, Fatal when the process cannot start).
func dbBootLog(log *logrus.Logger, sessionID, action string, content any) *logrus.Entry {
	return log.WithFields(helper.LogFields(sessionID, "DATABASE CONFIG", action, content))
}

// NewDatabase connects Postgres, migrates the schema, and ensures the core
// bootstrap rows exist (admin user + system_settings; insert-only). The
// knowledge-base seed is TAKEN OUT (DROID.md fix-list: "takeout seed-nya
// tanpa menghapus datanya") — boot never creates or touches knowledge
// content; the rows already in the database stay as they are.
func NewDatabase(viper *viper.Viper, log *logrus.Logger) *gorm.DB {
	// DROID.md fix-list (logger logrus #3): starting counts as "request".
	sessionID := helper.GenerateSessionID()
	dbBootLog(log, sessionID, "request", fiber.Map{"step": "connect"}).Info("")

	rawURL := viper.GetString("database_url")
	if rawURL == "" {
		dbBootLog(log, sessionID, "response", helper.FailLog(fiber.StatusInternalServerError, "DATABASE_URL is required")).Fatal("")
	}

	dsn, schema, err := helper.NormalizeDSN(rawURL)
	if err != nil {
		dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
	}
	dbBootLog(log, sessionID, "response", fiber.Map{"step": "dsn", "schema": schema}).Info("")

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
		dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
	}

	sqlDB, err := db.DB()
	if err != nil {
		dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
	}
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	ensureSchema(db, schema, log, sessionID)
	ensureVectorExtension(db, log, sessionID)
	migrateSchema(db, log, sessionID)
	bootstrapCoreRows(db, viper, log, sessionID)

	return db
}

type logrusWriter struct {
	Logger *logrus.Logger
}

func (l *logrusWriter) Printf(message string, args ...interface{}) {
	l.Logger.Tracef(message, args...)
}

func ensureSchema(db *gorm.DB, schema string, log *logrus.Logger, sessionID string) {
	if !schemaNamePattern.MatchString(schema) {
		dbBootLog(log, sessionID, "response", helper.FailLog(fiber.StatusInternalServerError, "invalid database schema name: "+schema)).Fatal("")
	}
	if err := db.Exec(fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", schema)).Error; err != nil {
		dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
	}
}

// ensureVectorExtension installs the pgvector extension. The DROID.md schema
// stores the embeddings on document_chunks.embedding and faqs.embedding, so the
// extension is mandatory: without it those tables cannot be created.
func ensureVectorExtension(db *gorm.DB, log *logrus.Logger, sessionID string) {
	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS vector").Error; err != nil {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "pgvector", "error": err.Error()}).Warn("")
		dbBootLog(log, sessionID, "response", helper.FailLog(fiber.StatusInternalServerError, "pgvector is required by the milo schema (document_chunks.embedding, faqs.embedding). "+
			"Install it on the database server: Docker -> use image pgvector/pgvector (same Postgres major version); "+
			"Debian/Ubuntu -> apt-get install postgresql-<major>-pgvector, then restart milo-api. "+
			"Verify with: go run ./tools/dbcheck")).Fatal("")
	}
}

// obsoleteTables are tables created by earlier schema revisions that are no
// longer part of the design. They are dropped on migration so the schema
// stays exact. (milo.feedbacks was resurrected by the DROID.md fix-list â€”
// the chat feedback feature â€” so it is no longer dropped.)
var obsoleteTables = []string{
	"milo.chunk_embeddings",
	"milo.citations",
	"milo.settings",
	"milo.admins",
}

// schemaColumnExists reports whether a column is present on a table of the
// milo schema (information_schema, safe against entity drift).
func schemaColumnExists(db *gorm.DB, table string, column string) bool {
	var count int
	if err := db.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = 'milo' AND table_name = $1 AND column_name = $2`,
		strings.TrimPrefix(table, "milo."), column).Scan(&count).Error; err != nil {
		return false
	}
	return count > 0
}

// migrateSchema brings the milo schema to the DROID.md 14-table design.
//
// Earlier revisions used different column names (messages.role/content,
// documents.index_status, ...). GORM's AutoMigrate adds columns but never
// renames them, so when an incompatible table is detected the affected schema
// is dropped first and recreated (DROID.md explicitly allows resetting the
// dev database). Detection is idempotent: once the new schema is in place no
// further drops happen.
func migrateSchema(db *gorm.DB, log *logrus.Logger, sessionID string) {
	dbBootLog(log, sessionID, "request", fiber.Map{"step": "migrate"}).Info("")
	for _, table := range obsoleteTables {
		if err := db.Migrator().DropTable(table); err != nil {
			dbBootLog(log, sessionID, "response", fiber.Map{"step": "drop obsolete table " + table, "error": err.Error()}).Warn("")
		}
	}

	if needsSchemaReset(db) || hasUUIDIDs(db) {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "schema reset", "reason": "incompatible milo schema detected (pre-DROID.md layout / uuid ids): dropping and recreating the tables"}).Info("")
		if err := db.Migrator().DropTable(knownTables()...); err != nil {
			dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
		}
	}

	targets := knownTables()

	// Feedback rating became a boolean (DROID.md fix-list: puas = true,
	// tidak puas = false; older dev rows stored the varchar PUAS/TIDAK_PUAS,
	// even older BERGUNA/TIDAK_BERGUNA). Postgres cannot cast varchar to
	// boolean automatically and AutoMigrate never supplies a USING clause,
	// so convert the column BEFORE AutoMigrate while it is still text.
	if db.Migrator().HasTable("milo.feedbacks") {
		var ratingType string
		if err := db.Raw(`SELECT data_type FROM information_schema.columns
			WHERE table_schema = 'milo' AND table_name = 'feedbacks' AND column_name = 'rating'`).
			Scan(&ratingType).Error; err != nil {
			dbBootLog(log, sessionID, "response", fiber.Map{"step": "inspect feedbacks.rating type", "error": err.Error()}).Warn("")
		} else if ratingType == "character varying" || ratingType == "varchar" || ratingType == "text" {
			if err := db.Exec(`ALTER TABLE milo.feedbacks ALTER COLUMN rating TYPE boolean
				USING CASE UPPER(btrim(rating)) WHEN 'PUAS' THEN true WHEN 'BERGUNA' THEN true ELSE false END`).Error; err != nil {
				dbBootLog(log, sessionID, "response", fiber.Map{"step": "convert feedbacks.rating to boolean", "error": err.Error()}).Warn("")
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
			table: "milo.conversations",
			ddl: []string{
				`ALTER TABLE milo.conversations ADD COLUMN nik varchar(64), ADD COLUMN user_name varchar(255)`,
				`UPDATE milo.conversations cv SET nik = COALESCE(NULLIF(u.nik, ''), 'sso:' || u.sso_id), user_name = u.name
				 FROM milo.users u WHERE u.id = cv.user_id`,
				`ALTER TABLE milo.conversations ALTER COLUMN nik SET NOT NULL`,
				`ALTER TABLE milo.conversations DROP COLUMN user_id`,
			},
		},
		{
			table: "milo.feedbacks",
			ddl: []string{
				`ALTER TABLE milo.feedbacks ADD COLUMN nik varchar(64)`,
				`UPDATE milo.feedbacks fb SET nik = COALESCE(NULLIF(u.nik, ''), 'sso:' || u.sso_id)
				 FROM milo.users u WHERE u.id = fb.user_id`,
				`ALTER TABLE milo.feedbacks ALTER COLUMN nik SET NOT NULL`,
				`ALTER TABLE milo.feedbacks DROP COLUMN user_id`,
			},
		},
	} {
		if schemaColumnExists(db, step.table, "user_id") && !schemaColumnExists(db, step.table, "nik") {
			for _, statement := range step.ddl {
				if err := db.Exec(statement).Error; err != nil {
					dbBootLog(log, sessionID, "response", fiber.Map{"step": "convert " + step.table + " user_id -> nik", "error": err.Error()}).Warn("")
					break
				}
			}
		}
	}
	if err := db.Exec(`DELETE FROM milo.users WHERE role = 'EMPLOYEE'`).Error; err != nil {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "take EMPLOYEE rows out of milo.users", "error": err.Error()}).Warn("")
	}

	// DROID.md fix-list ("untuk nik table users, not null dan unique"):
	// remaining rows are admins only, so give every empty nik a stable
	// unique value derived from the unique sso_id, then enforce NOT NULL.
	// The partial users_nik_unique is swapped for a full unique index after
	// AutoMigrate (see below) — order matters: backfill first, index later.
	if schemaColumnExists(db, "milo.users", "nik") {
		if err := db.Exec(`UPDATE milo.users SET nik = 'admin:' || sso_id
			WHERE COALESCE(btrim(nik), '') = ''`).Error; err != nil {
			dbBootLog(log, sessionID, "response", fiber.Map{"step": "backfill empty milo.users.nik", "error": err.Error()}).Warn("")
		}
		if err := db.Exec(`ALTER TABLE milo.users ALTER COLUMN nik SET NOT NULL`).Error; err != nil {
			dbBootLog(log, sessionID, "response", fiber.Map{"step": "set milo.users.nik NOT NULL", "error": err.Error()}).Warn("")
		}
	}

	if err := db.AutoMigrate(targets...); err != nil {
		dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
	}

	// HNSW cosine indexes for fast semantic search (DROID.md: similarity
	// search over document_chunks.embedding and faqs.embedding).
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS document_chunks_embedding_hnsw
		ON milo.document_chunks USING hnsw (embedding vector_cosine_ops)`).Error; err != nil {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "document_chunks hnsw index", "error": err.Error()}).Warn("")
	}
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS faqs_embedding_hnsw
		ON milo.faqs USING hnsw (embedding vector_cosine_ops)`).Error; err != nil {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "faqs hnsw index", "error": err.Error()}).Warn("")
	}

	// DROID.md fix-list ("untuk feedback, walaupun chat/message sudah
	// dihapus namun data tidak ikut terhapus"): feedbacks.message_id is a
	// plain column on the entity (no association), but AutoMigrate never
	// drops constraints created by earlier runs — remove whatever FK is
	// still attached to milo.feedbacks so deleting a conversation (cascade
	// conversations -> messages) no longer reaches the feedback rows. The
	// kepuasan aggregate on the admin dashboard reads feedbacks directly,
	// so orphaned ratings keep counting.
	dropFeedbackFKs := []string{}
	if err := db.Raw(`SELECT format('ALTER TABLE milo.feedbacks DROP CONSTRAINT IF EXISTS %I', conname) AS ddl
		FROM pg_constraint
		WHERE connamespace = 'milo'::regnamespace
		  AND conrelid = 'milo.feedbacks'::regclass
		  AND contype = 'f'`).Scan(&dropFeedbackFKs).Error; err != nil {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "list feedbacks foreign keys", "error": err.Error()}).Warn("")
	}
	for _, ddl := range dropFeedbackFKs {
		if err := db.Exec(ddl).Error; err != nil {
			dbBootLog(log, sessionID, "response", fiber.Map{"step": "drop feedbacks foreign key", "error": err.Error()}).Warn("")
		}
	}

	// (Legacy feedback wordings BERGUNA/TIDAK_BERGUNA and the varchar
	// PUAS/TIDAK_PUAS enum are normalized by the boolean conversion above.)
	// Legacy full unique indexes created by earlier AutoMigrate runs (entity
	// tags) include empty strings, so two rows with nik=''/code='' collide
	// (SSO dev users have no NIK). Uniqueness is enforced by the partial
	// indexes below instead; drop the full ones when they still exist.
	for _, legacy := range []string{
		"DROP INDEX IF EXISTS milo.idx_milo_users_nik",
		"DROP INDEX IF EXISTS milo.idx_milo_conversations_code",
		"DROP INDEX IF EXISTS milo.idx_milo_categories_code",
		"DROP INDEX IF EXISTS milo.idx_milo_quick_chats_shortcut",
	} {
		if err := db.Exec(legacy).Error; err != nil {
			dbBootLog(log, sessionID, "response", fiber.Map{"step": "drop legacy unique index", "error": err.Error()}).Warn("")
		}
	}

	// Partial unique indexes for nullable-unique fields: empty values may
	// repeat, non-empty values must be unique.
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS quick_chats_shortcut_unique
		ON milo.quick_chats (LOWER(shortcut)) WHERE shortcut <> ''`).Error; err != nil {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "quick_chats shortcut unique index", "error": err.Error()}).Warn("")
	}
	// users.nik is NOT NULL (backfilled above), so its uniqueness is a FULL
	// unique index (DROID.md fix-list) — drop the old partial index first:
	// CREATE ... IF NOT EXISTS would keep the partial one alive by name.
	if err := db.Exec(`DROP INDEX IF EXISTS milo.users_nik_unique`).Error; err != nil {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "drop partial users_nik_unique", "error": err.Error()}).Warn("")
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS users_nik_unique
		ON milo.users (nik)`).Error; err != nil {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "users nik unique index", "error": err.Error()}).Warn("")
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS categories_code_unique
		ON milo.categories (code) WHERE code <> ''`).Error; err != nil {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "categories code unique index", "error": err.Error()}).Warn("")
	}
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS conversations_code_unique
		ON milo.conversations (code) WHERE code <> ''`).Error; err != nil {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "conversations code unique index", "error": err.Error()}).Warn("")
	}

	dbBootLog(log, sessionID, "response", fiber.Map{"step": "migrate", "status": "completed", "tables": len(targets)}).Info("")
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

// needsSchemaReset reports whether milo.messages exists in the old layout
// (column "role" instead of the DROID.md "sender").
func needsSchemaReset(db *gorm.DB) bool {
	if !db.Migrator().HasTable("milo.messages") {
		return false
	}
	return !db.Migrator().HasColumn(&entity.Message{}, "sender")
}

// hasUUIDIDs reports whether any milo table still carries the legacy uuid
// "id" column (DROID.md fix-list db campion: uuid ganti BIGINT, hanya
// system_settings yang tetap smallint). GORM AutoMigrate never changes a
// column type, so the schema is dropped once and recreated with bigint ids —
// the same dev-database reset policy as needsSchemaReset above.
func hasUUIDIDs(db *gorm.DB) bool {
	var count int
	if err := db.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = 'milo' AND column_name = 'id' AND data_type = 'uuid'`).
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
func bootstrapCoreRows(db *gorm.DB, viper *viper.Viper, log *logrus.Logger, sessionID string) {
	ensureAdminUser(db, viper, log, sessionID)
	ensureSystemSettings(db, log, sessionID)
}

// ensureAdminUser creates the initial ADMIN users row when missing. The
// admin login is email-only (no password, DROID.md fix-list); the row exists
// so admin actions can be attributed in audit_logs.
//
// DROID.md fix-list (boot "duplicate key value violates unique constraint
// idx_milo_users_sso_id"): the row is looked up by its UNIQUE key (sso_id)
// alone — never by (role, sso_id). An existing row whose role drifted from
// the documented ADMIN value (e.g. a legacy SUPERADMIN/employee-era value)
// used to miss the role-filtered lookup, so the bootstrap tried to INSERT
// the same sso_id and collided with the unique index. When the row exists
// but its role is not ADMIN it is normalized back to ADMIN (the only
// documented users.role value, DROID.md enum EMPLOYEE|ADMIN after the
// EMPLOYEE takeout), and empty nik / is_active are self-healed.
func ensureAdminUser(db *gorm.DB, viper *viper.Viper, log *logrus.Logger, sessionID string) {
	email := viper.GetString("admin_email")

	// Unscoped: the unique index on sso_id is FULL (ignores deleted_at), so a
	// soft-deleted row still occupies the slot. Looking it up unscoped lets
	// the repair revive it instead of colliding on INSERT.
	var user entity.User
	err := db.Unscoped().Where("sso_id = ?", email).First(&user).Error
	if err == nil {
		repairAdminUser(db, &user, email, log, sessionID)
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
	}

	admin := entity.User{
		SsoID:    email,
		NIK:      "admin:" + email,
		Name:     "Super Admin",
		Role:     entity.RoleAdmin,
		IsActive: true,
	}
	// Race-safe insert: a parallel instance (or the milo-portal fallback) may
	// have created the row between the SELECT above and this INSERT. The
	// unique index on sso_id turns the duplicate into a no-op instead of a
	// fatal 23505.
	if err := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "sso_id"}}, DoNothing: true}).
		Create(&admin).Error; err != nil {
		dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
	}
	if admin.ID == 0 {
		// The row already existed (conflict) — load and repair it.
		if err := db.Unscoped().Where("sso_id = ?", email).First(&user).Error; err != nil {
			dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
		}
		repairAdminUser(db, &user, email, log, sessionID)
		return
	}
	dbBootLog(log, sessionID, "response", fiber.Map{"step": "admin user", "status": "available", "email": email}).Info("")
}

// repairAdminUser self-heals the bootstrap admin row in place when it exists
// under a drifted role, a soft-deleted state, or with missing NOT NULL /
// activity values — without touching a healthy row (no writes at all in the
// common case).
func repairAdminUser(db *gorm.DB, user *entity.User, email string, log *logrus.Logger, sessionID string) {
	updates := map[string]any{}
	if user.DeletedAt.Valid {
		// Degraded-but-continuing: the repair below revives the row.
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "admin user repair", "email": email, "warning": "soft-deleted; reviving it"}).Warn("")
		updates["deleted_at"] = nil
	}
	if !strings.EqualFold(strings.TrimSpace(user.Role), entity.RoleAdmin) {
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "admin user repair", "email": email, "warning": fmt.Sprintf("role %q (expected %s); normalizing", user.Role, entity.RoleAdmin)}).Warn("")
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
		dbBootLog(log, sessionID, "response", fiber.Map{"step": "admin user repair", "email": email, "error": err.Error()}).Warn("")
		return
	}
	dbBootLog(log, sessionID, "response", fiber.Map{"step": "admin user repair", "email": email, "status": "repaired"}).Info("")
}

// defaultBootstrapThreshold mirrors the system_settings default (50 = the
// pgvector cosine-similarity percent scale; see the calibration notes in
// app/setting/setting.repository.go).
const defaultBootstrapThreshold = 50

// ensureSystemSettings creates the single system_settings row (id = 1) with
// the documented defaults when missing. An existing row is NEVER touched —
// threshold recalibration and every other change belongs to
// PUT /v1/admin/settings (DROID.md fix-list: takeout seed).
func ensureSystemSettings(db *gorm.DB, log *logrus.Logger, sessionID string) {
	var count int64
	if err := db.Model(&entity.SystemSetting{}).Where("id = ?", 1).Count(&count).Error; err != nil {
		dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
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
		dbBootLog(log, sessionID, "response", helper.MessageLog(fiber.StatusInternalServerError, err)).Fatal("")
	}
	dbBootLog(log, sessionID, "response", fiber.Map{"step": "system settings", "status": "default row created"}).Info("")
}
