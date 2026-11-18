// Command ragdiag is a one-off RAG retrieval diagnostic (DROID.md fix-list:
// dokumen AKTIF tapi tidak ditemukan). Run with `go run ./tools/ragdiag`
// and optional probe questions as arguments. It reports the settings row,
// per-document chunk health, embedding sanity (cross-text cosine) and the
// real top-k search results for each probe question.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cilo-chatbot/cilo-api/app/ingest"
	"github.com/cilo-chatbot/cilo-api/helper"
	"github.com/pgvector/pgvector-go"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openDB() *gorm.DB {
	raw := os.Getenv("DATABASE_URL")
	if raw == "" {
		fmt.Println("DATABASE_URL is not set")
		os.Exit(1)
	}
	dsn, _, err := helper.NormalizeDSN(raw)
	if err != nil {
		fmt.Printf("normalize dsn: %v\n", err)
		os.Exit(1)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		fmt.Printf("CONNECT_ERROR: %v\n", err)
		os.Exit(1)
	}
	return db
}

type docRow struct {
	ID          string `gorm:"column:id"`
	Title       string `gorm:"column:title"`
	Status      string `gorm:"column:status"`
	FileName    string `gorm:"column:file_name"`
	Deleted     bool   `gorm:"column:deleted"`
	Chunks      int64  `gorm:"column:chunks"`
	NullEmb     int64  `gorm:"column:null_emb"`
	MinLen      int64  `gorm:"column:min_len"`
	AvgLen      int64  `gorm:"column:avg_len"`
	MaxLen      int64  `gorm:"column:max_len"`
	ShortChunks int64  `gorm:"column:short_chunks"`
	Sample      string `gorm:"column:sample"`
}

func main() {
	if err := helper.LoadDotEnv(); err != nil {
		fmt.Printf("warning: .env: %v\n", err)
	}
	db := openDB()

	// 1. settings
	var threshold, timeoutSeconds, pageSize int
	db.Raw("SELECT threshold, timeout_seconds, page_size FROM cilo.system_settings WHERE id = 1").
		Row().Scan(&threshold, &timeoutSeconds, &pageSize)
	fmt.Printf("SETTINGS: threshold=%d timeout=%ds page_size=%d\n", threshold, timeoutSeconds, pageSize)

	// 1b. latest ingest job errors (reindex triage)
	var jobs []struct {
		DocumentID string `gorm:"column:document_id"`
		Status     string `gorm:"column:status"`
		Error      string `gorm:"column:error_message"`
	}
	if err := db.Raw(`
		SELECT document_id::text, status, COALESCE(LEFT(error_message, 160), '') AS error_message
		FROM cilo.ingest_jobs ORDER BY created_at DESC LIMIT 10`).Scan(&jobs).Error; err == nil {
		fmt.Println("LAST_INGEST_JOBS:")
		for _, j := range jobs {
			// document_id is a BIGINT string now (the old [:8] uuid slice
			// panicked on short ids) — print it whole.
			fmt.Printf("  [%s] doc=%s err=%.140s\n", j.Status, j.DocumentID, j.Error)
		}
	}

	// 1c. queue depth + fresh failure notifications (detect a competing
	// worker consumer on the shared Redis, e.g. the Dokploy deployment).
	if url := os.Getenv("REDIS_URL"); url != "" {
		opt, _ := redis.ParseURL(url)
		rdb := redis.NewClient(opt)
		if llen, err := rdb.LLen(context.Background(), "chatbot:worker:ingest").Result(); err == nil {
			fmt.Printf("QUEUE_INGEST_LEN: %d\n", llen)
		}
		rdb.Close()
	}
	var notes []struct {
		Type      string `gorm:"column:type"`
		Title     string `gorm:"column:title"`
		CreatedAt string `gorm:"column:created_at"`
	}
	if err := db.Raw(`
		SELECT type, title, to_char(created_at, 'HH24:MI:SS') AS created_at
		FROM cilo.notifications ORDER BY created_at DESC LIMIT 8`).Scan(&notes).Error; err == nil {
		fmt.Println("LAST_NOTIFICATIONS:")
		for _, n := range notes {
			fmt.Printf("  %s [%s] %.70s\n", n.CreatedAt, n.Type, n.Title)
		}
	}

	// 2. documents + chunk health
	var docs []docRow
	if err := db.Raw(`
		SELECT d.id::text, d.title, d.status, d.file_name,
		       (d.deleted_at IS NOT NULL) AS deleted,
		       COALESCE(c.chunks, 0) AS chunks,
		       COALESCE(c.null_emb, 0) AS null_emb,
		       COALESCE(c.min_len, 0) AS min_len,
		       COALESCE(c.avg_len, 0) AS avg_len,
		       COALESCE(c.max_len, 0) AS max_len,
		       COALESCE(c.short_chunks, 0) AS short_chunks,
		       COALESCE(LEFT(c.sample, 90), '') AS sample
		FROM cilo.documents d
		LEFT JOIN (
			SELECT document_id,
			       COUNT(*) AS chunks,
			       COUNT(*) FILTER (WHERE embedding IS NULL) AS null_emb,
			       MIN(char_length(content)) AS min_len,
			       AVG(char_length(content))::int AS avg_len,
			       MAX(char_length(content)) AS max_len,
			       COUNT(*) FILTER (WHERE char_length(content) < 50) AS short_chunks,
			       (ARRAY_AGG(content ORDER BY chunk_index))[1] AS sample
			FROM cilo.document_chunks GROUP BY document_id
		) c ON c.document_id = d.id
		ORDER BY d.status, d.created_at DESC`).Scan(&docs).Error; err != nil {
		fmt.Printf("DOC_QUERY_ERROR: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("DOCUMENTS (%d):\n", len(docs))
	for _, d := range docs {
		fmt.Printf("  [%s] %s | file=%s | chunks=%d (null_emb=%d, short=%d, len %d/%d/%d) | deleted=%v\n",
			d.Status, d.Title, d.FileName, d.Chunks, d.NullEmb, d.ShortChunks, d.MinLen, d.AvgLen, d.MaxLen, d.Deleted)
		fmt.Printf("      sample: %.80s\n", d.Sample)
	}

	// 3. embedding sanity: cosine between two chunks of two different ACTIVE
	// documents (very different texts should NOT be ~1.0), and vector dims.
	var cosDiff, dimA, dimB float64
	var idA, idB string
	err := db.Raw(`
		SELECT a.cid::text, b.cid::text,
		       1 - (a.emb <=> b.emb) AS cos,
		       vector_dims(a.emb), vector_dims(b.emb)
		FROM (SELECT c.id AS cid, c.embedding AS emb FROM cilo.document_chunks c
		      JOIN cilo.documents d ON d.id = c.document_id
		      WHERE d.status = 'AKTIF' AND d.deleted_at IS NULL AND c.embedding IS NOT NULL
		      ORDER BY c.chunk_index LIMIT 1) a,
		     (SELECT c.id AS cid, c.embedding AS emb FROM cilo.document_chunks c
		      JOIN cilo.documents d ON d.id = c.document_id
		      WHERE d.status = 'AKTIF' AND d.deleted_at IS NULL AND c.embedding IS NOT NULL
		      ORDER BY c.id DESC LIMIT 1) b
		WHERE a.cid <> b.cid`).Row().Scan(&idA, &idB, &cosDiff, &dimA, &dimB)
	if err != nil {
		fmt.Printf("EMB_SANITY_ERROR: %v\n", err)
	} else {
		fmt.Printf("EMB_SANITY: chunk %s vs %s (dokumen AKTIF berbeda): cosine=%.4f dims=%.0f/%.0f\n",
			idA, idB, cosDiff, dimA, dimB)
		if cosDiff > 0.999 {
			fmt.Println("  !! embedding identik untuk teks berbeda -> vektor rusak (proxy/model salah), perlu indeks ulang")
		}
	}

	// 3b. zero-norm check (all-zero vectors score NaN/1.0 against everything)
	var zeroNorm int64
	db.Raw(`SELECT COUNT(*) FROM cilo.document_chunks WHERE embedding IS NOT NULL AND norm(embedding) = 0`).Scan(&zeroNorm)
	fmt.Printf("ZERO_NORM_CHUNKS: %d\n", zeroNorm)

	// 4. FAQ health
	var faqTotal, faqNull int64
	db.Raw("SELECT COUNT(*), COUNT(*) FILTER (WHERE embedding IS NULL) FROM cilo.faqs").Row().Scan(&faqTotal, &faqNull)
	fmt.Printf("FAQS: total=%d null_emb=%d\n", faqTotal, faqNull)

	// 5a. -reindex-local: run the ingest pipeline DIRECTLY against every
	// non-deleted document (no Redis queue) — used when another consumer
	// (e.g. an older Dokploy deployment sharing this Redis/DB) keeps winning
	// the queue race and failing jobs with the old batch-embed code.
	if len(os.Args) > 1 && os.Args[1] == "-reindex-local" {
		minioSSL := strings.EqualFold(strings.TrimSpace(os.Getenv("MINIO_SSL")), "true")
		storage, err := helper.NewStorage(
			os.Getenv("CLOUDINARY_URL"),
			os.Getenv("MINIO_ENDPOINT"),
			os.Getenv("MINIO_ACCESS_KEY"),
			os.Getenv("MINIO_SECRET_KEY"),
			os.Getenv("MINIO_BUCKET"),
			minioSSL,
			os.Getenv("MINIO_REGION"),
		)
		if err != nil {
			fmt.Printf("STORAGE_ERROR: %v\n", err)
			os.Exit(1)
		}
		gemini := helper.NewGeminiClient(
			os.Getenv("GEMINI_API_KEY"),
			os.Getenv("GEMINI_EMBEDDING_API_KEY"),
			os.Getenv("GEMINI_MODEL"),
			os.Getenv("GEMINI_EMBEDDING_MODEL"),
			os.Getenv("GEMINI_BASE_URL"),
		)
		ropt, _ := redis.ParseURL(os.Getenv("REDIS_URL"))
		rdb := redis.NewClient(ropt)
		defer rdb.Close()
		log := logrus.New()
		log.SetLevel(logrus.InfoLevel)
		svc := ingest.NewService(db, log, gemini, storage, rdb, !strings.EqualFold(strings.TrimSpace(os.Getenv("INGEST_VISION_FALLBACK")), "false"))

		var ids []string
		if err := db.Raw(`SELECT id::text FROM cilo.documents WHERE deleted_at IS NULL ORDER BY created_at`).Scan(&ids).Error; err != nil {
			fmt.Printf("REINDEX_LIST_ERROR: %v\n", err)
			os.Exit(1)
		}
		ok := 0
		for _, id := range ids {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			err := svc.Process(ctx, ingest.Job{DocumentID: id, Action: "reindex"})
			cancel()
			if err != nil {
				fmt.Printf("REINDEX_LOCAL_FAIL %s: %v\n", id, err)
				continue
			}
			ok++
			fmt.Printf("REINDEX_LOCAL_OK %s\n", id)
		}
		fmt.Printf("REINDEX_LOCAL: %d/%d dokumen diindeks ulang langsung\n", ok, len(ids))
		return
	}

	// 5b. -reindex: enqueue reindex jobs for every non-deleted document
	// (picked up by the running cilo-api worker) and exit.
	if len(os.Args) > 1 && os.Args[1] == "-reindex" {
		var ids []string
		if err := db.Raw(`
			SELECT id::text FROM cilo.documents
			WHERE deleted_at IS NULL
			ORDER BY created_at`).Scan(&ids).Error; err != nil {
			fmt.Printf("REINDEX_LIST_ERROR: %v\n", err)
			os.Exit(1)
		}
		opt, _ := redis.ParseURL(os.Getenv("REDIS_URL"))
		rdb := redis.NewClient(opt)
		defer rdb.Close()
		for _, id := range ids {
			payload, _ := json.Marshal(map[string]string{"document_id": id, "action": "reindex"})
			if err := rdb.LPush(context.Background(), "chatbot:worker:ingest", payload).Err(); err != nil {
				fmt.Printf("REINDEX_ENQUEUE_ERROR %s: %v\n", id, err)
				os.Exit(1)
			}
			fmt.Printf("REINDEX_ENQUEUED: %s\n", id)
		}
		fmt.Printf("REINDEX: %d job masuk antrean chatbot:worker:ingest (jalankan cilo-api agar worker memproses)\n", len(ids))
		return
	}

	// 6. live probe searches
	questions := os.Args[1:]
	if len(questions) == 0 {
		fmt.Println("PROBE: (tidak ada pertanyaan probe — berikan sebagai argumen)")
		return
	}
	client := helper.NewGeminiClient(
		os.Getenv("GEMINI_API_KEY"),
		os.Getenv("GEMINI_EMBEDDING_API_KEY"),
		os.Getenv("GEMINI_MODEL"),
		os.Getenv("GEMINI_EMBEDDING_MODEL"),
		os.Getenv("GEMINI_BASE_URL"),
	)
	for _, q := range questions {
		fmt.Printf("\nPROBE: %q\n", q)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		vec, err := client.EmbedQuery(ctx, q)
		cancel()
		if err != nil {
			fmt.Printf("  EMBED_ERROR: %v\n", err)
			continue
		}
		type hit struct {
			Title string  `gorm:"column:title"`
			Idx   int     `gorm:"column:chunk_index"`
			Score float64 `gorm:"column:score"`
			Head  string  `gorm:"column:head"`
		}
		var hits []hit
		if err := db.Raw(`
			SELECT d.title, c.chunk_index,
			       (1 - (c.embedding <=> ?)) * 100 AS score,
			       LEFT(c.content, 70) AS head
			FROM cilo.document_chunks c
			JOIN cilo.documents d ON d.id = c.document_id
			WHERE d.status = 'AKTIF' AND d.deleted_at IS NULL AND c.embedding IS NOT NULL
			ORDER BY c.embedding <=> ?
			LIMIT 6`, pgvector.NewVector(vec), pgvector.NewVector(vec)).Scan(&hits).Error; err != nil {
			fmt.Printf("  SEARCH_ERROR: %v\n", err)
			continue
		}
		for i, h := range hits {
			fmt.Printf("  #%d score=%.1f [%s#%d] %.60s\n", i+1, h.Score, h.Title, h.Idx, h.Head)
		}
	}
}
