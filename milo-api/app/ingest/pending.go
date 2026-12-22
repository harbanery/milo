package ingest

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/milo-chatbot/milo-api/entity"
	"github.com/milo-chatbot/milo-api/helper"
)

// pendingHardTimeout bounds one locally-processed pending item (same budget
// as a queued job).
const pendingHardTimeout = 10 * time.Minute

// PendingSweepInterval is the pending-pass cadence: the sweep runs once at
// boot, then every 10 minutes so knowledge recorded in the database while
// the queue was unavailable (Redis hiccup, shared queue drained by another
// instance) still reaches the index without manual action.
const PendingSweepInterval = 10 * time.Minute

// ProcessPending indexes work that exists in the DATABASE but may never have
// reached the Redis queue: upload jobs lost mid-flight (a crash after the
// reliable-queue pop is recovered by the reaper, but a row created while
// Redis was down never queued at all) and jobs stolen from a shared Redis by
// another milo-api instance that cannot resolve the ids. It is pure
// recovery — it never CREATES rows, it only finishes work already recorded in
// the database (DROID.md fix-list: the boot seed is taken out; this pass
// leaves existing data alone when nothing is pending). It runs at boot and
// then on every PendingSweepInterval tick via RunPendingSweep, locally:
//
//   - documents with status PERLU_DIPROSES (never attempted) → ingest
//     action. DIPROSES rows are NO LONGER picked up here: a live worker may
//     legitimately hold one mid-process, so the pending pass racing it would
//     double-process the document — the stale-job reaper (reaper.go) now
//     fails genuinely stuck DIPROSES rows with a clear reason instead. GAGAL
//     is intentionally skipped — the admin decides when to retry ("Indeks
//     Ulang") so a permanently broken file cannot spam notifications on
//     every pass.
//   - FAQs with a NULL embedding and status AKTIF or PERLU_TINJAUAN →
//     faq_embed action (NONAKTIF FAQs are never searched, so no embedding).
//
// Every item is guarded by the same per-job Redis lock as the queue loop
// (lock.go) so the two paths never process the same row at once, and shares
// the Process() path with queued jobs (status updates, notifications, worker
// counters); kb_version is bumped after each success so cached answers
// cannot outlive the new knowledge.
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
		Where("status = ?", entity.DocumentPending).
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
		job := Job{DocumentID: fmt.Sprintf("%d", doc.ID), Action: "ingest"}
		// The queue loop (or another instance) may hold this document
		// already — the lock decides who processes it, the loser skips.
		if !svc.acquireJobLock(job) {
			log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "document", "id": doc.ID, "title": doc.Title, "status": "skipped", "warning": "dokumen sedang diproses jalur lain"})).Warn("")
			continue
		}
		err := svc.processGuardedWithLease(job, pendingHardTimeout)
		svc.releaseJobLock(job)
		if err != nil {
			log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "document", "id": doc.ID, "title": doc.Title, "status": "failed", "error": err.Error(), "note": "use Indeks Ulang from the admin UI after fixing the cause"})).Warn("")
			continue
		}
		bumpKBVersion(rdb, log, sessionID, module)
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "document", "id": doc.ID, "title": doc.Title, "status": "indexed"})).Info("")
	}

	for _, faq := range faqs {
		job := Job{FaqID: fmt.Sprintf("%d", faq.ID), Action: "faq_embed"}
		if !svc.acquireJobLock(job) {
			log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "faq", "id": faq.ID, "question": faq.Question, "status": "skipped", "warning": "faq sedang diproses jalur lain"})).Warn("")
			continue
		}
		err := svc.processGuardedWithLease(job, pendingHardTimeout)
		svc.releaseJobLock(job)
		if err != nil {
			log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "faq", "id": faq.ID, "question": faq.Question, "status": "failed", "error": err.Error(), "note": "re-save the FAQ from the admin UI to retry"})).Warn("")
			continue
		}
		bumpKBVersion(rdb, log, sessionID, module)
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"step": "faq", "id": faq.ID, "question": faq.Question, "status": "embedded"})).Info("")
	}
}

// RunPendingSweep runs the pending pass once at boot, then on every
// PendingSweepInterval tick until ctx is canceled, so rows that reached the
// database while the queue was unavailable are indexed without waiting for
// the next boot.
func RunPendingSweep(ctx context.Context, svc *Service, db *gorm.DB, rdb *redis.Client, log *logrus.Logger) {
	ProcessPending(svc, db, rdb, log)
	ticker := time.NewTicker(PendingSweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ProcessPending(svc, db, rdb, log)
		}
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
