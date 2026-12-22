package ingest

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"

	"github.com/milo-chatbot/api/helper"
)

// WorkerNodeTelemetry is the per-instance payload published to the Redis key
// chatbot:worker:node:{instance_id} (docs/backend_worker_telemetry_spec.md
// §2A) for the admin Monitoring Worker table (Instance/POD, Status, Job
// Aktif, CPU, Memori, Uptime, Terakhir Selesai, Versi Worker).
type WorkerNodeTelemetry struct {
	InstanceID     string  `json:"instance_id"`
	Version        string  `json:"version"`
	ActiveJob      *string `json:"active_job"`
	CPUPercent     float64 `json:"cpu_percent"`
	MemoryMB       float64 `json:"memory_mb"`
	UptimeSeconds  int64   `json:"uptime_seconds"`
	StartedAt      string  `json:"started_at"`
	LastFinishedAt *string `json:"last_finished_at"`
	HeartbeatAt    string  `json:"heartbeat_at"`
}

const (
	// telemetryKeyPrefix hosts one key per worker instance/POD, written to
	// the same Redis DB as the queue (the spec's "DB 3" maps onto the
	// configured REDIS_URL database).
	telemetryKeyPrefix = "chatbot:worker:node:"
	// telemetryInterval/telemetryTTL (spec §2A): refreshed every 5 seconds,
	// expiring ≤15 seconds after the pod dies.
	telemetryInterval = 5 * time.Second
	telemetryTTL      = 15 * time.Second
)

// NodeTelemetry collects per-instance worker metrics and publishes them to
// Redis on its own ticker. CPU and memory come from the Go stdlib (spec §3.3
// Opsi B — no external dependency): process CPU via runtime/metrics deltas of
// /cpu/classes/total:cpu-seconds, memory via runtime.ReadMemStats (Sys ≈
// bytes obtained from the OS, the Go-process RSS footprint).
type NodeTelemetry struct {
	instanceID string
	version    string
	startedAt  time.Time

	// mu guards the job bookkeeping written by the worker loop and read by
	// the publisher goroutine (spec §3.2 thread-safe active_job).
	mu             sync.RWMutex
	activeJob      *string
	lastFinishedAt *time.Time

	// CPU sampling state is only touched from the publisher goroutine.
	lastCPUSeconds float64
	lastSampleAt   time.Time
}

// newNodeTelemetry resolves the instance identity from HOSTNAME (Kubernetes
// pod name) falling back to the OS hostname (spec §2B instance_id) and the
// build version automatically (no environment variable needed — DROID.md
// fix-list terbaru: telemetry "tanpa perlu ada environment").
func newNodeTelemetry() *NodeTelemetry {
	instanceID := strings.TrimSpace(os.Getenv("HOSTNAME"))
	if instanceID == "" {
		if host, err := os.Hostname(); err == nil && host != "" {
			instanceID = host
		}
	}
	if instanceID == "" {
		instanceID = "api"
	}
	return &NodeTelemetry{
		instanceID: instanceID,
		version:    buildVersion(),
		startedAt:  time.Now().UTC(),
	}
}

// buildVersion resolves the worker version WITHOUT any environment variable:
// the VCS revision embedded by the Go toolchain at build time (present when
// building from a git checkout — go build / Dokploy git source), falling
// back to "build" (e.g. Docker builds that copy the source without .git).
// Container runs (CHATBOT_RUNTIME=image or /.dockerenv present) report the
// clean revision; a developer machine or dirty tree gets a "-local" suffix
// (sync dari c-office-chatbot worker_telemetry) so a developer machine is
// distinguishable from a deployed pod in the admin Monitoring "Versi
// Worker" column.
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return withLocalSuffix("build")
	}
	var revision string
	var modified bool
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if revision == "" {
		return withLocalSuffix("build")
	}
	if len(revision) > 7 {
		revision = revision[:7]
	}
	if modified || isLocalRuntime() {
		revision += "-local"
	}
	return revision
}

// isLocalRuntime reports whether the worker runs on a developer machine
// instead of a deployed container: the Docker image sets
// CHATBOT_RUNTIME=image and every container carries /.dockerenv, so
// anything else is a local run (sync dari c-office-chatbot).
func isLocalRuntime() bool {
	if os.Getenv("CHATBOT_RUNTIME") == "image" {
		return false
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return false
	}
	return true
}

// withLocalSuffix appends "-local" to the version on local (non-container)
// runs so telemetry rows from a developer machine are immediately
// recognizable.
func withLocalSuffix(version string) string {
	if isLocalRuntime() {
		return version + "-local"
	}
	return version
}

// SetJob stamps the label of the job the worker is about to run
// ("ingest #DOK-12", "reindex #DOK-12", "faq_embed #FAQ-3" — spec §3.2).
func (t *NodeTelemetry) SetJob(label string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.activeJob = &label
}

// FinishJob clears the active label and records the completion timestamp
// (last_finished_at, spec §2B) — called when Process returns, success or not.
func (t *NodeTelemetry) FinishJob() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.activeJob = nil
	now := time.Now().UTC()
	t.lastFinishedAt = &now
}

// snapshot renders the published payload; the CPU percentage is sampled here
// so the publisher cadence (5s) defines the measurement window.
func (t *NodeTelemetry) snapshot(now time.Time) WorkerNodeTelemetry {
	t.mu.RLock()
	activeJob := t.activeJob
	lastFinished := t.lastFinishedAt
	startedAt := t.startedAt
	t.mu.RUnlock()

	var lastFinishedAt *string
	if lastFinished != nil {
		formatted := lastFinished.Format(time.RFC3339)
		lastFinishedAt = &formatted
	}
	return WorkerNodeTelemetry{
		InstanceID:     t.instanceID,
		Version:        t.version,
		ActiveJob:      activeJob,
		CPUPercent:     t.sampleCPUPercent(now),
		MemoryMB:       processMemoryMB(),
		UptimeSeconds:  int64(now.Sub(startedAt).Seconds()),
		StartedAt:      startedAt.Format(time.RFC3339),
		LastFinishedAt: lastFinishedAt,
		HeartbeatAt:    now.Format(time.RFC3339),
	}
}

// sampleCPUPercent measures process CPU usage between two runtime/metrics
// reads, normalized by the elapsed wall time and the available cores,
// clamped to 0–100 and rounded to one decimal.
func (t *NodeTelemetry) sampleCPUPercent(now time.Time) float64 {
	samples := []metrics.Sample{{Name: "/cpu/classes/total:cpu-seconds"}}
	metrics.Read(samples)
	cpuSeconds := samples[0].Value.Float64()
	ready := !t.lastSampleAt.IsZero()
	if ready {
		if wall := now.Sub(t.lastSampleAt).Seconds(); wall > 0 {
			cores := float64(runtime.GOMAXPROCS(0))
			percent := (cpuSeconds - t.lastCPUSeconds) / (wall * cores) * 100
			t.lastCPUSeconds, t.lastSampleAt = cpuSeconds, now
			return clampRound1(percent, 0, 100)
		}
	}
	t.lastCPUSeconds, t.lastSampleAt = cpuSeconds, now
	return 0
}

// processMemoryMB reports the memory obtained from the OS by the Go runtime
// (MemStats.Sys) in megabytes, rounded to one decimal.
func processMemoryMB() float64 {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return math.Round(float64(ms.Sys)/(1024*1024)*10) / 10
}

func clampRound1(value, low, high float64) float64 {
	if value < low {
		value = low
	}
	if value > high {
		value = high
	}
	return math.Round(value*10) / 10
}

// RunPublisher refreshes the per-instance telemetry key AND the legacy
// heartbeat key every 5 seconds (TTL 15s) from its own goroutine (spec §3.1),
// so a long-running job (Vision OCR, 10-minute PDF) can never expire the
// liveness beacon and flip the dashboard to "dead while working". It returns
// when ctx is done.
func (t *NodeTelemetry) RunPublisher(ctx context.Context, rdb *redis.Client, log *logrus.Logger) {
	t.publish(ctx, rdb, log) // appear immediately, without waiting for the first tick
	ticker := time.NewTicker(telemetryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.publish(ctx, rdb, log)
		}
	}
}

func (t *NodeTelemetry) publish(ctx context.Context, rdb *redis.Client, log *logrus.Logger) {
	// DROID.md fix-list (logger logrus #3): telemetry publishes follow the
	// chat format too; they are degraded-but-continuing (the next tick
	// retries), so failures stay Debug/Warn rather than Error.
	now := time.Now().UTC()
	payload, err := json.Marshal(t.snapshot(now))
	if err != nil {
		log.WithFields(helper.LogFields(helper.GenerateSessionID(), "INGEST WORKER - TELEMETRY", "response", fiber.Map{"step": "marshal", "error": err.Error(), "note": "next tick retries"})).Debug("")
		return
	}
	pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := rdb.Set(pctx, telemetryKeyPrefix+t.instanceID, payload, telemetryTTL).Err(); err != nil {
		log.WithFields(helper.LogFields(helper.GenerateSessionID(), "INGEST WORKER - TELEMETRY", "response", fiber.Map{"step": "publish node telemetry", "instance": t.instanceID, "error": err.Error(), "note": "next tick retries"})).Debug("")
	}
	// Legacy liveness key (spec §2C backward compatibility) — same ticker.
	if err := rdb.Set(pctx, heartbeatKey, now.Format(time.RFC3339Nano), heartbeatTTL).Err(); err != nil {
		log.WithFields(helper.LogFields(helper.GenerateSessionID(), "INGEST WORKER - TELEMETRY", "response", fiber.Map{"step": "publish heartbeat", "error": err.Error(), "note": "next tick retries"})).Debug("")
	}
}
