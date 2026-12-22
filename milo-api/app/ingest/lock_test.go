package ingest

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/milo-chatbot/milo-api/helper"
)

// Job locking (lock.go, ported from c-office-chatbot): the lock key carries
// the action AND the target so two different actions on one document never
// block each other, and a FAQ job never collides with a document job.
func TestIngestJobTargetAndLockKey(t *testing.T) {
	cases := []struct {
		name        string
		job         Job
		wantTarget  string
		wantLockKey string
	}{
		{
			name:        "document ingest job",
			job:         Job{DocumentID: "18", Action: "ingest"},
			wantTarget:  "18",
			wantLockKey: "chatbot:ingest:lock:ingest:18",
		},
		{
			name:        "document reindex job keeps its own lock",
			job:         Job{DocumentID: "18", Action: "reindex"},
			wantTarget:  "18",
			wantLockKey: "chatbot:ingest:lock:reindex:18",
		},
		{
			name:        "faq embed job",
			job:         Job{FaqID: "13", Action: "faq_embed"},
			wantTarget:  "faq:13",
			wantLockKey: "chatbot:ingest:lock:faq_embed:faq:13",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ingestJobTarget(tc.job); got != tc.wantTarget {
				t.Errorf("ingestJobTarget() = %q, ingin %q", got, tc.wantTarget)
			}
			if got := ingestJobLockKey(tc.job); got != tc.wantLockKey {
				t.Errorf("ingestJobLockKey() = %q, ingin %q", got, tc.wantLockKey)
			}
		})
	}
	if helper.IngestLockKeyPrefix != "chatbot:ingest:lock:" {
		t.Errorf("helper.IngestLockKeyPrefix = %q, ingin chatbot:ingest:lock:", helper.IngestLockKeyPrefix)
	}
	if helper.IngestProcessingKey != "chatbot:worker:ingest:processing" {
		t.Errorf("helper.IngestProcessingKey = %q, ingin chatbot:worker:ingest:processing", helper.IngestProcessingKey)
	}
}

// INGEST_ATTACK_QUARANTINE defaults OFF and takes the same truthy spellings
// as the source worker; anything else (including garbage) stays off.
func TestIngestAttackQuarantineEnabled(t *testing.T) {
	if ingestAttackQuarantineEnabled() {
		t.Fatal("quarantine harus default nonaktif tanpa env INGEST_ATTACK_QUARANTINE")
	}
	for _, value := range []string{"true", "TRUE", "1", "yes", "on", " On "} {
		t.Setenv("INGEST_ATTACK_QUARANTINE", value)
		if !ingestAttackQuarantineEnabled() {
			t.Errorf("INGEST_ATTACK_QUARANTINE=%q harus mengaktifkan quarantine", value)
		}
	}
	for _, value := range []string{"", "false", "0", "no", "off", "bogus"} {
		t.Setenv("INGEST_ATTACK_QUARANTINE", value)
		if ingestAttackQuarantineEnabled() {
			t.Errorf("INGEST_ATTACK_QUARANTINE=%q tidak boleh mengaktifkan quarantine", value)
		}
	}
}

// A worker without Redis (s.rdb == nil) processes jobs WITHOUT a lock — the
// degraded-but-continuing contract of acquireJobLock — and the release/ack
// paths are safe no-ops.
func TestLockPathsWithoutRedis(t *testing.T) {
	svc := &Service{}
	job := Job{DocumentID: "18", Action: "ingest"}
	if !svc.acquireJobLock(job) {
		t.Error("acquireJobLock dengan rdb nil harus true (job diproses tanpa lock)")
	}
	svc.releaseJobLock(job)                                                   // no-op, must not panic
	svc.ackProcessingEntry(context.Background(), nil, `{"document_id":"18"}`) // no-op, must not panic
}

// processGuardedWithLease must run the job through Process under the lease
// guard AND return only after the lease-refresh goroutine has stopped (the
// refreshDone wait) — an unknown action exercises the full path without
// touching db/gemini and lands in the failure counter.
func TestProcessGuardedWithLeaseRunsJob(t *testing.T) {
	log := logrus.New()
	log.SetOutput(io.Discard)
	svc := &Service{log: log, telemetry: newNodeTelemetry()}

	err := svc.processGuardedWithLease(Job{DocumentID: "18", Action: "bogus"}, 2*time.Second)
	if err == nil || !strings.Contains(err.Error(), "unknown action") {
		t.Fatalf("processGuardedWithLease harus meneruskan error Process, dapat %v", err)
	}
	processed, failed, _ := svc.Stats()
	if processed != 0 || failed != 1 {
		t.Errorf("counters = processed %d / failed %d, ingin 0/1", processed, failed)
	}
}

// The reaper ticker loop must exit promptly on ctx cancellation — the
// bootstrap shutdown path relies on it.
func TestRunStaleJobReaperStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		RunStaleJobReaper(ctx, &Service{})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunStaleJobReaper tidak berhenti setelah ctx dibatalkan")
	}
}
