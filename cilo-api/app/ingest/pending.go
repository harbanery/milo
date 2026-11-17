package ingest

import (
	"context"
	"fmt"
	"time"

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
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Errorf("pending knowledge pass panicked: %v", recovered)
		}
	}()

	var documents []entity.Document
	if err := db.Unscoped().
		Where("status IN ?", []string{entity.DocumentPending, entity.DocumentProcessing}).
		Where("deleted_at IS NULL").
		Order("id").
		Find(&documents).Error; err != nil {
		log.Warnf("pending knowledge pass: load documents: %v", err)
	}

	var faqs []entity.Faq
	if err := db.
		Where("embedding IS NULL AND status IN ?", []string{entity.FaqActive, entity.FaqNeedsReview}).
		Order("id").
		Find(&faqs).Error; err != nil {
		log.Warnf("pending knowledge pass: load faqs: %v", err)
	}

	if len(documents) == 0 && len(faqs) == 0 {
		return
	}
	log.Infof("pending knowledge pass: %d document(s), %d faq(s)", len(documents), len(faqs))

	for _, doc := range documents {
		ctx, cancel := context.WithTimeout(context.Background(), pendingHardTimeout)
		job := Job{DocumentID: fmt.Sprintf("%d", doc.ID), Action: "ingest"}
		err := svc.Process(ctx, job)
		cancel()
		if err != nil {
			log.Warnf("pending knowledge pass: document=%d (%s) failed: %v — use Indeks Ulang from the admin UI after fixing the cause",
				doc.ID, doc.Title, err)
			continue
		}
		bumpKBVersion(rdb, log)
		log.Infof("pending knowledge pass: document=%d (%s) indexed", doc.ID, doc.Title)
	}

	for _, faq := range faqs {
		ctx, cancel := context.WithTimeout(context.Background(), pendingHardTimeout)
		job := Job{FaqID: fmt.Sprintf("%d", faq.ID), Action: "faq_embed"}
		err := svc.Process(ctx, job)
		cancel()
		if err != nil {
			log.Warnf("pending knowledge pass: faq=%d (%s) embedding failed: %v — re-save the FAQ from the admin UI to retry",
				faq.ID, faq.Question, err)
			continue
		}
		bumpKBVersion(rdb, log)
		log.Infof("pending knowledge pass: faq=%d (%s) embedded", faq.ID, faq.Question)
	}
}

// bumpKBVersion raises the knowledge-base version so cached answers built
// against the old knowledge are dropped (same contract as the queue loop).
func bumpKBVersion(rdb *redis.Client, log *logrus.Logger) {
	if rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	version, err := helper.BumpKBVersion(ctx, rdb)
	if err != nil {
		log.Warnf("pending knowledge pass: kb_version bump failed (answers stay cached until TTL): %v", err)
		return
	}
	log.Infof("kb_version bumped to %d, cached answers dropped", version)
}
