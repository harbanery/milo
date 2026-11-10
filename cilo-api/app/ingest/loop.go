package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
)

const (
	// queueKey is the Redis list document uploads are LPUSHed to; consumed
	// via BRPOP by the embedded worker loop.
	queueKey = "queue:ingest"
	// brpopTimeout keeps the loop responsive to context cancellation.
	brpopTimeout = 5 * time.Second
	// jobHardTimeout bounds a single job (download + parse + embed + persist).
	jobHardTimeout = 10 * time.Minute
)

// RunLoop consumes queue:ingest with BRPOP (5s timeout) and processes jobs
// sequentially inside the cilo-api process (merged cilo-worker, DROID.md).
// It returns when ctx is canceled; the current job always runs to completion
// first, so callers can wait for a clean stop.
func RunLoop(ctx context.Context, rdb *redis.Client, svc *Service, log *logrus.Logger) {
	log.Infof("ingest worker loop started (queue %s)", queueKey)
	defer log.Info("ingest worker loop stopped")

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
				log.Errorf("brpop %s: %v", queueKey, err)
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
			log.Errorf("discarding malformed job %q: %v", result[1], err)
			svc.RecordFailure()
			continue
		}
		if job.DocumentID == "" {
			log.Errorf("discarding job without document_id: %q", result[1])
			svc.RecordFailure()
			continue
		}

		log.Infof("ingest job start: document=%s action=%s", job.DocumentID, job.Action)
		// The job runs with its own timeout so a shutdown signal never aborts
		// an in-flight job (graceful shutdown waits for it to finish).
		jobCtx, cancel := context.WithTimeout(context.Background(), jobHardTimeout)
		svc.Process(jobCtx, job)
		cancel()
		log.Infof("ingest job end: document=%s action=%s", job.DocumentID, job.Action)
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
