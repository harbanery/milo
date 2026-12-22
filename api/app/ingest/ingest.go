// Package ingest implements the background ingest pipeline of the merged
// worker (DROID.md: "worker digabung ke api"): delete â†’ remove
// chunks; ingest/reindex â†’ download â†’ parse â†’ chunk â†’ embed â†’ persist into
// document_chunks (embedding folded in, DROID.md) â†’ update the document row.
// It runs inside the api process as a goroutine consuming chatbot:worker:ingest.
package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/pgvector/pgvector-go"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/milo-chatbot/api/entity"
	"github.com/milo-chatbot/api/helper"
)

// stepLog emits one ingest-service step log in the standard chat format
// (DROID.md fix-list "logger logrus" #3). module names the pipeline step
// with its parent ("INGEST WORKER - ..."); action is "response" for step
// outcomes and "request" for step starts — the caller picks the level
// (Info success / Warn degraded-but-continuing / Error failed).
func (s *Service) stepLog(module, action string, content fiber.Map) *logrus.Entry {
	return s.log.WithFields(helper.LogFields(helper.GenerateSessionID(), module, action, content))
}

// Job is the payload pushed to the Redis list `chatbot:worker:ingest` (by portal,
// fullstack since DROID.md): {"document_id":"<bigint>","action":"ingest"|"reindex"|"delete"}
// for documents and {"faq_id":"<bigint>","action":"faq_embed"} for FAQ rows
// (DROID.md fix-list db campion: id bigint, bukan uuid).
type Job struct {
	DocumentID string `json:"document_id"`
	FaqID      string `json:"faq_id,omitempty"`
	Action     string `json:"action"`
}

// UnmarshalJSON tolerates document_id / faq_id arriving as EITHER a JSON
// string or a JSON number (DROID.md fix-list: "discarding malformed job
// ... cannot unmarshal number into Go struct field Job.document_id of type
// string"). The fullstack portal reads the id from a pg column whose
// bigint parser turns it into a JS number, so the queue payload became
// {"document_id":18,...} and the strict string struct made the worker throw
// every such job away. json.Number accepts both spellings, and the decimal
// string is stored so the rest of the pipeline (strconv.ParseInt on these
// fields) is unchanged.
func (j *Job) UnmarshalJSON(data []byte) error {
	var raw struct {
		DocumentID json.Number `json:"document_id"`
		FaqID      json.Number `json:"faq_id"`
		Action     string      `json:"action"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	j.DocumentID = raw.DocumentID.String()
	j.FaqID = raw.FaqID.String()
	j.Action = raw.Action
	return nil
}

// Service processes ingest jobs sequentially and tracks counters mirrored to
// Redis (chatbot:worker:*) so the fullstack portal dashboard can read them.
type Service struct {
	db      *gorm.DB
	log     *logrus.Logger
	gemini  *helper.GeminiClient
	storage *helper.Storage
	rdb     *redis.Client
	// visionFallback re-extracts scanned/image-only PDFs through Gemini
	// (LLM-1 multimodal) before chunking (DROID.md fix-list "pdf ternyata
	// bukan hanya teks tapi juga image"); INGEST_VISION_FALLBACK=false keeps
	// the old behavior of failing such documents.
	visionFallback bool

	// telemetry publishes the per-instance worker payload to Redis
	// (chatbot:worker:node:{instance_id},
	// docs/backend_worker_telemetry_spec.md) for the admin Monitoring
	// Worker table.
	telemetry *NodeTelemetry

	processed atomic.Int64
	failed    atomic.Int64
	lastJobAt atomic.Pointer[time.Time]
}

// NewService wires the ingest pipeline. storage resolves document downloads
// (DROID.md fix-list minio): minio:// rows are presigned per download, other
// rows keep the Cloudinary secure-URL + signed-fallback flow. The worker
// version for telemetry resolves automatically from build info (no env).
func NewService(db *gorm.DB, log *logrus.Logger, gemini *helper.GeminiClient, storage *helper.Storage, rdb *redis.Client, visionFallback bool) *Service {
	return &Service{
		db:             db,
		log:            log,
		gemini:         gemini,
		storage:        storage,
		rdb:            rdb,
		visionFallback: visionFallback,
		telemetry:      newNodeTelemetry(),
	}
}

// Process runs a single queue job. It never panics the consumer loop: every
// error is logged, counted, and reflected on the document row as status=GAGAL.
// It returns nil when the job changed the knowledge base successfully (the
// consumer loop bumps kb_version on that signal, DROID.md Â§2B).
func (s *Service) Process(ctx context.Context, job Job) error {
	defer s.touch()
	// Telemetry (docs/backend_worker_telemetry_spec.md §3.2): publish the
	// running job label thread-safely; it is cleared and stamped as
	// finished when Process returns, success or failure.
	s.telemetry.SetJob(jobLabel(job))
	defer s.telemetry.FinishJob()

	switch job.Action {
	case "delete":
		if err := s.processDelete(ctx, job); err != nil {
			s.recordFailure(err)
			s.stepLog("INGEST WORKER - PROCESS JOB", "response", fiber.Map{"target": job.DocumentID, "action": "delete", "status": "failed", "error": err.Error()}).Error("")
			return err
		}
		s.recordSuccess()
	case "ingest", "reindex":
		if err := s.processIngest(ctx, job); err != nil {
			s.recordFailure(err)
			s.stepLog("INGEST WORKER - PROCESS JOB", "response", fiber.Map{"target": job.DocumentID, "action": job.Action, "status": "failed", "error": err.Error()}).Error("")
			return err
		}
		s.recordSuccess()
	case "faq_embed":
		if err := s.processFaqEmbed(ctx, job); err != nil {
			s.recordFailure(err)
			s.stepLog("INGEST WORKER - PROCESS JOB", "response", fiber.Map{"target": "faq:" + job.FaqID, "action": "faq_embed", "status": "failed", "error": err.Error()}).Error("")
			return err
		}
		s.recordSuccess()
	default:
		err := fmt.Errorf("unknown action %q", job.Action)
		s.recordFailure(err)
		s.stepLog("INGEST WORKER - PROCESS JOB", "response", fiber.Map{"target": job.DocumentID, "action": job.Action, "status": "failed", "error": err.Error()}).Error("")
		return err
	}
	return nil
}

// recordFailure counts a job that could not even be attempted (malformed
// payload popped from the queue).
func (s *Service) RecordFailure() {
	s.recordFailure(nil)
}

// jobLabel renders the active_job telemetry label (spec §3.2 examples:
// "ingest #DOK-2412", "reindex #DOK-2412", "faq_embed #FAQ-15").
func jobLabel(job Job) string {
	if job.DocumentID != "" {
		return fmt.Sprintf("%s #DOK-%s", job.Action, job.DocumentID)
	}
	return fmt.Sprintf("faq_embed #FAQ-%s", job.FaqID)
}

// recordSuccess/recordFailure bump the in-memory counters and mirror them to
// Redis (chatbot:worker:processed / chatbot:worker:failed) so portal â€” which
// owns the admin UI since the fullstack split â€” can render worker stats
// without any admin endpoint on api.
func (s *Service) recordSuccess() {
	s.processed.Add(1)
	s.mirrorStats("chatbot:worker:processed")
}

func (s *Service) recordFailure(cause error) {
	s.failed.Add(1)
	s.mirrorStats("chatbot:worker:failed")
}

func (s *Service) mirrorStats(key string) {
	s.touch()
	if s.rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.rdb.Incr(ctx, key).Err(); err != nil {
		// Degraded-but-continuing: the in-memory counter already moved.
		s.stepLog("INGEST WORKER - MIRROR STATS", "response", fiber.Map{"key": key, "error": err.Error()}).Warn("")
	}
}

// processFaqEmbed embeds one FAQ via LLM-2 (DROID.md fullstack split: the
// admin app creates/updates FAQ rows and pushes this job; the worker owns
// every Gemini call). The vector uses the same shape the chat vector search
// queries produce (EmbedQuery), so matches stay consistent.
func (s *Service) processFaqEmbed(ctx context.Context, job Job) error {
	id, err := strconv.ParseInt(job.FaqID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid faq_id: %w", err)
	}

	var faq entity.Faq
	if err := s.db.WithContext(ctx).First(&faq, "id = ?", id).Error; err != nil {
		return fmt.Errorf("load faq: %w", err)
	}

	text := strings.TrimSpace(faq.Question + "\n" + faq.Answer)
	if text == "" {
		return nil // nothing to embed; semantic search just skips the row
	}

	// Attack payload gate (DROID.md fix-list terbaru: FAQ dari ingest worker
	// pun "bukan di sanitize melainkan ditolak"): an XSS/prompt-injection
	// payload in the admin-entered question/answer fails the embed job with
	// a clear reason — the FAQ never reaches the embedding model nor the
	// RAG context. Fixing it is the admin's job, not ours.
	if helper.IsAttackPayload(text) {
		return fmt.Errorf("faq rejected: XSS/model-attack payload in question/answer (kind=%s) — content is refused, not sanitized (DROID.md fix-list)", helper.AttackKind(text))
	}

	embedCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	// docs/score.md §3.1: FAQ adalah korpus TERSIMPAN — embed dengan
	// taskType RETRIEVAL_DOCUMENT (bukan EmbedQuery/RETRIEVAL_QUERY) agar
	// skor FAQ lebih tajam; seluruh embedding FAQ lama harus di-regenerate
	// (PUT ulang FAQ / job faq_embed massal) setelah perubahan ini.
	vector, err := s.gemini.EmbedDocument(embedCtx, text)
	if err != nil {
		return fmt.Errorf("embed faq: %w", err)
	}
	if len(vector) == 0 {
		return nil
	}

	now := time.Now()
	updates := map[string]any{
		"embedding":   pgvector.NewVector(vector),
		"embedded_at": now,
	}
	if err := s.db.WithContext(ctx).Model(&entity.Faq{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return fmt.Errorf("save faq embedding: %w", err)
	}
	s.stepLog("INGEST WORKER - PROCESS JOB - FAQ EMBED", "response", fiber.Map{"faq_id": id, "status": "embedded", "dims": len(vector)}).Info("")
	return nil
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
	// Mirror the timestamp to Redis too: portal reads the worker status
	// straight from Redis (chatbot:worker:last_job_at) since the fullstack
	// split removed the admin endpoints from api.
	if s.rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.rdb.Set(ctx, "chatbot:worker:last_job_at", now.Format(time.RFC3339Nano), 0).Err(); err != nil {
		// Degraded-but-continuing: the in-memory timestamp already moved.
		s.stepLog("INGEST WORKER - MIRROR STATS", "response", fiber.Map{"key": "chatbot:worker:last_job_at", "error": err.Error()}).Warn("")
	}
}

// processDelete removes all chunks of the document (embeddings live on the
// chunk rows and go with them).
func (s *Service) processDelete(ctx context.Context, job Job) error {
	id, err := strconv.ParseInt(job.DocumentID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid document_id: %w", err)
	}

	res := s.db.WithContext(ctx).Where("document_id = ?", id).Delete(&entity.DocumentChunk{})
	if res.Error != nil {
		return fmt.Errorf("delete chunks: %w", res.Error)
	}
	s.stepLog("INGEST WORKER - PROCESS JOB - DELETE", "response", fiber.Map{"document_id": id, "status": "chunks deleted", "chunks": res.RowsAffected}).Info("")
	return nil
}

// processIngest loads the document, marks it DIPROSES, runs the pipeline and
// marks it AKTIF; on any error the document is marked GAGAL.
func (s *Service) processIngest(ctx context.Context, job Job) error {
	id, err := strconv.ParseInt(job.DocumentID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid document_id: %w", err)
	}

	var doc entity.Document
	if err := s.db.WithContext(ctx).First(&doc, "id = ?", id).Error; err != nil {
		return fmt.Errorf("load document: %w", err)
	}

	startedAt := time.Now()
	if err := s.updateJobStatus(ctx, id, entity.IngestRunning, startedAt, nil, ""); err != nil {
		// Degraded-but-continuing: the ingest itself still proceeds.
		s.stepLog("INGEST WORKER - PROCESS JOB - INGEST", "response", fiber.Map{"document_id": id, "step": "mark ingest_jobs running", "error": err.Error()}).Warn("")
	}
	if err := s.updateStatus(ctx, id, entity.DocumentProcessing); err != nil {
		return fmt.Errorf("mark processing: %w", err)
	}

	if err := s.ingestDocument(ctx, &doc); err != nil {
		if uerr := s.updateStatus(ctx, id, entity.DocumentFailed); uerr != nil {
			s.stepLog("INGEST WORKER - PROCESS JOB - INGEST", "response", fiber.Map{"document_id": id, "step": "set status GAGAL", "error": uerr.Error(), "note": "ingest already failed; status could not be recorded"}).Error("")
		}
		s.updateJobStatus(ctx, id, entity.IngestFailed, startedAt, nil, err.Error())
		s.notifyIndex(ctx, &doc, false, err)
		return err
	}
	s.updateJobStatus(ctx, id, entity.IngestCompleted, startedAt, nil, "")
	s.notifyIndex(ctx, &doc, true, nil)
	return nil
}

// notifyIndex writes the admin notification row (milo.notifications, DROID.md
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
		// Degraded-but-continuing: a broken notification must not fail the
		// ingest job itself.
		s.stepLog("INGEST WORKER - PROCESS JOB - NOTIFY", "response", fiber.Map{"document_id": doc.ID, "notification_type": notification.Type, "error": err.Error()}).Warn("")
	}
}

// ingestDocument runs the happy path of the pipeline (SPEC section 5).
func (s *Service) ingestDocument(ctx context.Context, doc *entity.Document) error {
	// 1. Download the file (Cloudinary secure_url, redirects followed, max
	// 100MB), falling back to signed delivery URLs on 401/403.
	data, err := s.downloadDocument(ctx, doc)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	s.stepLog("INGEST WORKER - PROCESS JOB - INGEST", "response", fiber.Map{"document_id": doc.ID, "step": "download", "file": doc.FileName, "bytes": len(data)}).Debug("")

	// 2. Parse by file name extension with mime_type fallback.
	text, err := s.parseDocument(ctx, doc, data)
	if err != nil {
		return err
	}
	// 2a. Repair mojibake symbols (DROID.md fix-list: "symbol seperti â†’
	// diperbaiki jadi symbol"): some extractors decode UTF-8 bytes as
	// Windows-1252, turning "→" into "â†’" and "—" into "â€”". The repair
	// runs before chunking so chunks, embeddings, and cited snippets all
	// carry clean symbols.
	text = helper.RepairMojibake(text)
	// 2b. Reflow line-per-word extraction (DROID.md fix-list: dokumen aktif
	// tapi tidak ditemukan): many PDFs extract as one word per line, which
	// wrecks both the chunk embeddings and LLM-1's readability. Flowing text
	// passes through unchanged.
	text = helper.ReflowText(text)
	s.stepLog("INGEST WORKER - PROCESS JOB - INGEST", "response", fiber.Map{"document_id": doc.ID, "step": "extract", "chars": len(text)}).Debug("")

	// 2c. Attack payload gate (DROID.md fix-list terbaru: "apabila mendapat
	// baik dari dokumen & faq dari ingest worker ... yang bermaksud untuk
	// serangan xss atapun serangan yang menyebabkan masalah untuk model
	// tolong bukan di sanitize melainkan ditolak"): a document carrying an
	// XSS/prompt-injection payload is REJECTED — the job fails with a clear
	// reason instead of being cleaned and indexed. A sanitized attack would
	// still sit in the knowledge base waiting for retrieval to quote it
	// into an answer, so rejection is the only safe outcome. No chunk,
	// embedding, or status change happens for this document. The gate is
	// evidence-based (helper.ScanAttackPayload, document profile): every
	// hit carries its kind/pattern/bounded excerpt so the log explains the
	// refusal without echoing the payload; ambiguous user-profile phrases
	// alone stay below the document threshold and only Warn.
	if evidence := helper.ScanAttackPayload(text, helper.ScanProfileDocument); len(evidence) > 0 {
		patterns := strings.Join(helper.AttackEvidencePatterns(evidence), ", ")
		s.stepLog("INGEST WORKER - PROCESS JOB - SECURITY SCAN", "response", fiber.Map{
			"document_id": doc.ID,
			"step":        "attack scan",
			"status":      "rejected",
			"kind":        evidence[0].Kind,
			"patterns":    patterns,
			"hits":        len(evidence),
			"chars":       len(text),
			"excerpts":    strings.Join(helper.AttackEvidenceExcerpts(evidence, 2), " | "),
		}).Error("")
		return fmt.Errorf("document rejected: %s payload in extracted text (patterns=%s) — content is refused, not sanitized", evidence[0].Kind, patterns)
	}
	// Weak-evidence warning: phrases that would be refused in a USER
	// message (single ambiguous hit) but not in a document (threshold of
	// distinct ambiguous hits) — the document is allowed through, the log
	// records what tripped the scanner so the pattern can be reviewed.
	if weak := helper.ScanAttackPayload(text, helper.ScanProfileUser); len(weak) > 0 {
		s.stepLog("INGEST WORKER - PROCESS JOB - SECURITY SCAN", "response", fiber.Map{
			"document_id": doc.ID,
			"step":        "attack scan",
			"status":      "allowed",
			"warning":     "ambiguous phrases below document evidence threshold",
			"patterns":    strings.Join(helper.AttackEvidencePatterns(weak), ", "),
			"hits":        len(weak),
		}).Warn("")
	}

	// 3. Chunk (~600 chars per docs/my_concern.md §3.2: a chunk never
	// crosses a Pasal heading and its stored content never carries the
	// overlap fragment — that rides in EmbedPrefix for the embedding only;
	// window cuts back off to a sentence/word boundary so a chunk never
	// ends mid-word — fix-list terbaru "pastikan jawaban tidak terpotong
	// ... karena ada nomor sitasi"). DROID.md fix-list: "untuk
	// document chunking, dapatkan page number, bab, dan pasal karena untuk
	// saat ini hanya content saja yang terisi" — the meta-aware chunker
	// consumes the PDF "[page N]" markers into PageNumber (stripped from
	// content) and stamps each chunk with the RANGE of BAB/Pasal/ayat/huruf
	// its content covers (my_concern §3.1: "Pasal 7 ayat (1) dan (2)"),
	// so the citation location matches the quoted text.
	chunks := helper.ChunkTextWithMeta(text)
	if len(chunks) == 0 {
		return errors.New("chunking produced no chunks")
	}
	// 3a. Chunk quarantine (opt-in via INGEST_ATTACK_QUARANTINE, default
	// off — ported from c-office-chatbot): chunk boundaries can split a
	// payload so the DOCUMENT-level scan above missed it while a single
	// chunk still carries it. Each chunk is re-scanned with the document
	// profile: strong evidence rejects the whole document (same refusal
	// rule as the document gate); weak evidence drops just that chunk
	// (quarantined++) so the rest of the knowledge base stays usable. All
	// chunks quarantined → the document stays failed, never indexed empty.
	if ingestAttackQuarantineEnabled() {
		kept := make([]helper.ChunkMeta, 0, len(chunks))
		quarantined := 0
		for i, chunk := range chunks {
			chunkEvidence := helper.ScanAttackPayload(chunk.Content, helper.ScanProfileDocument)
			if len(chunkEvidence) == 0 {
				kept = append(kept, chunk)
				continue
			}
			if helper.HasStrongEvidence(chunkEvidence) {
				chunkPatterns := strings.Join(helper.AttackEvidencePatterns(chunkEvidence), ", ")
				s.stepLog("INGEST WORKER - PROCESS JOB - SECURITY SCAN", "response", fiber.Map{
					"document_id": doc.ID,
					"step":        "chunk quarantine",
					"status":      "rejected",
					"kind":        chunkEvidence[0].Kind,
					"chunk_index": i,
					"page":        chunk.PageNumber,
					"patterns":    chunkPatterns,
					"hits":        len(chunkEvidence),
				}).Error("")
				return fmt.Errorf("document rejected: strong %s payload in chunk %d (page %d, patterns=%s) — content is refused, not sanitized", chunkEvidence[0].Kind, i, chunk.PageNumber, chunkPatterns)
			}
			quarantined++
		}
		if len(kept) == 0 {
			return errors.New("all chunks quarantined by the security scan — document stays failed")
		}
		chunks = kept
		s.stepLog("INGEST WORKER - PROCESS JOB - SECURITY SCAN", "response", fiber.Map{
			"document_id":        doc.ID,
			"step":               "chunk quarantine",
			"status":             "partial",
			"quarantined_chunks": quarantined,
			"kept_chunks":        len(chunks),
		}).Warn("")
	}
	contents := make([]string, len(chunks))
	embedTexts := make([]string, len(chunks))
	for i, chunk := range chunks {
		contents[i] = chunk.Content
		// docs/score.md §3.7 + docs/my_concern.md §3.2 rule 5: teks yang
		// dikirim ke LLM-2 diawali judul dokumen + lokasi BAB/Pasal dan
		// menyertakan overlap context (EmbedPrefix) agar pertanyaan yang
		// menyebut nama dokumen/pasal menemukan chunk-nya — kolom content
		// (dan snippet turunannya) tetap bersih tanpa fragmen kalimat.
		embedTexts[i] = chunkEmbedText(doc.Title, chunk.Bab, chunk.Pasal, chunk.EmbedBody())
	}
	s.stepLog("INGEST WORKER - PROCESS JOB - INGEST", "response", fiber.Map{"document_id": doc.ID, "step": "chunk", "chars": len(text), "chunks": len(chunks)}).Info("")

	// 4. Embed in batches of <=32 (768-dim float32 vectors, LLM-2).
	embeddings, err := s.gemini.EmbedBatch(ctx, embedTexts)
	if err != nil {
		return fmt.Errorf("embedding: %w", err)
	}
	if len(embeddings) != len(chunks) {
		return fmt.Errorf("embedding count mismatch: got %d want %d", len(embeddings), len(chunks))
	}

	// 5. Persist chunks with their embeddings (DROID.md: embedding column on
	// document_chunks). Old chunks are replaced INSIDE the same transaction:
	// a failure above (download/parse/embed) must never leave an active
	// document chunkless (DROID.md fix-list: dokumen aktif tapi tidak
	// ditemukan) â€” the previous chunks stay searchable until the new set is
	// ready, and retries/reindex stay idempotent.
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("document_id = ?", doc.ID).Delete(&entity.DocumentChunk{}).Error; err != nil {
			return fmt.Errorf("clear old chunks: %w", err)
		}
		rows := make([]entity.DocumentChunk, len(chunks))
		for i, chunk := range chunks {
			rows[i] = entity.DocumentChunk{
				DocumentID: doc.ID,
				ChunkIndex: i,
				PageNumber: chunk.PageNumber,
				Bab:        chunk.Bab,
				Pasal:      chunk.Pasal,
				Content:    chunk.Content,
				TokenCount: estimateTokens(chunk.Content),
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

	s.stepLog("INGEST WORKER - PROCESS JOB - INGEST", "response", fiber.Map{"document_id": doc.ID, "status": "indexed", "chunks": len(chunks)}).Info("")
	return nil
}

// ingestAttackQuarantineEnabled toggles the per-chunk security quarantine in
// ingestDocument (same truthy parsing as the source worker): INGEST_ATTACK_QUARANTINE
// accepting true/1/yes/on, default false — the document-level gate stays
// always-on, quarantine is an explicit operator choice.
func ingestAttackQuarantineEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("INGEST_ATTACK_QUARANTINE"))) {
	case "true", "1", "yes", "on":
		return true
	default:
		return false
	}
}

// downloadDocument fetches the document bytes from object storage. Rows
// uploaded to MinIO (DROID.md fix-list minio) carry a durable minio://
// reference — rows written by builds that stored the BARE object key
// ("chatbot/documents/...", the worker error `unsupported protocol scheme
// ""`) are treated the same way — both are presigned with a short lease;
// Cloudinary rows first try the stored secure_url and, when delivery is
// refused with 401/403 (accounts requiring signed delivery URLs, or
// authenticated assets â€” the "unexpected status 401 Unauthorized" ingest
// failure), retry with signed delivery URLs built from the SDK credentials,
// first assuming a public (upload) asset, then an authenticated one.
func (s *Service) downloadDocument(ctx context.Context, doc *entity.Document) ([]byte, error) {
	if helper.IsMinioObjectURL(doc.FileURL) || helper.IsBareObjectKey(doc.FileURL) {
		downloadURL, err := s.storage.ResolveDocumentURL(ctx, doc.FileURL)
		if err != nil {
			return nil, err
		}
		data, err := helper.DownloadFile(ctx, downloadURL, helper.MaxDownloadBytes)
		if err != nil {
			return nil, fmt.Errorf("minio download for %s failed: %w", doc.FileURL, err)
		}
		return data, nil
	}

	data, err := helper.DownloadFile(ctx, doc.FileURL, helper.MaxDownloadBytes)
	if err == nil {
		return data, nil
	}

	var status *helper.StatusError
	var cloudinary *helper.CloudinaryClient
	if s.storage != nil {
		cloudinary = s.storage.Cloudinary
	}
	if cloudinary == nil || doc.S3Key == "" ||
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
		signed, signErr := cloudinary.SignedDeliveryURL(publicID, resourceType, deliveryType)
		if signErr != nil {
			// Degraded-but-continuing: the other delivery type is still
			// attempted below.
			s.stepLog("INGEST WORKER - PROCESS JOB - DOWNLOAD", "response", fiber.Map{"document_id": doc.ID, "step": "signed url " + resourceType + "/" + deliveryType, "error": signErr.Error()}).Warn("")
			continue
		}
		data, err = helper.DownloadFile(ctx, signed, helper.MaxDownloadBytes)
		if err == nil {
			s.stepLog("INGEST WORKER - PROCESS JOB - DOWNLOAD", "response", fiber.Map{"document_id": doc.ID, "status": "downloaded via signed url", "resource_type": resourceType, "delivery_type": deliveryType}).Info("")
			return data, nil
		}
		s.stepLog("INGEST WORKER - PROCESS JOB - DOWNLOAD", "response", fiber.Map{"document_id": doc.ID, "step": "signed " + resourceType + "/" + deliveryType + " download", "error": err.Error()}).Warn("")
	}
	return nil, err
}

// parseDocument picks a parser from the file extension with mime_type
// fallback (SPEC section 5). DROID.md fix-list terbaru ("& kembalikan word
// dan excel"): pptx/pdf/txt/docx/xlsx may enter the knowledge base — Word
// dan Excel dikembalikan; every other kind is taken out and fails with a
// clear error ("yang lain takeout atau error"), including legacy .doc
// (binary, not a zip container).
// PDFs with scanned/image pages fall back to Gemini vision extraction
// (DROID.md fix-list "contentnya bukan hanya teks tapi juga image yang
// berisikan teks"): text pages keep their local extraction, image pages are
// re-read by the model, both merge per page. Damaged-but-repairable PDFs go
// through helper.ParsePDFWithRecovery (Warn when the stored file itself was
// broken), and files too malformed for even recovery fall back to a whole-
// document vision pass (extractMalformedPDFViaVision).
func (s *Service) parseDocument(ctx context.Context, doc *entity.Document, data []byte) (string, error) {
	kind := fileKind(doc.FileName, doc.MimeType)
	switch kind {
	case "pdf":
		// DROID.md fix-list terbaru ("tolong sesuaikan api ... dengan
		// yang terbaru"): a stored PDF may be byte-level DAMAGED (truncated
		// %%EOF, broken startxref, appended garbage) yet still readable —
		// ParsePDFWithRecovery repairs candidates and reports via the bool
		// that the FILE itself is broken even though the text was salvaged
		// (Warn: the upload should be fixed). A truly malformed PDF that
		// even recovery cannot parse falls back to Gemini vision
		// (extractMalformedPDFViaVision); anything else (non-PDF junk, the
		// size gate) fails as-is.
		local, repaired, err := helper.ParsePDFWithRecovery(data)
		if repaired {
			s.stepLog("INGEST WORKER - PROCESS JOB - INGEST", "response", fiber.Map{
				"document_id": doc.ID,
				"step":        "pdf repair",
				"status":      "recovered",
			}).Warn("")
		}
		if err != nil {
			if !errors.Is(err, helper.ErrPDFMalformed) {
				return "", err
			}
			return s.extractMalformedPDFViaVision(ctx, doc, data, err)
		}
		if len(local.EmptyPages) == 0 {
			return local.Text, nil
		}
		return s.extractViaVision(ctx, doc, data, local)
	case "docx":
		// DROID.md fix-list terbaru ("kembalikan word dan excel"):
		// dokumen Word kembali didukung knowledge base.
		return helper.ParseDOCX(data)
	case "pptx":
		// DROID.md fix-list terbaru: "tolong ada upload dokumen melalui
		// pptx untuk knowledge base" — slides carry "[page N]" markers so
		// chunks keep the slide number as page_number.
		return helper.ParsePPTX(data)
	case "xlsx", "xls":
		// DROID.md fix-list terbaru ("kembalikan word dan excel"):
		// spreadsheet Excel kembali didukung knowledge base (legacy binary
		// .xls gagal dibaca excelize — status GAGAL dengan pesan jelas).
		return helper.ParseXLSX(data)
	case "txt":
		return helper.ParseTXT(data)
	case "doc":
		return "", errors.New("legacy .doc is not supported; convert the file to .docx or .pdf and upload again")
	case "":
		return "", errors.New("document has no file extension/mime_type to pick a parser")
	default:
		return "", fmt.Errorf("unsupported file type %q — allowed extensions are pptx, pdf, txt, docx, xlsx (convert the file and upload again)", kind)
	}
}

// minimalVisionText guards against a vision reply that is empty or just an
// apology ("saya tidak dapat membaca...") — such a document must still fail
// instead of being indexed with meaningless chunks.
const minimalVisionText = 40

// extractMalformedPDFViaVision is the LAST-RESORT PDF path: the bytes are a
// PDF (envelope validated) but so damaged that even byte-level recovery
// could not parse them. The whole file is handed to Gemini vision (8-minute
// budget — no per-page list, the model reads what it can) and the original
// parse error stays wrapped in every failure so the admin always sees BOTH
// the broken-file cause and the fallback outcome ("perbaiki atau unggah
// ulang PDF"). Oversized files (> helper.MaxPDFInlineBytes) and a missing
// Gemini configuration skip the fallback and fail immediately.
func (s *Service) extractMalformedPDFViaVision(ctx context.Context, doc *entity.Document, data []byte, parseErr error) (string, error) {
	if int64(len(data)) > helper.MaxPDFInlineBytes {
		err := fmt.Errorf("%w; fallback vision dilewati: ukuran %d bytes melebihi batas %d bytes — perbaiki, kompres, atau pecah PDF lalu unggah ulang", parseErr, len(data), helper.MaxPDFInlineBytes)
		s.stepLog("INGEST WORKER - PROCESS JOB - PDF FALLBACK", "response", fiber.Map{
			"document_id": doc.ID,
			"file":        doc.FileName,
			"bytes":       len(data),
			"status":      "failed",
			"error":       err.Error(),
		}).Error("")
		return "", err
	}
	// Adaptasi target: helper.GeminiClient di sini tidak punya Enabled()
	// seperti klien di repo sumber — kesiapan cek dari APIKey generatif,
	// pola yang sama dengan extractViaVision di bawah.
	if s.gemini == nil || s.gemini.APIKey == "" {
		err := fmt.Errorf("%w; fallback vision tidak tersedia: gemini belum dikonfigurasi — perbaiki atau unggah ulang PDF", parseErr)
		s.stepLog("INGEST WORKER - PROCESS JOB - PDF FALLBACK", "response", fiber.Map{
			"document_id": doc.ID,
			"status":      "failed",
			"error":       err.Error(),
		}).Error("")
		return "", err
	}

	s.stepLog("INGEST WORKER - PROCESS JOB - PDF FALLBACK", "request", fiber.Map{
		"document_id": doc.ID,
		"file":        doc.FileName,
		"bytes":       len(data),
		"reason":      "local pdf parser failed",
		"error":       parseErr.Error(),
		"fallback":    "gemini vision (whole document)",
	}).Warn("")

	visionCtx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()

	text, err := s.gemini.ExtractDocumentText(visionCtx, "application/pdf", data, nil)
	if err != nil {
		out := fmt.Errorf("%w; vision extraction failed: %v — perbaiki, kompres, atau pecah PDF lalu unggah ulang", parseErr, err)
		s.stepLog("INGEST WORKER - PROCESS JOB - PDF FALLBACK", "response", fiber.Map{
			"document_id": doc.ID,
			"status":      "failed",
			"error":       out.Error(),
		}).Error("")
		return "", out
	}
	text = strings.TrimSpace(text)
	if len(text) < minimalVisionText {
		out := fmt.Errorf("%w; vision extraction returned too little text (%d chars) — perbaiki atau unggah ulang PDF", parseErr, len(text))
		s.stepLog("INGEST WORKER - PROCESS JOB - PDF FALLBACK", "response", fiber.Map{
			"document_id": doc.ID,
			"status":      "failed",
			"error":       out.Error(),
		}).Error("")
		return "", out
	}

	s.stepLog("INGEST WORKER - PROCESS JOB - PDF FALLBACK", "response", fiber.Map{
		"document_id": doc.ID,
		"status":      "extracted",
		"chars":       len(text),
	}).Info("")
	return text, nil
}

// extractViaVision is the OCR path for scanned/image-only AND mixed PDFs:
// the file is handed to LLM-1 (Gemini multimodal) which rewrites the visible
// text of the requested pages, including the [page N] markers the chunker
// derives page metadata from. For a full scan the vision text IS the
// document; for a mixed PDF (local.Text != "") the vision pages replace only
// their empty counterparts and the local text pages are kept.
func (s *Service) extractViaVision(ctx context.Context, doc *entity.Document, data []byte, local helper.PDFParseResult) (string, error) {
	// Sync dari c-office-chatbot: inline vision dibatasi helper.MaxPDFInlineBytes —
	// file melebihi batas gagal CEPAT dengan pesan yang menyebut kompresi/pecah
	// file alih-alih mengirim blob raksasa ke Gemini dan menunggu timeout.
	if int64(len(data)) > helper.MaxPDFInlineBytes {
		err := fmt.Errorf("pdf size %d bytes exceeds vision inline limit %d bytes — perbaiki, kompres, atau pecah PDF lalu unggah ulang", len(data), helper.MaxPDFInlineBytes)
		s.stepLog("INGEST WORKER - PROCESS JOB - VISION", "response", fiber.Map{
			"document_id": doc.ID,
			"step":        "vision fallback",
			"status":      "failed",
			"bytes":       len(data),
			"error":       err.Error(),
		}).Error("")
		return "", err
	}
	if !s.visionFallback {
		return "", fmt.Errorf("pdf: %d page(s) without extractable text (scanned/image pdf; vision fallback disabled by INGEST_VISION_FALLBACK=false)", len(local.EmptyPages))
	}
	if s.gemini == nil || s.gemini.APIKey == "" {
		return "", fmt.Errorf("pdf has pages without extractable text and GEMINI_API_KEY is not configured for the vision fallback")
	}

	if local.Text == "" {
		// Degraded-but-continuing: the vision pass below recovers the text.
		s.stepLog("INGEST WORKER - PROCESS JOB - VISION", "response", fiber.Map{"document_id": doc.ID, "step": "vision fallback", "reason": "no extractable text (scanned/image pdf)", "bytes": len(data)}).Warn("")
	} else {
		s.stepLog("INGEST WORKER - PROCESS JOB - VISION", "response", fiber.Map{"document_id": doc.ID, "step": "vision fallback", "reason": "mixed pdf", "text_pages": local.TotalPages - len(local.EmptyPages), "image_pages": len(local.EmptyPages)}).Warn("")
	}

	visionCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	visionText, err := s.gemini.ExtractDocumentText(visionCtx, "application/pdf", data, local.EmptyPages)
	if err != nil {
		return "", fmt.Errorf("vision extraction failed: %w", err)
	}

	final := visionText
	if local.Text != "" {
		final = helper.MergePDFPageTexts(local.Text, visionText, local.EmptyPages)
	}

	if length := len(strings.TrimSpace(final)); length < minimalVisionText {
		return "", fmt.Errorf("vision extraction returned too little text (%d chars) — document stays failed", length)
	}
	s.stepLog("INGEST WORKER - PROCESS JOB - VISION", "response", fiber.Map{"document_id": doc.ID, "status": "extracted", "chars": len(final), "image_pages": len(local.EmptyPages)}).Info("")
	return final, nil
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
	case "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		return "pptx"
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

func (s *Service) updateStatus(ctx context.Context, id int64, status string) error {
	return s.db.WithContext(ctx).Model(&entity.Document{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "updated_at": time.Now()}).Error
}

// updateJobStatus reflects the run on the newest ingest_jobs row for the
// document (DROID.md ingest_jobs history).
func (s *Service) updateJobStatus(ctx context.Context, documentID int64, status string, startedAt time.Time, attempt *int16, errorMessage string) error {
	var job entity.IngestJob
	// Explicit soft-delete filter (docs/backend_worker_telemetry_spec.md
	// §3.4): a deleted history row is never resurrected by Save — a fresh
	// row is recorded instead.
	err := s.db.WithContext(ctx).
		Where("document_id = ?", documentID).
		Where("deleted_at IS NULL").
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
	if job.ID == 0 {
		return s.db.WithContext(ctx).Create(&job).Error
	}
	return s.db.WithContext(ctx).Save(&job).Error
}

// chunkEmbedText prefixes the embedded text with the document title and the
// chunk's BAB/Pasal location (docs/score.md §3.7). Only the text sent to
// LLM-2 carries the prefix; the stored chunk content and the citation
// snippet stay verbatim.
func chunkEmbedText(title string, bab string, pasal string, content string) string {
	var builder strings.Builder
	if t := strings.TrimSpace(title); t != "" {
		builder.WriteString(t)
	}
	if b := strings.TrimSpace(bab); b != "" {
		if builder.Len() > 0 {
			builder.WriteString(" — ")
		}
		builder.WriteString(b)
	}
	if p := strings.TrimSpace(pasal); p != "" {
		if builder.Len() > 0 {
			builder.WriteString(", ")
		}
		builder.WriteString(p)
	}
	if builder.Len() > 0 {
		builder.WriteString("\n")
	}
	builder.WriteString(content)
	return builder.String()
}

// estimateTokens approximates the token count (~4 chars per token).
func estimateTokens(s string) int {
	n := (utf8.RuneCountInString(s) + 3) / 4
	if n < 1 {
		n = 1
	}
	return n
}
