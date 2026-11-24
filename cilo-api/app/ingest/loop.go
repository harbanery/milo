package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"

	"github.com/cilo-chatbot/cilo-api/helper"
)

const (
	// queueKey is the Redis list document uploads are LPUSHed to; consumed
	// via BRPOP by the embedded worker loop.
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

// RunLoop consumes chatbot:worker:ingest with BRPOP (5s timeout) and processes jobs
// sequentially inside the cilo-api process (merged cilo-worker, DROID.md).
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

	for {
		if ctx.Err() != nil {
			return
		}

		result, err := rdb.BRPop(ctx, brpopTimeout, queueKey).Result()
		if err != nil {
			switch {
			case errors.Is(err, redis.Nil):
				continue // timeout, no job — loop to re-check ctx
			case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
				return
			default:
				// Failed-and-stopped-for-now: the loop backs off and retries,
				// so Warn would understate it — Error with a retry note.
				log.WithFields(helper.LogFields(loopSession, "INGEST WORKER", "response", fiber.Map{"step": "brpop " + queueKey, "error": err.Error(), "note": "retrying in 2s"})).Error("")
				if !sleepCtx(ctx, 2*time.Second) {
					return
				}
				continue
			}
		}
		if len(result) < 2 {
			continue
		}

		var job Job
		if err := json.Unmarshal([]byte(result[1]), &job); err != nil {
			log.WithFields(helper.LogFields(helper.GenerateSessionID(), "INGEST WORKER", "response", fiber.Map{"step": "parse job", "payload": result[1], "error": err.Error(), "result": "discarded"})).Error("")
			svc.RecordFailure()
			continue
		}
		// Document jobs carry document_id; FAQ embedding jobs (pushed by the
		// fullstack cilo-admin) carry faq_id instead.
		if job.DocumentID == "" && job.FaqID == "" {
			log.WithFields(helper.LogFields(helper.GenerateSessionID(), "INGEST WORKER", "response", fiber.Map{"step": "parse job", "payload": result[1], "error": "job without document_id/faq_id", "result": "discarded"})).Error("")
			svc.RecordFailure()
			continue
		}

		jobName := job.DocumentID
		if jobName == "" {
			jobName = "faq:" + job.FaqID
		}
		jobSession := helper.GenerateSessionID()
		jobModule := "INGEST WORKER - PROCESS JOB"
		log.WithFields(helper.LogFields(jobSession, jobModule, "request", fiber.Map{"target": jobName, "action": job.Action})).Info("")
		// The job runs with its own timeout so a shutdown signal never aborts
		// an in-flight job (graceful shutdown waits for it to finish).
		jobCtx, cancel := context.WithTimeout(context.Background(), jobHardTimeout)
		jobErr := svc.Process(jobCtx, job)
		cancel()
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

// sleepCtx waits for d, returning false when ctx is canceled first.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
