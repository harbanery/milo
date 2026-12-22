package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/milo-chatbot/milo-api/entity"
	"github.com/milo-chatbot/milo-api/helper"
)

// Stale-job reaper (ported from c-office-chatbot; the target had no reaper
// at all). Two failure shapes are covered:
//
//   - a job popped from the queue whose worker crashed BEFORE finishing:
//     the payload sits in the reliable-queue processing list
//     (helper.IngestProcessingKey) with no live lock — the reaper marks the
//     document/ingest_jobs row GAGAL so the admin gets a clear retry signal
//     ("Indeks Ulang") instead of a document stuck at DIPROSES forever;
//   - an ingest_jobs row stuck at BERJALAN longer than the job budget
//     could ever explain (worker restart, hard crash mid-Persist) — same
//     outcome: the row and its document are failed with an explicit reason.
//
// The reaper never RESURRECTS work: failing a row is safe to repeat, and
// the pending sweep only picks PERLU_DIPROSES rows, so a reaper pass and a
// sweep pass can never loop a document between themselves.
const (
	// StaleIngestJobAge is how old a BERJALAN ingest_jobs row may be before
	// the reaper considers its worker gone: 45 minutes covers the 10-minute
	// hard job budget with generous slack for vision-OCR retries.
	StaleIngestJobAge = 45 * time.Minute
	// StaleIngestReapInterval is the reaper cadence.
	StaleIngestReapInterval = 5 * time.Minute
)

// RunStaleJobReaper runs the reaper on a ticker until ctx is canceled. It
// is started by config bootstrap alongside the queue loop and the pending
// sweep; each pass is self-contained (its own timeout, its own logs).
func RunStaleJobReaper(ctx context.Context, svc *Service) {
	ticker := time.NewTicker(StaleIngestReapInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			svc.reapStaleJobs()
		}
	}
}

// failAbandonedJobs inspects the reliable-queue processing list: entries
// whose job lock no longer exists are jobs whose worker died mid-process
// (the lease expired). Document jobs are failed explicitly; anything else
// (faq_embed, delete, malformed payloads) is dropped from the list — the
// pending sweep and admin re-save flows recover those through their own
// paths. A LIVE lock (err == nil && exists > 0) means the job is still
// being worked on right now and is left alone.
func (s *Service) failAbandonedJobs(ctx context.Context, module string) {
	if s.rdb == nil {
		return
	}
	entries, err := s.rdb.LRange(ctx, helper.IngestProcessingKey, 0, 99).Result()
	if err != nil {
		s.stepLog(module, "response", fiber.Map{"step": "scan processing list", "error": err.Error()}).Warn("")
		return
	}
	for _, payload := range entries {
		var job Job
		if err := json.Unmarshal([]byte(payload), &job); err != nil || (job.DocumentID == "" && job.FaqID == "") {
			if lerr := s.rdb.LRem(ctx, helper.IngestProcessingKey, 1, payload).Err(); lerr != nil {
				s.stepLog(module, "response", fiber.Map{"step": "drop invalid entry", "error": lerr.Error()}).Warn("")
			}
			continue
		}
		exists, err := s.rdb.Exists(ctx, ingestJobLockKey(job)).Result()
		if err != nil || exists > 0 {
			continue
		}
		if job.Action == "ingest" || job.Action == "reindex" {
			s.failAbandonedDocumentJob(ctx, module, job)
		} else {
			s.stepLog(module, "response", fiber.Map{"target": jobLabel(job), "action": job.Action, "status": "dropped", "reason": "job terbengkalai di processing list, pemulihan via jalur existing"}).Info("")
		}
		if lerr := s.rdb.LRem(ctx, helper.IngestProcessingKey, 1, payload).Err(); lerr != nil {
			s.stepLog(module, "response", fiber.Map{"target": jobLabel(job), "step": "drop entry", "error": lerr.Error()}).Warn("")
		}
	}
}

// failAbandonedDocumentJob fails an abandoned DOCUMENT job: the newest
// ingest_jobs row is closed as GAGAL (when still BERJALAN), and a document
// still at DIPROSES/PERLU_DIPROSES is marked GAGAL with a notification for
// the admin — anything else (already AKTIF/NONAKTIF/GAGAL) keeps its status,
// because another path finished the document in the meantime.
func (s *Service) failAbandonedDocumentJob(ctx context.Context, module string, job Job) {
	// Target ids are int64 (DROID.md fix-list db campion: id bigint), so
	// ParseInt — the source repo's uint64 form does not apply here.
	id, parseErr := strconv.ParseInt(job.DocumentID, 10, 64)
	if parseErr != nil {
		return
	}
	reason := "worker berhenti saat memproses job (dipaksa gagal oleh reaper)"
	var jobRow entity.IngestJob
	if err := s.db.WithContext(ctx).Where("document_id = ? AND deleted_at IS NULL", id).
		Order("created_at DESC").First(&jobRow).Error; err == nil && jobRow.Status == entity.IngestRunning {
		jobRow.Status = entity.IngestFailed
		jobRow.ErrorMessage = reason
		now := time.Now()
		jobRow.FinishedAt = &now
		if err := s.db.WithContext(ctx).Save(&jobRow).Error; err != nil {
			s.stepLog(module, "response", fiber.Map{"document_id": id, "step": "set job GAGAL", "error": err.Error()}).Warn("")
		}
	}
	var doc entity.Document
	if err := s.db.WithContext(ctx).First(&doc, "id = ? AND deleted_at IS NULL", id).Error; err != nil {
		return
	}
	if doc.Status != entity.DocumentProcessing && doc.Status != entity.DocumentPending {
		s.stepLog(module, "response", fiber.Map{"document_id": id, "action": job.Action, "status": "dropped", "note": "dokumen tidak berstatus DIPROSES/PERLU_DIPROSES, status tidak diubah"}).Info("")
		return
	}
	if err := s.updateStatus(ctx, id, entity.DocumentFailed); err != nil {
		s.stepLog(module, "response", fiber.Map{"document_id": id, "step": "set status GAGAL", "error": err.Error()}).Warn("")
		return
	}
	s.notifyIndex(ctx, &doc, false, errors.New(reason))
	s.stepLog(module, "response", fiber.Map{"target": jobLabel(job), "action": job.Action, "status": "GAGAL", "reason": reason}).Info("")
}

// reapStaleJobs runs one reaper pass: first the abandoned processing-list
// entries, then ingest_jobs rows stuck at BERJALAN past StaleIngestJobAge.
// Each pass is bounded by its own 30s timeout so a slow database can never
// stall the ticker permanently.
func (s *Service) reapStaleJobs() {
	module := "INGEST REAPER"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	s.failAbandonedJobs(ctx, module)

	var jobs []entity.IngestJob
	cutoff := time.Now().Add(-StaleIngestJobAge)
	if err := s.db.WithContext(ctx).
		Where("status = ? AND deleted_at IS NULL", entity.IngestRunning).
		Where("started_at IS NOT NULL AND started_at < ?", cutoff).
		Order("id").
		Limit(50).
		Find(&jobs).Error; err != nil {
		s.stepLog(module, "response", fiber.Map{"step": "load stale jobs", "error": err.Error()}).Warn("")
		return
	}
	if len(jobs) == 0 {
		return
	}
	s.stepLog(module, "request", fiber.Map{"step": "reap stale jobs", "jobs": len(jobs), "older_than_minutes": int(StaleIngestJobAge.Minutes())}).Info("")
	for _, job := range jobs {
		s.reapStaleJob(ctx, module, job)
	}
}

// reapStaleJob fails ONE stale ingest_jobs row and, when its document is
// still sitting at DIPROSES/PERLU_DIPROSES, the document row too (plus the
// admin notification). The conditional UPDATE re-checks BERJALAN so a pass
// racing a live worker that just finished cannot overwrite SELESAI.
func (s *Service) reapStaleJob(ctx context.Context, module string, job entity.IngestJob) {
	reason := "worker berhenti tanpa menyelesaikan job (dipaksa gagal oleh reaper)"
	if err := s.db.WithContext(ctx).Model(&entity.IngestJob{}).
		Where("id = ? AND status = ? AND deleted_at IS NULL", job.ID, entity.IngestRunning).
		Updates(map[string]any{
			"status":        entity.IngestFailed,
			"error_message": reason,
			"finished_at":   time.Now(),
		}).Error; err != nil {
		s.stepLog(module, "response", fiber.Map{"step": "reap job", "job_id": job.ID, "document_id": job.DocumentID, "error": err.Error()}).Warn("")
		return
	}
	s.stepLog(module, "response", fiber.Map{"step": "reap job", "job_id": job.ID, "document_id": job.DocumentID, "status": "GAGAL", "reason": reason}).Info("")

	var doc entity.Document
	if err := s.db.WithContext(ctx).First(&doc, "id = ? AND deleted_at IS NULL", job.DocumentID).Error; err != nil {
		return
	}
	if doc.Status != entity.DocumentProcessing && doc.Status != entity.DocumentPending {
		return
	}
	if err := s.updateStatus(ctx, doc.ID, entity.DocumentFailed); err != nil {
		s.stepLog(module, "response", fiber.Map{"document_id": doc.ID, "step": "set status GAGAL", "error": err.Error()}).Warn("")
		return
	}
	s.notifyIndex(ctx, &doc, false, errors.New(reason))
}
