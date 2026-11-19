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
	"math"
	"os"
	"regexp"
	"strconv"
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
		      WHERE d.status = 'AKTIF' AND d.deleted_at IS NULL AND c.deleted_at IS NULL AND c.embedding IS NOT NULL
		      ORDER BY c.chunk_index LIMIT 1) a,
		     (SELECT c.id AS cid, c.embedding AS emb FROM cilo.document_chunks c
		      JOIN cilo.documents d ON d.id = c.document_id
		      WHERE d.status = 'AKTIF' AND d.deleted_at IS NULL AND c.deleted_at IS NULL AND c.embedding IS NOT NULL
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

	// 5c. -golden [path]: evaluate the golden set end-to-end on retrieval
	// (docs/score.md §4.2 + §7 checklist "Ukur dulu" & "Kalibrasi threshold
	// dari golden set"): hit-rate@1, recall@4, OOT fallback rate, and a
	// suggested threshold window derived from the measured scores.
	if len(os.Args) > 1 && os.Args[1] == "-golden" {
		path := "../docs/knowledge/golden-set.md"
		if _, err := os.Stat(path); err != nil {
			path = "docs/knowledge/golden-set.md"
		}
		if len(os.Args) > 2 {
			path = os.Args[2]
		}
		runGoldenEval(db, threshold, path)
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
			WHERE d.status = 'AKTIF' AND d.deleted_at IS NULL AND c.deleted_at IS NULL AND c.embedding IS NOT NULL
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

// goldenRow is one parsed golden-set line (docs/knowledge/golden-set.md):
// "N. pertanyaan | kunci jawaban | sumber yang benar".
type goldenRow struct {
	Number          int
	Question        string
	Key             string
	Source          string
	Fragments       []string // expected document-title fragments (from `dok "..."` / `dok TM`)
	ExpectsFAQ      bool
	ExpectsFallback bool
}

// goldenLineRegex matches the numbered golden-set rows; header/blank/fenced
// lines never carry the "N. a | b | c" shape.
var goldenLineRegex = regexp.MustCompile(`^\s*(\d+)\.\s+(.+?)\s+\|\s+(.+?)\s+\|\s+(.+?)\s*$`)

// docRefRegex extracts every document reference in the loose "sumber"
// column: a quoted title `dok "Panduan CTOD..."` (group 1) or a bare token
// `dok TM` (group 2).
var docRefRegex = regexp.MustCompile(`(?i)\bdok\s+(?:"([^"]*)"|([^\s|]+))`)

// parseGoldenSet reads the golden-set markdown into rows. The `dok` column
// is loose prose, so expected sources are extracted as: every quoted
// fragment after `dok` (ellipsis "..." trimmed — the file abbreviates long
// titles), plus a bare `dok TM` token (matched against "time management"
// titles). "FALLBACK" marks out-of-topic rows; a mention of "FAQ" means an
// FAQ hit also counts as correct.
func parseGoldenSet(content string) []goldenRow {
	rows := []goldenRow{}
	for _, line := range strings.Split(content, "\n") {
		match := goldenLineRegex.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		number, _ := strconv.Atoi(match[1])
		// The OOT marker lives loose: some rows put "FALLBACK" in the key
		// column ("... | FALLBACK | —"), others in the source column
		// ("... | — | FALLBACK (data pribadi...)") — check both.
		oot := strings.Contains(strings.ToUpper(match[3]), "FALLBACK") ||
			strings.Contains(strings.ToUpper(match[4]), "FALLBACK")
		row := goldenRow{
			Number:          number,
			Question:        match[2],
			Key:             match[3],
			Source:          match[4],
			ExpectsFAQ:      strings.Contains(strings.ToUpper(match[4]), "FAQ"),
			ExpectsFallback: oot,
		}
		for _, ref := range docRefRegex.FindAllStringSubmatch(match[4], -1) {
			raw := ref[1]
			if raw == "" {
				raw = ref[2]
			}
			if fragment := normalizeTitleFragment(raw); fragment != "" {
				row.Fragments = append(row.Fragments, fragment)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// normalizeTitleFragment lowercases a golden-set title fragment and strips
// trailing ellipses ("Panduan CTOD: Laporan..." → "panduan ctod: laporan").
func normalizeTitleFragment(fragment string) string {
	fragment = strings.ToLower(strings.TrimSpace(fragment))
	for strings.HasSuffix(fragment, "...") || strings.HasSuffix(fragment, "…") {
		fragment = strings.TrimSuffix(strings.TrimSuffix(fragment, "..."), "…")
	}
	return strings.TrimSpace(fragment)
}

// titleMatchesFragments reports whether an AKTIF document title satisfies
// any expected fragment: containment either way, with short fragments (<4
// chars, e.g. "tm") mapped to their known long form first — a 2-char
// substring would match unrelated titles.
func titleMatchesFragments(title string, fragments []string) bool {
	normalized := strings.ToLower(strings.TrimSpace(title))
	for _, fragment := range fragments {
		if fragment == "" {
			continue
		}
		needle := fragment
		switch needle {
		case "tm":
			needle = "time management"
		case "pp":
			needle = "peraturan perusahaan"
		}
		if len(needle) >= 4 {
			if strings.Contains(normalized, needle) || strings.Contains(needle, normalized) {
				return true
			}
			continue
		}
		if needle == normalized || strings.Contains(normalized, needle) {
			return true
		}
	}
	return false
}

// runGoldenEval embeds every golden-set question with LLM-2, runs the same
// cosine search the live pipeline starts from (top-6 chunks AKTIF + top-3
// FAQ AKTIF/PERLU_TINJAUAN), and aggregates the docs/score.md §4.3 metrics.
// Vector-only by design: the live pipeline's hybrid boost and category
// anchor can only promote exact-term/same-category hits, so vector numbers
// are the pessimistic floor. It also derives a threshold calibration window
// (§6): the lowest top-1 score among correctly-hit in-context questions vs
// the highest top-1 score among out-of-topic questions.
func runGoldenEval(db *gorm.DB, threshold int, path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Printf("GOLDEN_READ_ERROR: %v\n", err)
		os.Exit(1)
	}
	rows := parseGoldenSet(string(raw))
	if len(rows) == 0 {
		fmt.Printf("GOLDEN_PARSE_ERROR: tidak ada baris 'N. pertanyaan | kunci | sumber' di %s\n", path)
		os.Exit(1)
	}

	// Known document titles — to warn when the golden set references
	// documents that no longer exist in the knowledge base.
	var titles []string
	if err := db.Raw(`SELECT title FROM cilo.documents WHERE deleted_at IS NULL`).Scan(&titles).Error; err != nil {
		fmt.Printf("GOLDEN_DOC_LIST_ERROR: %v\n", err)
	}
	for _, row := range rows {
		for _, fragment := range row.Fragments {
			found := false
			for _, title := range titles {
				if titleMatchesFragments(title, []string{fragment}) {
					found = true
					break
				}
			}
			if !found && !row.ExpectsFallback {
				fmt.Printf("GOLDEN_WARN: #%d merujuk dokumen %q yang tidak ada di DB — sesuaikan golden-set.md dengan KB aktif\n", row.Number, fragment)
			}
		}
	}

	client := helper.NewGeminiClient(
		os.Getenv("GEMINI_API_KEY"),
		os.Getenv("GEMINI_EMBEDDING_API_KEY"),
		os.Getenv("GEMINI_MODEL"),
		os.Getenv("GEMINI_EMBEDDING_MODEL"),
		os.Getenv("GEMINI_BASE_URL"),
	)

	type chunkHit struct {
		Title string  `gorm:"column:title"`
		Score float64 `gorm:"column:score"`
	}
	type faqHit struct {
		Question string  `gorm:"column:question"`
		Score    float64 `gorm:"column:score"`
	}

	inContext, oot := 0, 0
	hit1, recall4 := 0, 0
	fallbackOK := 0
	minCorrectTop1 := -1.0 // percent
	maxOOTTop1 := -1.0     // percent

	fmt.Printf("GOLDEN_EVAL: %d baris (threshold saat ini %d)\n", len(rows), threshold)
	for _, row := range rows {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		vec, embErr := client.EmbedQuery(ctx, row.Question)
		cancel()
		if embErr != nil {
			fmt.Printf("#%d EMBED_ERROR: %v\n", row.Number, embErr)
			continue
		}
		vector := pgvector.NewVector(vec)
		chunks := []chunkHit{}
		if err := db.Raw(`
			SELECT d.title, (1 - (c.embedding <=> ?)) * 100 AS score
			FROM cilo.document_chunks c
			JOIN cilo.documents d ON d.id = c.document_id
			WHERE d.status = 'AKTIF' AND d.deleted_at IS NULL AND c.deleted_at IS NULL AND c.embedding IS NOT NULL
			ORDER BY c.embedding <=> ?
			LIMIT 6`, vector, vector).Scan(&chunks).Error; err != nil {
			fmt.Printf("#%d SEARCH_ERROR: %v\n", row.Number, err)
			continue
		}
		faqs := []faqHit{}
		if err := db.Raw(`
			SELECT question, (1 - (embedding <=> ?)) * 100 AS score
			FROM cilo.faqs
			WHERE status IN ('AKTIF','PERLU_TINJAUAN') AND embedding IS NOT NULL
			ORDER BY embedding <=> ?
			LIMIT 3`, vector, vector).Scan(&faqs).Error; err != nil {
			fmt.Printf("#%d FAQ_SEARCH_ERROR: %v\n", row.Number, err)
		}

		top1 := -1.0
		top1Correct := false
		if len(chunks) > 0 {
			top1 = chunks[0].Score
			top1Correct = chunks[0].Score >= float64(threshold) &&
				len(row.Fragments) > 0 && titleMatchesFragments(chunks[0].Title, row.Fragments)
		}
		faqTop1 := -1.0
		if len(faqs) > 0 {
			faqTop1 = faqs[0].Score
		}
		if !top1Correct && row.ExpectsFAQ && faqTop1 >= float64(threshold) {
			top1Correct = true
			top1 = faqTop1
		}

		if row.ExpectsFallback {
			oot++
			strongest := math.Max(top1, faqTop1)
			if strongest > maxOOTTop1 {
				maxOOTTop1 = strongest
			}
			if strongest < float64(threshold) {
				fallbackOK++
				fmt.Printf("#%2d OOT ok       (top1=%.1f) %s\n", row.Number, strongest, row.Question)
			} else {
				fmt.Printf("#%2d OOT RISK    (top1=%.1f >= threshold) %s\n", row.Number, strongest, row.Question)
			}
			continue
		}

		inContext++
		if top1Correct {
			hit1++
			if minCorrectTop1 < 0 || top1 < minCorrectTop1 {
				minCorrectTop1 = top1
			}
		}
		recall := top1Correct
		for i, chunk := range chunks {
			if i >= 4 {
				break
			}
			if chunk.Score >= float64(threshold) && len(row.Fragments) > 0 &&
				titleMatchesFragments(chunk.Title, row.Fragments) {
				recall = true
				break
			}
		}
		if !recall && row.ExpectsFAQ && faqTop1 >= float64(threshold) {
			recall = true
		}
		if recall {
			recall4++
		}
		status := "MISS"
		if top1Correct {
			status = "hit@1"
		} else if recall {
			status = "recall@4"
		}
		firstTitle := "(kosong)"
		if len(chunks) > 0 {
			firstTitle = chunks[0].Title
		}
		fmt.Printf("#%2d %-10s (top1=%.1f) %s → %s\n", row.Number, status, top1, row.Question, firstTitle)
		time.Sleep(150 * time.Millisecond)
	}

	fmt.Println("\nGOLDEN_SUMMARY (skor vektor murni — lantai pesimis; hybrid + anchor kategori hanya bisa menaikkan):")
	if inContext > 0 {
		fmt.Printf("  in-context      : %d pertanyaan\n", inContext)
		fmt.Printf("  hit-rate@1      : %d/%d (%.0f%%) — target ≥ 70%%\n", hit1, inContext, float64(hit1)/float64(inContext)*100)
		fmt.Printf("  recall@4        : %d/%d (%.0f%%) — target ≥ 90%%\n", recall4, inContext, float64(recall4)/float64(inContext)*100)
	}
	if oot > 0 {
		fmt.Printf("  OOT fallback ok : %d/%d — false-answer risk pada %d pertanyaan (target ≤ 5%% in-context)\n",
			fallbackOK, oot, oot-fallbackOK)
	}
	if minCorrectTop1 >= 0 && maxOOTTop1 >= 0 {
		lo := int(maxOOTTop1) + 1
		hi := int(minCorrectTop1)
		if lo <= hi {
			fmt.Printf("  kalibrasi threshold: skor top-1 benar terendah %.1f, OOT tertinggi %.1f → threshold optimal %d..%d (rasio dampak terbaik)\n",
				minCorrectTop1, maxOOTTop1, lo, hi)
		} else {
			fmt.Printf("  kalibrasi threshold: OVERLAP (benar terendah %.1f < OOT tertinggi %.1f) — threshold tidak bisa memisahkan; perbaiki data (§5) atau aktifkan reranker\n",
				minCorrectTop1, maxOOTTop1)
		}
	} else if minCorrectTop1 >= 0 {
		fmt.Printf("  kalibrasi threshold: benar terendah %.1f (tanpa baris OOT) — jaga threshold di bawah angka ini\n", minCorrectTop1)
	}
	fmt.Println("  catatan: answer accuracy (≥ 85%) tetap diverifikasi manual dari jawaban bot + sitasi (§4.2)")
}
