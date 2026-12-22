package ingest

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"

	"github.com/milo-chatbot/milo-api/helper"
)

// Job locking + processing lease (ported from c-office-chatbot, DROID.md
// fix-list "job tidak boleh diproses dua jalur sekaligus"): the queue loop
// and the pending sweep (and any other milo-api instance sharing the same
// Redis) can pick the SAME document/faq concurrently — the queue via
// BRPOPLPUSH, the sweep via the database. A Redis SETNX lock per job
// (chatbot:ingest:lock:<action>:<target>) makes exactly one path win; the
// loser skips with a warning instead of double-processing. The lock is also
// the liveness LEASE the stale-job reaper (reaper.go) checks: while it
// exists, a job stuck in the processing list is still being worked on, and
// the renewal goroutine below keeps extending it for long jobs.
const (
	// IngestLeaseTTL is the lock/lease TTL: comfortably longer than the
	// 10-minute job budget even when one renewal tick is missed, short
	// enough that a crashed worker's lock frees the job for the reaper
	// soon after the hard timeout.
	IngestLeaseTTL = 15 * time.Minute
	// IngestLeaseRefresh is the lease renewal period (PExpire back to
	// IngestLeaseTTL); one third of the TTL, so two failed ticks still
	// leave the lock alive.
	IngestLeaseRefresh = 5 * time.Minute
)

// ingestJobTarget renders the lock identity of a job: the document id, or
// "faq:<id>" for FAQ embedding jobs.
func ingestJobTarget(job Job) string {
	if job.DocumentID != "" {
		return job.DocumentID
	}
	return "faq:" + job.FaqID
}

// ingestJobLockKey builds the per-job lock key. The action is part of the
// key so an "ingest" and a "delete" for the same document never block each
// other.
func ingestJobLockKey(job Job) string {
	return helper.IngestLockKeyPrefix + job.Action + ":" + ingestJobTarget(job)
}

// acquireJobLock takes the per-job lock with SETNX. Redis being unavailable
// is DEGRADED-BUT-CONTINUING: the job is processed without a lock (Warn)
// rather than dropped — the worst case is duplicate work, not lost work. A
// nil rdb (worker without Redis) behaves the same way silently.
func (s *Service) acquireJobLock(job Job) bool {
	if s.rdb == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	locked, err := s.rdb.SetNX(ctx, ingestJobLockKey(job), s.telemetry.instanceID, IngestLeaseTTL).Result()
	if err != nil {
		s.stepLog("INGEST WORKER - JOB LOCK", "response", fiber.Map{"target": jobLabel(job), "action": job.Action, "error": err.Error(), "warning": "redis tidak dapat diakses, job diproses tanpa lock"}).Warn("")
		return true
	}
	return locked
}

// releaseJobLock drops the lock after the job finishes so the next path
// (retry, pending sweep) can take it immediately instead of waiting out the
// TTL. A failed release only logs: the TTL reaps the stale lock anyway.
func (s *Service) releaseJobLock(job Job) {
	if s.rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.rdb.Del(ctx, ingestJobLockKey(job)).Err(); err != nil {
		s.stepLog("INGEST WORKER - JOB LOCK", "response", fiber.Map{"target": jobLabel(job), "action": job.Action, "step": "release", "error": err.Error()}).Warn("")
	}
}

// ackProcessingEntry removes the job payload from the reliable-queue
// processing list (helper.IngestProcessingKey) after the queue loop is done
// with it — processed, skipped, or discarded. A failed ack only logs: the
// entry stays in the list and the stale-job reaper re-checks it.
func (s *Service) ackProcessingEntry(ctx context.Context, rdb *redis.Client, payload string) {
	if rdb == nil {
		return
	}
	if err := rdb.LRem(ctx, helper.IngestProcessingKey, 1, payload).Err(); err != nil {
		s.stepLog("INGEST WORKER", "response", fiber.Map{"step": "ack processing entry", "error": err.Error(), "warning": "entri akan diperiksa ulang oleh reaper"}).Warn("")
	}
}

// processGuardedWithLease runs one job under its hard timeout while a
// background goroutine renews the lock lease (PExpire back to
// IngestLeaseTTL every IngestLeaseRefresh). The renewal uses its own
// background context so a job that legitimately outlives ctx still holds
// the lease; the job itself runs with its own timeout context so a shutdown
// signal never aborts an in-flight job (graceful shutdown waits for it).
func (s *Service) processGuardedWithLease(job Job, timeout time.Duration) error {
	refreshCtx, stopRefresh := context.WithCancel(context.Background())
	refreshDone := make(chan struct{})
	go func() {
		defer close(refreshDone)
		ticker := time.NewTicker(IngestLeaseRefresh)
		defer ticker.Stop()
		for {
			select {
			case <-refreshCtx.Done():
				return
			case <-ticker.C:
				if s.rdb == nil {
					continue
				}
				rctx, rcancel := context.WithTimeout(context.Background(), 2*time.Second)
				if err := s.rdb.PExpire(rctx, ingestJobLockKey(job), IngestLeaseTTL).Err(); err != nil {
					s.stepLog("INGEST WORKER - JOB LOCK", "response", fiber.Map{"target": jobLabel(job), "action": job.Action, "step": "renew lease", "error": err.Error()}).Warn("")
				}
				rcancel()
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	err := s.Process(ctx, job)
	cancel()
	stopRefresh()
	<-refreshDone
	return err
}
