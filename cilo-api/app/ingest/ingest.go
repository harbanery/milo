// Package ingest implements the background ingest pipeline of the merged
// cilo-worker (DROID.md: "cilo-worker digabung ke cilo-api", SPEC section 5):
// delete → remove chunks; ingest/reindex → download → parse → chunk → embed
// → persist document_chunks + chunk_embeddings → update the document row.
// It runs inside the cilo-api process as a goroutine consuming queue:ingest.
package ingest

import (
	"context"
	"errors"
	"fmt"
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

// Document index statuses (SPEC section 2, table cilo.documents).
const (
	StatusPending    = "pending"
	StatusProcessing = "processing"
	StatusIndexed    = "indexed"
	StatusFailed     = "failed"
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
	db     *gorm.DB
	log    *logrus.Logger
	gemini *helper.GeminiClient

	processed atomic.Int64
	failed    atomic.Int64
	lastJobAt atomic.Pointer[time.Time]
}

// NewService wires the ingest pipeline.
func NewService(db *gorm.DB, log *logrus.Logger, gemini *helper.GeminiClient) *Service {
	return &Service{db: db, log: log, gemini: gemini}
}

// Process runs a single queue job. It never panics the consumer loop: every
// error is logged, counted, and reflected on the document row as
// index_status=failed.
func (s *Service) Process(ctx context.Context, job Job) {
	defer s.touch()

	switch job.Action {
	case "delete":
		if err := s.processDelete(ctx, job); err != nil {
			s.failed.Add(1)
			s.log.Errorf("job failed: document=%s action=delete: %v", job.DocumentID, err)
			return
		}
		s.processed.Add(1)
	case "ingest", "reindex":
		if err := s.processIngest(ctx, job); err != nil {
			s.failed.Add(1)
			s.log.Errorf("job failed: document=%s action=%s: %v", job.DocumentID, job.Action, err)
			return
		}
		s.processed.Add(1)
	default:
		s.failed.Add(1)
		s.log.Errorf("job failed: document=%s unknown action %q", job.DocumentID, job.Action)
	}
}

// RecordFailure counts a job that could not even be attempted (malformed
// payload popped from the queue).
func (s *Service) RecordFailure() {
	defer s.touch()
	s.failed.Add(1)
}

// Stats returns the worker counters for the /health endpoint.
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

// processDelete removes all chunks of the document; chunk_embeddings rows are
// removed by their ON DELETE CASCADE foreign keys (SPEC section 2).
func (s *Service) processDelete(ctx context.Context, job Job) error {
	id, err := uuid.Parse(job.DocumentID)
	if err != nil {
		return fmt.Errorf("invalid document_id: %w", err)
	}

	res := s.db.WithContext(ctx).Where("document_id = ?", id).Delete(&entity.DocumentChunk{})
	if res.Error != nil {
		return fmt.Errorf("delete chunks: %w", res.Error)
	}
	s.log.Infof("document=%s deleted %d chunks (embeddings removed by cascade)", id, res.RowsAffected)
	return nil
}

// processIngest loads the document, marks it processing, runs the pipeline
// and marks it indexed; on any error the document is marked failed.
func (s *Service) processIngest(ctx context.Context, job Job) error {
	id, err := uuid.Parse(job.DocumentID)
	if err != nil {
		return fmt.Errorf("invalid document_id: %w", err)
	}

	var doc entity.Document
	if err := s.db.WithContext(ctx).First(&doc, "id = ?", id).Error; err != nil {
		return fmt.Errorf("load document: %w", err)
	}

	if err := s.updateStatus(ctx, id, StatusProcessing, nil); err != nil {
		return fmt.Errorf("mark processing: %w", err)
	}

	if err := s.ingestDocument(ctx, &doc); err != nil {
		if uerr := s.updateStatus(ctx, id, StatusFailed, nil); uerr != nil {
			s.log.Errorf("document=%s could not set index_status=failed: %v", id, uerr)
		}
		s.notifyIndex(ctx, &doc, false, err)
		return err
	}
	s.notifyIndex(ctx, &doc, true, nil)
	return nil
}

// notifyIndex writes the admin notification row (cilo.notifications,
// DROID.md admin menu 5) after an ingest job finishes. Failures are only
// logged: a broken notification must never fail the ingest job itself.
func (s *Service) notifyIndex(ctx context.Context, doc *entity.Document, success bool, cause error) {
	notification := &entity.Notification{
		Type:       "index_failed",
		Title:      fmt.Sprintf("Indeks dokumen gagal: %s", doc.Title),
		EntityType: "document",
		EntityID:   &doc.ID,
	}
	if success {
		notification.Type = "index_done"
		notification.Title = fmt.Sprintf("Dokumen siap dipakai: %s", doc.Title)
		notification.Body = fmt.Sprintf("Dokumen \"%s\" selesai diindeks (%d potongan) dan siap dijawab chatbot.", doc.Title, doc.ChunkCount)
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
	// Clear previous chunks so retries/reindex are idempotent (embeddings cascade).
	if res := s.db.WithContext(ctx).Where("document_id = ?", doc.ID).Delete(&entity.DocumentChunk{}); res.Error != nil {
		return fmt.Errorf("clear old chunks: %w", res.Error)
	}

	// 1. Download the file (Cloudinary secure_url, redirects followed, max 100MB).
	data, err := helper.DownloadFile(ctx, doc.FileURL, helper.MaxDownloadBytes)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	s.log.Debugf("document=%s downloaded %s (%d bytes)", doc.ID, doc.FileName, len(data))

	// 2. Parse by file_type with mime_type fallback.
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

	// 4. Embed in batches of <=32 (768-dim float32 vectors).
	embeddings, err := s.gemini.EmbedBatch(ctx, chunks)
	if err != nil {
		return fmt.Errorf("embedding: %w", err)
	}
	if len(embeddings) != len(chunks) {
		return fmt.Errorf("embedding count mismatch: got %d want %d", len(embeddings), len(chunks))
	}

	// 5. Persist chunks + embeddings atomically (IDs generated in-app).
	now := time.Now()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		chunkRows := make([]entity.DocumentChunk, len(chunks))
		embeddingRows := make([]entity.ChunkEmbedding, len(chunks))
		for i, content := range chunks {
			chunkID := uuid.New()
			chunkRows[i] = entity.DocumentChunk{
				ID:         chunkID,
				DocumentID: doc.ID,
				ChunkIndex: i,
				Content:    content,
				TokenCount: estimateTokens(content),
			}
			embeddingRows[i] = entity.ChunkEmbedding{
				ID:         uuid.New(),
				ChunkID:    chunkID,
				DocumentID: doc.ID,
				Embedding:  pgvector.NewVector(embeddings[i]),
			}
		}
		if err := tx.CreateInBatches(chunkRows, 200).Error; err != nil {
			return fmt.Errorf("insert document_chunks: %w", err)
		}
		if err := tx.CreateInBatches(embeddingRows, 200).Error; err != nil {
			return fmt.Errorf("insert chunk_embeddings: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("persist chunks: %w", err)
	}

	// 6. Mark the document indexed.
	if err := s.updateStatus(ctx, doc.ID, StatusIndexed, map[string]any{
		"chunk_count": len(chunks),
		"indexed_at":  now,
	}); err != nil {
		return fmt.Errorf("mark indexed: %w", err)
	}

	s.log.Infof("document=%s indexed successfully (%d chunks)", doc.ID, len(chunks))
	return nil
}

// parseDocument picks a parser from file_type (extension) with mime_type
// fallback (SPEC section 5). Legacy .doc is not parseable → failed with log.
func (s *Service) parseDocument(doc *entity.Document, data []byte) (string, error) {
	kind := fileKind(doc.FileType, doc.MimeType)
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
		return "", errors.New("document has no file_type/mime_type to pick a parser")
	default:
		return "", fmt.Errorf("unsupported file type %q", kind)
	}
}

// fileKind normalizes the extension, falling back to the mime type.
func fileKind(fileType, mimeType string) string {
	ext := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(fileType, ".")))
	if ext != "" {
		return ext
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

func (s *Service) updateStatus(ctx context.Context, id uuid.UUID, status string, extra map[string]any) error {
	updates := map[string]any{"index_status": status}
	for k, v := range extra {
		updates[k] = v
	}
	return s.db.WithContext(ctx).Model(&entity.Document{}).Where("id = ?", id).Updates(updates).Error
}

// estimateTokens approximates the token count (~4 chars per token).
func estimateTokens(s string) int {
	n := (utf8.RuneCountInString(s) + 3) / 4
	if n < 1 {
		n = 1
	}
	return n
}
