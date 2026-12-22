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

	"github.com/milo-chatbot/milo-api/helper"
)

const (
	// queueKey is the Redis list document uploads are LPUSHed to; consumed
	// via BRPOPLPUSH into the processing list (helper.IngestProcessingKey)
	// by the embedded worker loop.
	queueKey = "chatbot:worker:ingest"
	// brpopTimeout keeps the loop responsive to context cancellation.
	brpopTimeout = 5 * time.Second
	// jobHardTimeout bounds a single job (download + parse + embed + persist).
	jobHardTimeout = 10 * time.Minute
	// heartbeatKey/heartbeatTTL publish worker liveness to Redis for the
	// admin dashboard (chatbot:worker:heartbeat); 15s > 2x brpopTimeout.
	heartbeatKey = "chatbot:worker:heartbeat"
	heartbeatTTL = 15 * time.Second
)

// RunLoop consumes chatbot:worker:ingest with BRPOPLPUSH (5s timeout) into
// the processing list (helper.IngestProcessingKey) and processes jobs
// sequentially inside the milo-api process (merged milo-worker, DROID.md).
// The processing list makes the pop RELIABLE: a crash mid-job leaves the
// payload recoverable for the stale-job reaper instead of destroyed the way
// a bare BRPOP destroys it; every exit path (success, failure, skip) acks
// the entry with LREM. A per-job Redis lock (lock.go) additionally keeps
// the pending sweep — or another milo-api instance sharing the Redis — from
// processing the same job at the same time.
// It returns when ctx is canceled; the current job always runs to completion
// first, so callers can wait for a clean stop.
func RunLoop(ctx context.Context, rdb *redis.Client, svc *Service, log *logrus.Logger) {
	// DROID.md fix-list (logger logrus #3): worker logs follow the chat
	// format too — module "INGEST WORKER", one session id per job, "request"
	// when a job starts, "response" when it ends (Info success / Warn
	// degraded-but-continuing / Error failed).
	loopSession := helper.GenerateSessionID()
	log.WithFields(helper.LogFields(loopSession, "INGEST WORKER", "request", fiber.Map{"step": "loop", "queue": queueKey})).Info("")
	defer log.WithFields(helper.LogFields(loopSession, "INGEST WORKER", "response", fiber.Map{"step": "loop", "status": "stopped"})).Info("")

	// Telemetry publisher (docs/backend_worker_telemetry_spec.md §3.1): a
	// 5s ticker refreshes BOTH the legacy heartbeat key and the per-instance
	// chatbot:worker:node:{instance_id} payload (TTL 15s) from its own
	// goroutine, so a heavy job (Vision OCR, 10-minute PDF) can no longer
	// expire the beacon and read as "worker mati" while it is working.
	go svc.telemetry.RunPublisher(ctx, rdb, log)

	// Embedding readiness (ported from c-office-chatbot): pin the current
	// model/dimension signature in Redis (a change bumps kb_version and
	// warns that the vectors must be rebuilt) and compare the stored
	// vectors' dimension against the configured one before any job runs.
	verifyEmbeddingReadiness(ctx, svc, log)

	for {
		if ctx.Err() != nil {
			return
		}

		// Atomic pop+park: the payload moves queue → processing list in one
		// Redis round trip, so a crash between pop and process cannot lose it.
		payload, err := rdb.BRPopLPush(ctx, queueKey, helper.IngestProcessingKey, brpopTimeout).Result()
		if err != nil {
			switch {
			case errors.Is(err, redis.Nil):
				continue // timeout, no job — loop to re-check ctx
			case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
				return
			default:
				// Failed-and-stopped-for-now: the loop backs off and retries,
				// so Warn would understate it — Error with a retry note.
				log.WithFields(helper.LogFields(loopSession, "INGEST WORKER", "response", fiber.Map{"step": "brpoplpush " + queueKey, "error": err.Error(), "note": "retrying in 2s"})).Error("")
				if !sleepCtx(ctx, 2*time.Second) {
					return
				}
				continue
			}
		}

		var job Job
		if err := json.Unmarshal([]byte(payload), &job); err != nil {
			log.WithFields(helper.LogFields(helper.GenerateSessionID(), "INGEST WORKER", "response", fiber.Map{"step": "parse job", "payload": payload, "error": err.Error(), "result": "discarded"})).Error("")
			svc.RecordFailure()
			svc.ackProcessingEntry(ctx, rdb, payload)
			continue
		}
		// Document jobs carry document_id; FAQ embedding jobs (pushed by the
		// fullstack milo-portal) carry faq_id instead.
		if job.DocumentID == "" && job.FaqID == "" {
			log.WithFields(helper.LogFields(helper.GenerateSessionID(), "INGEST WORKER", "response", fiber.Map{"step": "parse job", "payload": payload, "error": "job without document_id/faq_id", "result": "discarded"})).Error("")
			svc.RecordFailure()
			svc.ackProcessingEntry(ctx, rdb, payload)
			continue
		}

		jobName := job.DocumentID
		if jobName == "" {
			jobName = "faq:" + job.FaqID
		}
		jobSession := helper.GenerateSessionID()
		jobModule := "INGEST WORKER - PROCESS JOB"
		log.WithFields(helper.LogFields(jobSession, jobModule, "request", fiber.Map{"target": jobName, "action": job.Action})).Info("")
		// The pending sweep (or another instance on the same Redis) may be
		// holding this job already: the lock decides who processes it, and
		// the loser skips — the entry is acked so the reaper does not later
		// misread it as abandoned work.
		if !svc.acquireJobLock(job) {
			log.WithFields(helper.LogFields(jobSession, jobModule, "response", fiber.Map{"target": jobName, "action": job.Action, "status": "skipped", "warning": "job sedang diproses jalur lain"})).Warn("")
			svc.ackProcessingEntry(ctx, rdb, payload)
			continue
		}
		// The job runs under its own lease-guarded timeout so a shutdown
		// signal never aborts an in-flight job (graceful shutdown waits for
		// it to finish) while the lock lease keeps getting renewed for
		// long-running vision work.
		jobErr := svc.processGuardedWithLease(job, jobHardTimeout)
		svc.releaseJobLock(job)
		svc.ackProcessingEntry(ctx, rdb, payload)
		if jobErr != nil {
			log.WithFields(helper.LogFields(jobSession, jobModule, "response", fiber.Map{"target": jobName, "action": job.Action, "status": "failed", "error": jobErr.Error()})).Error("")
		} else {
			log.WithFields(helper.LogFields(jobSession, jobModule, "response", fiber.Map{"target": jobName, "action": job.Action, "status": "success"})).Info("")
		}

		// Knowledge changed: bump kb_version and drop the cached answers so
		// the next question is answered from the fresh knowledge base
		// (DROID.md §2B "versi pengetahuan naik, cache lama digugurkan").
		if jobErr == nil {
			if version, err := helper.BumpKBVersion(ctx, rdb); err != nil {
				// Degraded-but-continuing: answers stay cached until TTL.
				log.WithFields(helper.LogFields(jobSession, jobModule, "response", fiber.Map{"step": "kb_version bump", "error": err.Error(), "note": "answers stay cached until TTL"})).Warn("")
			} else {
				log.WithFields(helper.LogFields(jobSession, jobModule, "response", fiber.Map{"step": "kb_version bump", "kb_version": version, "note": "cached answers dropped"})).Info("")
			}
		}
	}
}

// verifyEmbeddingReadiness runs once at loop start (ported from
// c-office-chatbot): it pins the "<model>:<dimension>" embedding signature
// in Redis — a change means every stored vector was built by a DIFFERENT
// embedding configuration, so kb_version is bumped (stale cached answers
// drop) and the operator is warned to reindex — and then cross-checks the
// dimension actually stored in the database columns. Both checks are
// degraded-but-continuing: a Redis/DB hiccup only costs the warning, never
// the worker.
func verifyEmbeddingReadiness(ctx context.Context, svc *Service, log *logrus.Logger) {
	// Adaptasi target: helper.GeminiClient di sini tidak punya Enabled()
	// seperti klien di repo sumber — kesiapan embedding dilihat dari
	// EmbeddingAPIKey (NewGeminiClient sudah menjatuhkannya ke APIKey
	// generatif bila kosong, jadi kunci ini terisi jika salah satu ada).
	if svc == nil || svc.gemini == nil || svc.gemini.EmbeddingAPIKey == "" {
		return
	}
	sessionID := helper.GenerateSessionID()
	module := "INGEST WORKER - EMBEDDING SIGNATURE"

	sigCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// helper.EmbeddingDimension is the fixed pgvector column width (768) —
	// the target has no configurable dimension, so the signature moves only
	// when the embedding model name changes.
	changed, err := helper.EnsureEmbeddingSignature(sigCtx, svc.rdb, svc.gemini.EmbeddingModel, int32(helper.EmbeddingDimension))
	if err != nil {
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"status": "warning", "error": err.Error(), "note": "answer cache stays until TTL"})).Warn("")
	} else if changed {
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{
			"status":    "warning",
			"signature": fmt.Sprintf("%s:%d", svc.gemini.EmbeddingModel, helper.EmbeddingDimension),
			"note":      "embedding model/dimension changed; reindex documents and re-embed FAQs",
		})).Warn("")
	}

	verifyEmbeddingColumnDimension(svc, log)
}

// verifyEmbeddingColumnDimension compares the dimension of the vectors
// actually stored in milo.document_chunks (falling back to milo.faqs when
// no chunk has an embedding yet) against helper.EmbeddingDimension. A
// mismatch means the columns were built with another dimension (DB restored
// from another environment, model changed without migration): the worker
// keeps running but the operator is warned — every new embedding would
// otherwise be rejected by pgvector or silently break the cosine search.
func verifyEmbeddingColumnDimension(svc *Service, log *logrus.Logger) {
	if svc == nil || svc.db == nil || svc.gemini == nil {
		return
	}
	sessionID := helper.GenerateSessionID()
	module := "INGEST WORKER - EMBEDDING COLUMN DIMENSION"

	dimension := int64(0)
	if err := svc.db.Raw(`
		SELECT vector_dims(embedding)
		FROM milo.document_chunks
		WHERE embedding IS NOT NULL AND deleted_at IS NULL
		LIMIT 1`).Scan(&dimension).Error; err != nil {
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"status": "warning", "error": err.Error(), "table": "milo.document_chunks"})).Warn("")
		return
	}
	if dimension == 0 {
		if err := svc.db.Raw(`
			SELECT vector_dims(embedding)
			FROM milo.faqs
			WHERE embedding IS NOT NULL AND deleted_at IS NULL
			LIMIT 1`).Scan(&dimension).Error; err != nil {
			log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"status": "warning", "error": err.Error(), "table": "milo.faqs"})).Warn("")
			return
		}
	}
	if dimension == 0 {
		return
	}
	if dimension != helper.EmbeddingDimension {
		log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{
			"status":               "warning",
			"db_dimension":         dimension,
			"configured_dimension": helper.EmbeddingDimension,
			"note":                 "embedding dimension mismatch between database column and configuration",
		})).Warn("")
	}
}

// sleepCtx waits for d, returning false when ctx is canceled first.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
