// Package ingest implements the background ingest pipeline of the merged
// cilo-worker (DROID.md: "cilo-worker digabung ke cilo-api"): delete → remove
// chunks; ingest/reindex → download → parse → chunk → embed → persist into
// document_chunks (embedding folded in, DROID.md) → update the document row.
// It runs inside the cilo-api process as a goroutine consuming queue:ingest.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

// Job is the payload cilo-api pushes to the Redis list `queue:ingest`:
// {"document_id":"<uuid>","action":"ingest"|"reindex"|"delete"}.
type Job struct {
	DocumentID string `json:"document_id"`
	Action     string `json:"action"`
}

// Service processes ingest jobs sequentially and tracks counters served by
// the GET /v1/admin/worker endpoint.
type Service struct {
	db         *gorm.DB
	log        *logrus.Logger
	gemini     *helper.GeminiClient
	cloudinary *helper.CloudinaryClient

	processed atomic.Int64
	failed    atomic.Int64
	lastJobAt atomic.Pointer[time.Time]
}

// NewService wires the ingest pipeline.
func NewService(db *gorm.DB, log *logrus.Logger, gemini *helper.GeminiClient, cloudinary *helper.CloudinaryClient) *Service {
	return &Service{db: db, log: log, gemini: gemini, cloudinary: cloudinary}
}

// Process runs a single queue job. It never panics the consumer loop: every
// error is logged, counted, and reflected on the document row as status=GAGAL.
// It returns nil when the job changed the knowledge base successfully (the
// consumer loop bumps kb_version on that signal, DROID.md §2B).
func (s *Service) Process(ctx context.Context, job Job) error {
	defer s.touch()

	switch job.Action {
	case "delete":
		if err := s.processDelete(ctx, job); err != nil {
			s.failed.Add(1)
			s.log.Errorf("job failed: document=%s action=delete: %v", job.DocumentID, err)
			return err
		}
		s.processed.Add(1)
	case "ingest", "reindex":
		if err := s.processIngest(ctx, job); err != nil {
			s.failed.Add(1)
			s.log.Errorf("job failed: document=%s action=%s: %v", job.DocumentID, job.Action, err)
			return err
		}
		s.processed.Add(1)
	default:
		s.failed.Add(1)
		err := fmt.Errorf("unknown action %q", job.Action)
		s.log.Errorf("job failed: document=%s %v", job.DocumentID, err)
		return err
	}
	return nil
}

// RecordFailure counts a job that could not even be attempted (malformed
// payload popped from the queue).
func (s *Service) RecordFailure() {
	defer s.touch()
	s.failed.Add(1)
}

// Stats returns the worker counters for the status endpoint.
func (s *Service) Stats() (processed int64, failed int64, lastJobAt *time.Time) {
	if t := s.lastJobAt.Load(); t != nil {
		tt := *t
		lastJobAt = &tt
	}
	return s.processed.Load(), s.failed.Load(), lastJobAt
}

func (s *Service) touch() {
	now := time.Now().UTC()
	s.lastJobAt.Store(&now)
}

// processDelete removes all chunks of the document (embeddings live on the
// chunk rows and go with them).
func (s *Service) processDelete(ctx context.Context, job Job) error {
	id, err := uuid.Parse(job.DocumentID)
	if err != nil {
		return fmt.Errorf("invalid document_id: %w", err)
	}

	res := s.db.WithContext(ctx).Where("document_id = ?", id).Delete(&entity.DocumentChunk{})
	if res.Error != nil {
		return fmt.Errorf("delete chunks: %w", res.Error)
	}
	s.log.Infof("document=%s deleted %d chunks", id, res.RowsAffected)
	return nil
}

// processIngest loads the document, marks it DIPROSES, runs the pipeline and
// marks it AKTIF; on any error the document is marked GAGAL.
func (s *Service) processIngest(ctx context.Context, job Job) error {
	id, err := uuid.Parse(job.DocumentID)
	if err != nil {
		return fmt.Errorf("invalid document_id: %w", err)
	}

	var doc entity.Document
	if err := s.db.WithContext(ctx).First(&doc, "id = ?", id).Error; err != nil {
		return fmt.Errorf("load document: %w", err)
	}

	startedAt := time.Now()
	if err := s.updateJobStatus(ctx, id, entity.IngestRunning, startedAt, nil, ""); err != nil {
		s.log.Warnf("document=%s could not mark ingest_jobs running: %v", id, err)
	}
	if err := s.updateStatus(ctx, id, entity.DocumentProcessing); err != nil {
		return fmt.Errorf("mark processing: %w", err)
	}

	if err := s.ingestDocument(ctx, &doc); err != nil {
		if uerr := s.updateStatus(ctx, id, entity.DocumentFailed); uerr != nil {
			s.log.Errorf("document=%s could not set status=GAGAL: %v", id, uerr)
		}
		s.updateJobStatus(ctx, id, entity.IngestFailed, startedAt, nil, err.Error())
		s.notifyIndex(ctx, &doc, false, err)
		return err
	}
	s.updateJobStatus(ctx, id, entity.IngestCompleted, startedAt, nil, "")
	s.notifyIndex(ctx, &doc, true, nil)
	return nil
}

// notifyIndex writes the admin notification row (cilo.notifications, DROID.md
// admin menu 5) after an ingest job finishes. Failures are only logged: a
// broken notification must never fail the ingest job itself.
func (s *Service) notifyIndex(ctx context.Context, doc *entity.Document, success bool, cause error) {
	notification := &entity.Notification{
		Type:       entity.NotificationIndexFailed,
		Title:      fmt.Sprintf("Indeks dokumen gagal: %s", doc.Title),
		EntityType: "document",
		EntityID:   &doc.ID,
	}
	if success {
		notification.Type = entity.NotificationIndexDone
		notification.Title = fmt.Sprintf("Dokumen siap dipakai: %s", doc.Title)
		notification.Body = fmt.Sprintf("Dokumen \"%s\" selesai diindeks dan siap dijawab chatbot.", doc.Title)
	} else {
		detail := "kesalahan tidak diketahui"
		if cause != nil {
			detail = cause.Error()
		}
		notification.Body = fmt.Sprintf("Dokumen \"%s\" gagal diindeks: %s. Buka Knowledge Base lalu tekan Indeks Ulang setelah penyebab diperbaiki.", doc.Title, detail)
	}

	if err := s.db.WithContext(ctx).Create(notification).Error; err != nil {
		s.log.Warnf("document=%s could not write %s notification: %v", doc.ID, notification.Type, err)
	}
}

// ingestDocument runs the happy path of the pipeline (SPEC section 5).
func (s *Service) ingestDocument(ctx context.Context, doc *entity.Document) error {
	// Clear previous chunks so retries/reindex are idempotent.
	if res := s.db.WithContext(ctx).Where("document_id = ?", doc.ID).Delete(&entity.DocumentChunk{}); res.Error != nil {
		return fmt.Errorf("clear old chunks: %w", res.Error)
	}

	// 1. Download the file (Cloudinary secure_url, redirects followed, max
	// 100MB), falling back to signed delivery URLs on 401/403.
	data, err := s.downloadDocument(ctx, doc)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	s.log.Debugf("document=%s downloaded %s (%d bytes)", doc.ID, doc.FileName, len(data))

	// 2. Parse by file name extension with mime_type fallback.
	text, err := s.parseDocument(doc, data)
	if err != nil {
		return err
	}
	s.log.Debugf("document=%s extracted %d chars of text", doc.ID, len(text))

	// 3. Chunk (~1200 chars, 150 overlap).
	chunks := helper.ChunkText(text)
	if len(chunks) == 0 {
		return errors.New("chunking produced no chunks")
	}
	s.log.Infof("document=%s parsed %d chars into %d chunks", doc.ID, len(text), len(chunks))

	// 4. Embed in batches of <=32 (768-dim float32 vectors, LLM-2).
	embeddings, err := s.gemini.EmbedBatch(ctx, chunks)
	if err != nil {
		return fmt.Errorf("embedding: %w", err)
	}
	if len(embeddings) != len(chunks) {
		return fmt.Errorf("embedding count mismatch: got %d want %d", len(embeddings), len(chunks))
	}

	// 5. Persist chunks with their embeddings (DROID.md: embedding column on
	// document_chunks).
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		rows := make([]entity.DocumentChunk, len(chunks))
		for i, content := range chunks {
			rows[i] = entity.DocumentChunk{
				ID:         uuid.New(),
				DocumentID: doc.ID,
				ChunkIndex: i,
				Content:    content,
				TokenCount: estimateTokens(content),
				Embedding:  pgvector.NewVector(embeddings[i]),
			}
		}
		return tx.CreateInBatches(rows, 200).Error
	})
	if err != nil {
		return fmt.Errorf("persist chunks: %w", err)
	}

	// 6. Mark the document AKTIF.
	if err := s.updateStatus(ctx, doc.ID, entity.DocumentActive); err != nil {
		return fmt.Errorf("mark active: %w", err)
	}

	s.log.Infof("document=%s indexed successfully (%d chunks)", doc.ID, len(chunks))
	return nil
}

// downloadDocument fetches the document bytes from Cloudinary. The stored
// secure_url is tried first; when the delivery is refused with 401/403
// (accounts requiring signed delivery URLs, or authenticated assets — the
// "unexpected status 401 Unauthorized" ingest failure), the download is
// retried with signed delivery URLs built from the SDK credentials, first
// assuming a public (upload) asset, then an authenticated one.
func (s *Service) downloadDocument(ctx context.Context, doc *entity.Document) ([]byte, error) {
	data, err := helper.DownloadFile(ctx, doc.FileURL, helper.MaxDownloadBytes)
	if err == nil {
		return data, nil
	}

	var status *helper.StatusError
	if s.cloudinary == nil || doc.S3Key == "" ||
		!errors.As(err, &status) ||
		(status.Code != http.StatusUnauthorized && status.Code != http.StatusForbidden) {
		return nil, err
	}

	// Mirror the storage convention of resource_type "auto" uploads: pdf is
	// stored as an image asset (public id without extension), everything
	// else as a raw asset (public id already carries the extension).
	resourceType := "raw"
	publicID := doc.S3Key
	if kind := fileKind(doc.FileName, doc.MimeType); kind == "pdf" {
		resourceType = "image"
		if ext := strings.ToLower(filepath.Ext(doc.FileName)); ext != "" {
			publicID += ext
		}
	}

	for _, deliveryType := range []string{"upload", "authenticated"} {
		signed, signErr := s.cloudinary.SignedDeliveryURL(publicID, resourceType, deliveryType)
		if signErr != nil {
			s.log.Warnf("document=%s signed url (%s/%s) failed: %v", doc.ID, resourceType, deliveryType, signErr)
			continue
		}
		data, err = helper.DownloadFile(ctx, signed, helper.MaxDownloadBytes)
		if err == nil {
			s.log.Infof("document=%s downloaded via signed %s/%s url", doc.ID, resourceType, deliveryType)
			return data, nil
		}
		s.log.Warnf("document=%s signed %s/%s download failed: %v", doc.ID, resourceType, deliveryType, err)
	}
	return nil, err
}

// parseDocument picks a parser from the file extension with mime_type
// fallback (SPEC section 5). Legacy .doc is not parseable → failed with log.
func (s *Service) parseDocument(doc *entity.Document, data []byte) (string, error) {
	kind := fileKind(doc.FileName, doc.MimeType)
	switch kind {
	case "pdf":
		return helper.ParsePDF(data)
	case "docx":
		return helper.ParseDOCX(data)
	case "xlsx", "xls":
		return helper.ParseXLSX(data)
	case "txt":
		return helper.ParseTXT(data)
	case "doc":
		return "", errors.New("legacy .doc is not supported; convert the file to .docx or .pdf and upload again")
	case "":
		return "", errors.New("document has no file extension/mime_type to pick a parser")
	default:
		return "", fmt.Errorf("unsupported file type %q", kind)
	}
}

// fileKind normalizes the file extension, falling back to the mime type.
func fileKind(fileName, mimeType string) string {
	if idx := strings.LastIndex(fileName, "."); idx >= 0 && idx < len(fileName)-1 {
		ext := strings.ToLower(strings.TrimSpace(fileName[idx+1:]))
		if ext != "" {
			return ext
		}
	}
	return mimeToKind(mimeType)
}

func mimeToKind(mimeType string) string {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "application/pdf":
		return "pdf"
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return "docx"
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":
		return "xlsx"
	case "application/vnd.ms-excel":
		return "xls"
	case "application/vnd.msword":
		return "doc"
	case "text/plain":
		return "txt"
	default:
		return strings.ToLower(strings.TrimSpace(mimeType))
	}
}

func (s *Service) updateStatus(ctx context.Context, id uuid.UUID, status string) error {
	return s.db.WithContext(ctx).Model(&entity.Document{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "updated_at": time.Now()}).Error
}

// updateJobStatus reflects the run on the newest ingest_jobs row for the
// document (DROID.md ingest_jobs history).
func (s *Service) updateJobStatus(ctx context.Context, documentID uuid.UUID, status string, startedAt time.Time, attempt *int16, errorMessage string) error {
	var job entity.IngestJob
	err := s.db.WithContext(ctx).
		Where("document_id = ?", documentID).
		Order("created_at DESC").
		First(&job).Error
	if err != nil {
		// No job row recorded (e.g. direct reindex call): create one.
		job = entity.IngestJob{DocumentID: documentID}
	}

	job.Status = status
	job.ErrorMessage = errorMessage
	if job.Attempt < 1 {
		job.Attempt = 1
	}
	if job.StartedAt == nil {
		job.StartedAt = &startedAt
	}
	if status == entity.IngestCompleted || status == entity.IngestFailed {
		now := time.Now()
		job.FinishedAt = &now
	}
	if job.ID == uuid.Nil {
		return s.db.WithContext(ctx).Create(&job).Error
	}
	return s.db.WithContext(ctx).Save(&job).Error
}

// estimateTokens approximates the token count (~4 chars per token).
func estimateTokens(s string) int {
	n := (utf8.RuneCountInString(s) + 3) / 4
	if n < 1 {
		n = 1
	}
	return n
}
