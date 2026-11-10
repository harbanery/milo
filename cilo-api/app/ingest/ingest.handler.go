package ingest

import (
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/cilo-chatbot/cilo-api/helper"
)

type IngestHandler interface {
	WorkerStatus(c *fiber.Ctx) error
}

type ingestHandler struct {
	Service *Service
}

func NewIngestHandler(service *Service) IngestHandler {
	return &ingestHandler{Service: service}
}

// WorkerStatusResponse is the GET /v1/admin/worker payload (ingest counters
// of the embedded worker, formerly the cilo-worker /health endpoint).
type WorkerStatusResponse struct {
	Processed int64      `json:"processed"`
	Failed    int64      `json:"failed"`
	LastJobAt *time.Time `json:"last_job_at"`
}

// WorkerStatus handles GET /v1/admin/worker.
func (h *ingestHandler) WorkerStatus(c *fiber.Ctx) error {
	processed, failed, lastJobAt := h.Service.Stats()
	return helper.OK(c, "ok", WorkerStatusResponse{
		Processed: processed,
		Failed:    failed,
		LastJobAt: lastJobAt,
	})
}
