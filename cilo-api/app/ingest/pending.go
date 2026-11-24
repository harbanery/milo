package ingest

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

// pendingHardTimeout bounds one locally-processed pending item (same budget
// as a queued job).
const pendingHardTimeout = 10 * time.Minute

// ProcessPending indexes work that exists in the DATABASE but may never have
// reached the Redis queue: upload jobs lost mid-flight (BRPOP is destructive
// — a crash after pop drops the job forever) and jobs stolen from a shared
// Redis by another cilo-api instance that cannot resolve the ids. It is pure
// recovery — it never CREATES rows, it only finishes work already recorded in
// the database (DROID.md fix-list: the boot seed is taken out; this pass
// leaves existing data alone when nothing is pending). It runs ONCE at boot,
// locally, right after the worker loop starts:
//
//   - documents with status PERLU_DIPROSES (never attempted) or DIPROSES
//     (stuck mid-crash) → ingest action. GAGAL is intentionally skipped — the
//     admin decides when to retry ("Indeks Ulang") so a permanently broken
//     file cannot spam notifications on every boot.
//   - FAQs with a NULL embedding and status AKTIF or PERLU_TINJAUAN →
//     faq_embed action (NONAKTIF FAQs are never searched, so no embedding).
//
// Every item shares the Process() path with queued jobs (status updates,
// notifications, worker counters), and kb_version is bumped after each
// success so cached answers cannot outlive the new knowledge.
func ProcessPending(svc *Service, db *gorm.DB, rdb *redis.Client, log *logrus.Logger) {
	// DROID.md fix-list (logger logrus #3): chat log format — module
	// "INGEST PENDING", request when the pass starts, response per outcome.
	sessionID := helper.GenerateSessionID()
	module := "INGEST PENDING"
	defer func() {
		if recovered := recover(); recovered != nil {
			log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "pending pass", "error": fmt.Sprint(recovered), "status": "panicked"})).Error("")
		}
	}()

	var documents []entity.Document
	if err := db.Unscoped().
		Where("status IN ?", []string{entity.DocumentPending, entity.DocumentProcessing}).
		Where("deleted_at IS NULL").
		Order("id").
		Find(&documents).Error; err != nil {
		// Degraded-but-continuing: the pass keeps going with the FAQs.
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "load documents", "error": err.Error()})).Warn("")
	}

	var faqs []entity.Faq
	if err := db.
		Where("embedding IS NULL AND status IN ?", []string{entity.FaqActive, entity.FaqNeedsReview}).
		Order("id").
		Find(&faqs).Error; err != nil {
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "load faqs", "error": err.Error()})).Warn("")
	}

	if len(documents) == 0 && len(faqs) == 0 {
		return
	}
	log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{"step": "pending pass", "documents": len(documents), "faqs": len(faqs)})).Info("")

	for _, doc := range documents {
		ctx, cancel := context.WithTimeout(context.Background(), pendingHardTimeout)
		job := Job{DocumentID: fmt.Sprintf("%d", doc.ID), Action: "ingest"}
		err := svc.Process(ctx, job)
		cancel()
		if err != nil {
			log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "document", "id": doc.ID, "title": doc.Title, "status": "failed", "error": err.Error(), "note": "use Indeks Ulang from the admin UI after fixing the cause"})).Warn("")
			continue
		}
		bumpKBVersion(rdb, log, sessionID, module)
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "document", "id": doc.ID, "title": doc.Title, "status": "indexed"})).Info("")
	}

	for _, faq := range faqs {
		ctx, cancel := context.WithTimeout(context.Background(), pendingHardTimeout)
		job := Job{FaqID: fmt.Sprintf("%d", faq.ID), Action: "faq_embed"}
		err := svc.Process(ctx, job)
		cancel()
		if err != nil {
			log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "faq", "id": faq.ID, "question": faq.Question, "status": "failed", "error": err.Error(), "note": "re-save the FAQ from the admin UI to retry"})).Warn("")
			continue
		}
		bumpKBVersion(rdb, log, sessionID, module)
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "faq", "id": faq.ID, "question": faq.Question, "status": "embedded"})).Info("")
	}
}

// bumpKBVersion raises the knowledge-base version so cached answers built
// against the old knowledge are dropped (same contract as the queue loop).
func bumpKBVersion(rdb *redis.Client, log *logrus.Logger, sessionID string, module string) {
	if rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	version, err := helper.BumpKBVersion(ctx, rdb)
	if err != nil {
		// Degraded-but-continuing: answers stay cached until TTL.
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "kb_version bump", "error": err.Error(), "note": "answers stay cached until TTL"})).Warn("")
		return
	}
	log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "kb_version bump", "kb_version": version, "note": "cached answers dropped"})).Info("")
}
