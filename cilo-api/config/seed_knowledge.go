package config

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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

// Seed identities (DROID.md seed kategori "Time Management", "Peraturan
// Perusahaan", dan "CTOD" — Time Management TIDAK di-takeout). Everything in
// the knowledge-base/master tables that is NOT part of this set is removed at
// boot. Users, settings, conversations, messages, audit logs, and
// notifications are untouched.
const (
	tmCategoryName   = "Time Management"
	tmTitle          = "Panduan Time Management untuk Karyawan"
	ppCategoryName   = "Peraturan Perusahaan"
	ppTitle          = "Peraturan Perusahaan: PKWT, Cuti, Lembur, dan Pesangon"
	ctodCategoryName = "CTOD"
	ctodTitle        = "Panduan CTOD KAI Commuter"
)

// seedCategoriesAll lists every seeded contact/knowledge category name; the
// boot cleanup keeps exactly these.
var seedCategoriesAll = []string{tmCategoryName, ppCategoryName, ctodCategoryName}

// seedDocument describes one bundled knowledge document to register through
// the real ingest pipeline (DROID.md: CTOD 1 page; Peraturan Perusahaan 2
// pages digested from UU Nomor 27 Tahun 2026, fokus PKWT/cuti/lembur/
// pesangon; Time Management 1 page).
type seedDocument struct {
	title       string
	category    string
	fileName    string
	pdf         []byte
	description string
}

func seedDocumentsAll() []seedDocument {
	return []seedDocument{
		{
			title:       tmTitle,
			category:    tmCategoryName,
			fileName:    docs.TimeManagementKnowledgeFileName,
			pdf:         docs.TimeManagementKnowledgePDF,
			description: "Panduan satu halaman tentang time management: pengertian, prinsip utama, teknik yang dianjurkan (matriks Eisenhower, Pomodoro, time blocking, aturan dua menit), penerapan di tempat kerja, dan evaluasi mingguan — dokumen pengetahuan awal Cilo (seed).",
		},
		{
			title:       ppTitle,
			category:    ppCategoryName,
			fileName:    docs.CompanyRegulationKnowledgeFileName,
			pdf:         docs.CompanyRegulationKnowledgePDF,
			description: "Ringkasan dua halaman UU Nomor 27 Tahun 2026 tentang Pelindungan Ketenagakerjaan yang berfokus pada perjanjian kerja waktu tertentu (PKWT), cuti dan waktu istirahat, waktu kerja dan lembur, serta pesangon dan hak lainnya saat PHK — dokumen pengetahuan awal Cilo (seed).",
		},
		{
			title:       ctodTitle,
			category:    ctodCategoryName,
			fileName:    docs.CTODKnowledgeFileName,
			pdf:         docs.CTODKnowledgePDF,
			description: "Panduan satu halaman tentang CTOD (Commuter Train Operation Data), sistem data operasi KAI Commuter: pengertian, data yang dikelola (jadwal, realisasi, ketepatan waktu, armada, insiden), manfaat bagi pegawai, serta ketentuan akses — dokumen pengetahuan awal Cilo (seed).",
		},
	}
}

// seedChecksum returns the SHA-256 of the bundled PDF bytes for a seed doc.
func seedChecksum(doc seedDocument) string {
	return helper.Sha256Hex(string(doc.pdf))
}

// seedDocumentPredicates builds the (checksum, title) whitelist of every
// bundled document; the boot cleanup keeps only these rows.
func seedDocumentPredicates() (checksums []string, titles []string) {
	for _, doc := range seedDocumentsAll() {
		checksums = append(checksums, seedChecksum(doc))
		titles = append(titles, doc.title)
	}
	return checksums, titles
}

// seedKnowledgeBaseCleanup runs before the idempotent seeds and removes every
// knowledge-base/master row outside the seed set (Time Management, Peraturan
// Perusahaan, CTOD): quick chats, quick-chat tags, documents, FAQs, and
// contact categories. Order matters: documents before categories (FK
// RESTRICT); quick-chat tags are safe anytime (quick_chats.category_id is
// SET NULL).
func seedKnowledgeBaseCleanup(db *gorm.DB, log *logrus.Logger) {
	if res := db.Where("LOWER(shortcut) NOT IN ?", seedQuickChatShortcutsAll()).Delete(&entity.QuickChat{}); res.Error != nil {
		fmt.Printf("knowledge seed cleanup: quick chats: %v\n", res.Error)
	} else if res.RowsAffected > 0 {
		fmt.Printf("knowledge seed cleanup: removed %d quick chat(s) outside the seed set\n", res.RowsAffected)
	}

	if res := db.Where("name NOT IN ?", seedCategoriesAll).Delete(&entity.QuickChatCategory{}); res.Error != nil {
		fmt.Printf("knowledge seed cleanup: quick chat categories: %v\n", res.Error)
	} else if res.RowsAffected > 0 {
		fmt.Printf("knowledge seed cleanup: removed %d quick chat tag(s) outside the seed set\n", res.RowsAffected)
	}

	// Unscoped: also purge previously soft-deleted rows; document_chunks and
	// ingest_jobs follow via CASCADE.
	docChecksums, docTitles := seedDocumentPredicates()
	if res := db.Unscoped().
		Where("checksum_sha256 NOT IN ? AND title NOT IN ?", docChecksums, docTitles).
		Delete(&entity.Document{}); res.Error != nil {
		fmt.Printf("knowledge seed cleanup: documents: %v\n", res.Error)
	} else if res.RowsAffected > 0 {
		fmt.Printf("knowledge seed cleanup: removed %d document(s) outside the seed set\n", res.RowsAffected)
	}

	if res := db.Where("question NOT IN ?", seedFaqQuestionsAll()).Delete(&entity.Faq{}); res.Error != nil {
		fmt.Printf("knowledge seed cleanup: faqs: %v\n", res.Error)
	} else if res.RowsAffected > 0 {
		fmt.Printf("knowledge seed cleanup: removed %d faq(s) outside the seed set\n", res.RowsAffected)
	}

	if res := db.Where("name NOT IN ?", seedCategoriesAll).Delete(&entity.Category{}); res.Error != nil {
		fmt.Printf("knowledge seed cleanup: categories: %v\n", res.Error)
	} else if res.RowsAffected > 0 {
		fmt.Printf("knowledge seed cleanup: removed %d categor(y/ies) outside the seed set\n", res.RowsAffected)
	}
}

// seedKnowledgeDocument registers every bundled seed PDF (DROID.md seed
// kategori "Time Management", "Peraturan Perusahaan", "CTOD") as an initial
// knowledge-base document through the REAL ingest pipeline — the same path
// as an admin upload: Cloudinary upload → documents row (PERLU_DIPROSES) →
// ingest_jobs ANTRE → LPUSH queue:ingest (the embedded worker then parses,
// chunks, and embeds it). Idempotent: the checksum of the bundled bytes is
// matched first, so a re-boot never re-uploads.
//
// Best-effort by design: when Cloudinary or Redis is unavailable the seed is
// skipped with a warning (the file can still be uploaded via the admin UI);
// boot never fails because of it.
func seedKnowledgeDocument(db *gorm.DB, cfg *viper.Viper, rdb *redis.Client, log *logrus.Logger) {
	if rdb == nil {
		fmt.Println("knowledge seed skipped: redis is not configured")
		return
	}
	if cfg.GetString("cloudinary_url") == "" {
		fmt.Println("knowledge seed skipped: CLOUDINARY_URL is not configured (upload the bundled documents via the admin UI instead)")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		fmt.Printf("knowledge seed skipped: redis unreachable: %v\n", err)
		return
	}

	cloudinary, err := helper.NewCloudinaryClient(cfg.GetString("cloudinary_url"))
	if err != nil {
		fmt.Printf("knowledge seed skipped: %v\n", err)
		return
	}

	for _, seed := range seedDocumentsAll() {
		seedKnowledgeDocumentRow(db, cfg, rdb, log, ctx, cloudinary, seed)
	}
}

// seedKnowledgeDocumentRow uploads and registers ONE bundled document;
// idempotent by checksum (a re-boot never re-uploads the same bytes).
func seedKnowledgeDocumentRow(db *gorm.DB, cfg *viper.Viper, rdb *redis.Client, log *logrus.Logger, ctx context.Context, cloudinary *helper.CloudinaryClient, seed seedDocument) {
	checksum := seedChecksum(seed)

	var count int64
	if err := db.Model(&entity.Document{}).
		Where("checksum_sha256 = ?", checksum).
		Count(&count).Error; err != nil {
		fmt.Printf("knowledge seed skipped (%s): failed to query documents: %v\n", seed.title, err)
		return
	}
	if count > 0 {
		fmt.Printf("knowledge seed: bundled %q document is already registered\n", seed.title)
		return
	}

	upload, err := cloudinary.UploadDocument(ctx, seed.fileName, bytes.NewReader(seed.pdf), int64(len(seed.pdf)))
	if err != nil {
		fmt.Printf("knowledge seed skipped (%s): cloudinary upload failed: %v\n", seed.title, err)
		return
	}

	document := &entity.Document{
		Title:          seed.title,
		CategoryID:     categoryIDByName(db, seed.category),
		Version:        "v1.0",
		Description:    seed.description,
		FileName:       seed.fileName,
		S3Key:          upload.PublicID,
		FileURL:        upload.SecureURL,
		MimeType:       "application/pdf",
		SizeBytes:      int64(len(seed.pdf)),
		ChecksumSHA256: checksum,
		Status:         entity.DocumentPending,
		UploadedBy:     adminUserID(db, cfg),
	}
	if err := db.Create(document).Error; err != nil {
		fmt.Printf("knowledge seed skipped (%s): failed to save document row: %v\n", seed.title, err)
		return
	}

	if err := db.Create(&entity.IngestJob{
		DocumentID: document.ID,
		Status:     entity.IngestQueued,
	}).Error; err != nil {
		fmt.Printf("knowledge seed (%s): failed to record ingest job: %v (worker may still pick the document up)\n", seed.title, err)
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
		fmt.Printf("knowledge seed (%s): failed to enqueue ingest job: %v (use reindex on the admin document page)\n", seed.title, err)
		return
	}

	fmt.Printf("knowledge seed: bundled %q document registered (document %s, ingest queued)\n", seed.title, document.ID)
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
