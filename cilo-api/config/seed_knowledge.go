package config

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/docs"
	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

// Seed identities (DROID.md seed kategori "Time Management"). Everything in
// the knowledge-base/master tables that is NOT part of this set is removed at
// boot. Users, settings, conversations, messages, audit logs, and
// notifications are untouched.
const (
	tmCategoryName = "Time Management"
	tmTitle        = "Panduan Time Management untuk Karyawan"
)

var tmChecksum = helper.Sha256Hex(string(docs.TimeManagementKnowledgePDF))

// seedKnowledgeBaseCleanup runs before the idempotent seeds and removes every
// knowledge-base/master row outside the Time Management seed set: quick
// chats, quick-chat tags, documents, FAQs, and contact categories. Order
// matters: documents before categories (FK RESTRICT); quick-chat tags are
// safe anytime (quick_chats.category_id is SET NULL).
func seedKnowledgeBaseCleanup(db *gorm.DB, log *logrus.Logger) {
	if res := db.Where("LOWER(shortcut) NOT IN ?", tmQuickChatShortcuts()).Delete(&entity.QuickChat{}); res.Error != nil {
		log.Warnf("knowledge seed cleanup: quick chats: %v", res.Error)
	} else if res.RowsAffected > 0 {
		log.Infof("knowledge seed cleanup: removed %d quick chat(s) outside the seed set", res.RowsAffected)
	}

	if res := db.Where("name <> ?", tmCategoryName).Delete(&entity.QuickChatCategory{}); res.Error != nil {
		log.Warnf("knowledge seed cleanup: quick chat categories: %v", res.Error)
	} else if res.RowsAffected > 0 {
		log.Infof("knowledge seed cleanup: removed %d quick chat tag(s) outside the seed set", res.RowsAffected)
	}

	// Unscoped: also purge previously soft-deleted rows; document_chunks and
	// ingest_jobs follow via CASCADE.
	if res := db.Unscoped().
		Where("checksum_sha256 <> ? AND title <> ?", tmChecksum, tmTitle).
		Delete(&entity.Document{}); res.Error != nil {
		log.Warnf("knowledge seed cleanup: documents: %v", res.Error)
	} else if res.RowsAffected > 0 {
		log.Infof("knowledge seed cleanup: removed %d document(s) outside the seed set", res.RowsAffected)
	}

	if res := db.Where("question NOT IN ?", tmFaqQuestions()).Delete(&entity.Faq{}); res.Error != nil {
		log.Warnf("knowledge seed cleanup: faqs: %v", res.Error)
	} else if res.RowsAffected > 0 {
		log.Infof("knowledge seed cleanup: removed %d faq(s) outside the seed set", res.RowsAffected)
	}

	if res := db.Where("name <> ?", tmCategoryName).Delete(&entity.Category{}); res.Error != nil {
		log.Warnf("knowledge seed cleanup: categories: %v", res.Error)
	} else if res.RowsAffected > 0 {
		log.Infof("knowledge seed cleanup: removed %d categor(y/ies) outside the seed set", res.RowsAffected)
	}
}

// seedKnowledgeDocument registers the bundled one-page Time Management PDF
// (DROID.md seed kategori "Time Management") as the initial knowledge-base
// document through the REAL ingest pipeline — the same path as an admin
// upload: Cloudinary upload → documents row (PERLU_DIPROSES) → ingest_jobs
// ANTRE → LPUSH queue:ingest (the embedded worker then parses, chunks, and
// embeds it). Idempotent: the checksum of the bundled bytes is matched first,
// so a re-boot never re-uploads.
//
// Best-effort by design: when Cloudinary or Redis is unavailable the seed is
// skipped with a warning (the file can still be uploaded via the admin UI);
// boot never fails because of it.
func seedKnowledgeDocument(db *gorm.DB, cfg *viper.Viper, rdb *redis.Client, log *logrus.Logger) {
	if rdb == nil {
		log.Warn("knowledge seed skipped: redis is not configured")
		return
	}
	if cfg.GetString("cloudinary_url") == "" {
		log.Warn("knowledge seed skipped: CLOUDINARY_URL is not configured (upload the bundled document via the admin UI instead)")
		return
	}

	checksum := tmChecksum

	var count int64
	if err := db.Model(&entity.Document{}).
		Where("checksum_sha256 = ?", checksum).
		Count(&count).Error; err != nil {
		log.Warnf("knowledge seed skipped: failed to query documents: %v", err)
		return
	}
	if count > 0 {
		log.Info("knowledge seed: bundled Time Management document is already registered")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Warnf("knowledge seed skipped: redis unreachable: %v", err)
		return
	}

	cloudinary, err := helper.NewCloudinaryClient(cfg.GetString("cloudinary_url"))
	if err != nil {
		log.Warnf("knowledge seed skipped: %v", err)
		return
	}

	upload, err := cloudinary.UploadDocument(ctx, docs.TimeManagementKnowledgeFileName, bytes.NewReader(docs.TimeManagementKnowledgePDF), int64(len(docs.TimeManagementKnowledgePDF)))
	if err != nil {
		log.Warnf("knowledge seed skipped: cloudinary upload failed: %v", err)
		return
	}

	document := &entity.Document{
		Title:          tmTitle,
		CategoryID:     categoryIDByName(db, tmCategoryName),
		Version:        "v1.0",
		Description:    "Panduan satu halaman tentang time management: pengertian, prinsip utama, teknik yang dianjurkan (matriks Eisenhower, Pomodoro, time blocking, aturan dua menit), penerapan di tempat kerja, dan evaluasi mingguan — dokumen pengetahuan awal Cilo (seed).",
		FileName:       docs.TimeManagementKnowledgeFileName,
		S3Key:          upload.PublicID,
		FileURL:        upload.SecureURL,
		MimeType:       "application/pdf",
		SizeBytes:      int64(len(docs.TimeManagementKnowledgePDF)),
		ChecksumSHA256: checksum,
		Status:         entity.DocumentPending,
		UploadedBy:     adminUserID(db, cfg),
	}
	if err := db.Create(document).Error; err != nil {
		log.Warnf("knowledge seed skipped: failed to save document row: %v", err)
		return
	}

	if err := db.Create(&entity.IngestJob{
		DocumentID: document.ID,
		Status:     entity.IngestQueued,
	}).Error; err != nil {
		log.Warnf("knowledge seed: failed to record ingest job: %v (worker may still pick the document up)", err)
	}

	// Same payload/queue as document.pushIngestJob (queue:ingest).
	payload, err := json.Marshal(map[string]string{
		"document_id": document.ID.String(),
		"action":      "ingest",
	})
	if err == nil {
		err = rdb.LPush(ctx, "queue:ingest", string(payload)).Err()
	}
	if err != nil {
		log.Warnf("knowledge seed: failed to enqueue ingest job: %v (use reindex on the admin document page)", err)
		return
	}

	log.Infof("knowledge seed: bundled Time Management document registered (document %s, ingest queued)", document.ID)
}

// categoryIDByName resolves a seeded contact category id (nil when missing).
func categoryIDByName(db *gorm.DB, name string) *uuid.UUID {
	var category entity.Category
	if err := db.Where("name = ?", name).First(&category).Error; err != nil {
		return nil
	}
	return &category.ID
}

// adminUserID returns the seeded ADMIN users row id (attributes the seed
// document upload); nil when absent.
func adminUserID(db *gorm.DB, cfg *viper.Viper) *uuid.UUID {
	var user entity.User
	if err := db.Where("role = ? AND sso_id = ?", entity.RoleAdmin, cfg.GetString("admin_email")).First(&user).Error; err != nil {
		return nil
	}
	return &user.ID
}
