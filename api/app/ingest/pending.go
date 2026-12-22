package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/milo-chatbot/api/entity"
	"github.com/milo-chatbot/api/helper"
)

// PendingSweepInterval is the pending-pass cadence: the sweep runs once at
// boot, then every 10 minutes so knowledge recorded in the database while
// the queue was unavailable (Redis hiccup, shared queue drained by another
// instance) still reaches the index without manual action.
const PendingSweepInterval = 10 * time.Minute

// ProcessPending recovers work that exists in the DATABASE but may never
// have reached the Redis queue: upload jobs lost mid-flight (a crash after
// the reliable-queue pop is recovered by the reaper, but a row created while
// Redis was down never queued at all) and jobs stolen from a shared Redis by
// another instance that cannot resolve the ids. It is pure recovery — it
// never CREATES rows, it only re-queues work already recorded in the
// database (DROID.md fix-list: the boot seed is taken out; this pass leaves
// existing data alone when nothing is pending). It runs at boot and then on
// every PendingSweepInterval tick via RunPendingSweep.
//
// Sync dari c-office-chatbot: the pass no longer processes rows locally —
// every pending item is ENQUEUED back onto chatbot:worker:ingest so the
// normal queue loop (with its job lock, lease, telemetry and kb_version
// bump) owns the processing. A dedup check (LPos against both the queue and
// the processing list) keeps a sweep from stacking duplicate copies of a
// job that is already waiting or in flight.
//
//   - documents with status PERLU_DIPROSES (never attempted) → ingest
//     action. DIPROSES rows are NO LONGER picked up here: a live worker may
//     legitimately hold one mid-process — the stale-job reaper (reaper.go)
//     fails genuinely stuck DIPROSES rows with a clear reason instead. GAGAL
//     is intentionally skipped — the admin decides when to retry ("Indeks
//     Ulang") so a permanently broken file cannot spam notifications on
//     every pass.
//   - FAQs with a NULL embedding and status AKTIF or PERLU_TINJAUAN →
//     faq_embed action (NONAKTIF FAQs are never searched, so no embedding).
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
		status, err := svc.enqueuePendingJob(rdb, job)
		logPendingEnqueue(log, sessionID, module, fiber.Map{"step": "document", "id": doc.ID, "title": doc.Title, "action": job.Action}, status, err)
	}

	for _, faq := range faqs {
		job := Job{FaqID: fmt.Sprintf("%d", faq.ID), Action: "faq_embed"}
		status, err := svc.enqueuePendingJob(rdb, job)
		logPendingEnqueue(log, sessionID, module, fiber.Map{"step": "faq", "id": faq.ID, "question": faq.Question, "action": job.Action}, status, err)
	}
}

// enqueuePendingJob pushes a pending row's job payload back onto the worker
// queue — unless an identical payload is already waiting there or sitting in
// the processing list (sync dari c-office-chatbot). The returned status is
// "enqueued", "skipped" (duplicate), or "failed"; the queue loop that
// eventually consumes the job owns the lock/lease/processing/kb_version
// bump, so enqueueing twice is only a wasted pop, never a double ingest.
func (s *Service) enqueuePendingJob(rdb *redis.Client, job Job) (string, error) {
	if rdb == nil {
		return "failed", errors.New("redis tidak tersedia")
	}
	payload, err := json.Marshal(job)
	if err != nil {
		return "failed", fmt.Errorf("marshal job: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, key := range []string{queueKey, helper.IngestProcessingKey} {
		_, lerr := rdb.LPos(ctx, key, string(payload), redis.LPosArgs{}).Result()
		if lerr == nil {
			return "skipped", nil
		}
		if !errors.Is(lerr, redis.Nil) {
			// Degraded-but-continuing: the dedup check is best-effort —
			// an unreachable Redis mid-check still lets the job through.
			s.stepLog("INGEST PENDING - ENQUEUE", "response", fiber.Map{"target": jobLabel(job), "action": job.Action, "step": "dedup check", "status": "warning", "warning": "cek antrean gagal, job tetap diantrekan", "error": lerr.Error()}).Warn("")
		}
	}
	if lerr := rdb.LPush(ctx, queueKey, payload).Err(); lerr != nil {
		return "failed", lerr
	}
	return "enqueued", nil
}

// logPendingEnqueue reports one pending item's enqueue outcome in the chat
// log format: success is Info, a duplicate or a failed enqueue is Warn with
// the note that the next sweep retries it.
func logPendingEnqueue(log *logrus.Logger, sessionID string, module string, fields fiber.Map, status string, err error) {
	fields["status"] = status
	if err != nil {
		fields["error"] = err.Error()
		fields["note"] = "dicoba ulang pada sweep berikutnya"
		log.WithFields(helper.LogFields(sessionID, module, "response", fields)).Warn("")
		return
	}
	if status == "skipped" {
		fields["warning"] = "job sudah menunggu di antrean worker"
		log.WithFields(helper.LogFields(sessionID, module, "response", fields)).Warn("")
		return
	}
	log.WithFields(helper.LogFields(sessionID, module, "response", fields)).Info("")
}

// RunPendingSweep runs the pending pass once at boot, then on every
// PendingSweepInterval tick until ctx is canceled, so rows that reached the
// database while the queue was unavailable are re-queued without waiting
// for the next boot.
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
