// cilo-worker is the background ingestion worker of the Cilo HR RAG chatbot
// (SPEC section 5): it consumes jobs from the Redis list `queue:ingest`,
// downloads and parses documents, chunks and embeds them via Gemini, and
// stores the results in PostgreSQL (schema cilo, pgvector).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"

	"github.com/cilo-chatbot/cilo-worker/app/ingest"
	"github.com/cilo-chatbot/cilo-worker/config"
	"github.com/cilo-chatbot/cilo-worker/helper"
)

const (
	// queueKey is the Redis list cilo-api LPUSHes jobs to; consumed via BRPOP.
	queueKey = "queue:ingest"
	// brpopTimeout keeps the loop responsive to shutdown signals.
	brpopTimeout = 5 * time.Second
	// jobHardTimeout bounds a single job (download + parse + embed + persist).
	jobHardTimeout = 10 * time.Minute
	// httpShutdownTimeout bounds graceful HTTP server shutdown.
	httpShutdownTimeout = 5 * time.Second

	serviceName    = "cilo-worker"
	serviceVersion = "1.0.0"
)

// healthResponse is the GET /health payload (SPEC section 5).
type healthResponse struct {
	Status    string  `json:"status"`
	Processed int64   `json:"processed"`
	Failed    int64   `json:"failed"`
	LastJobAt *string `json:"last_job_at"`
}

// versionResponse is the GET /version payload.
type versionResponse struct {
	Version string `json:"version"`
	Service string `json:"service"`
}

func main() {
	// Load .env for local development (no-op in Docker/Dokploy where real
	// environment variables are set and always take precedence).
	if err := helper.LoadDotEnv(); err != nil {
		fmt.Printf("warning: failed to load .env: %v\n", err)
	}

	cfg := config.NewViper()
	log := config.NewLogger(cfg)
	db := config.NewDatabase(cfg, log)
	rdb := config.NewRedis(cfg, log)

	// LLM-2 (embedding) client: the worker only embeds document chunks; the
	// generative LLM-1 lives in cilo-api.
	gemini := helper.NewGeminiClient(cfg.GeminiEmbeddingAPIKey, cfg.GeminiEmbeddingModel)
	svc := ingest.NewService(db, log, gemini)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	server := newHTTPServer(cfg.AppPort, svc)
	go func() {
		log.Infof("http server listening on :%s (GET /health, GET /version)", cfg.AppPort)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()

	log.Infof("%s %s starting (env=%s)", serviceName, serviceVersion, cfg.AppEnv)
	runLoop(ctx, rdb, svc, log)

	// Graceful shutdown: the in-flight job (if any) has finished by now.
	stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), httpShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Warnf("http server shutdown: %v", err)
	}
	if err := rdb.Close(); err != nil {
		log.Warnf("redis close: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		if err := sqlDB.Close(); err != nil {
			log.Warnf("database close: %v", err)
		}
	}
	log.Info("cilo-worker stopped")
}

// runLoop consumes queue:ingest with BRPOP (5s timeout) and processes jobs
// sequentially. It returns when ctx is canceled or the queue connection is
// unrecoverable; the current job always runs to completion first.
func runLoop(ctx context.Context, rdb *redis.Client, svc *ingest.Service, log *logrus.Logger) {
	log.Infof("worker loop started (queue %s)", queueKey)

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

		var job ingest.Job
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

		log.Infof("job start: document=%s action=%s", job.DocumentID, job.Action)
		// The job runs with its own timeout so a shutdown signal never aborts
		// an in-flight job (graceful shutdown waits for it to finish).
		jobCtx, cancel := context.WithTimeout(context.Background(), jobHardTimeout)
		svc.Process(jobCtx, job)
		cancel()
		log.Infof("job end: document=%s action=%s", job.DocumentID, job.Action)
	}
}

// newHTTPServer builds the net/http stdlib server for /health and /version.
func newHTTPServer(port string, svc *ingest.Service) *http.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		processed, failed, lastJobAt := svc.Stats()
		var last *string
		if lastJobAt != nil {
			formatted := lastJobAt.Format(time.RFC3339)
			last = &formatted
		}
		writeJSON(w, http.StatusOK, healthResponse{
			Status:    "ok",
			Processed: processed,
			Failed:    failed,
			LastJobAt: last,
		})
	})

	mux.HandleFunc("GET /version", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, versionResponse{Version: serviceVersion, Service: serviceName})
	})

	return &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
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
