package helper

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// defaultGeminiBaseURL is the official Gemini REST endpoint used when
// GEMINI_BASE_URL is not set. Deployments behind a regional proxy point the
// env at their own host (DROID.md fix-list: gemini-bypass.vercel.app) — the
// client appends /v1beta/models/... to whichever base is configured.
const defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"

// GeminiClient is a thin typed REST client for the Gemini API, wired for the
// two-LLM architecture (DROID.md):
//
//	LLM-1 (generative/NLP) -> GenerateAnswer: builds the final answer from the
//	                         context retrieved by LLM-2. Key: GEMINI_API_KEY,
//	                         model: GEMINI_MODEL.
//	LLM-2 (embedding)      -> EmbedQuery: embeds the question so pgvector can
//	                         search for relevant chunks. Key:
//	                         GEMINI_EMBEDDING_API_KEY (falls back to
//	                         GEMINI_API_KEY), model: GEMINI_EMBEDDING_MODEL.
type GeminiClient struct {
	// APIKey serves LLM-1 (generative model).
	APIKey string
	// EmbeddingAPIKey serves LLM-2 (embedding model).
	EmbeddingAPIKey string
	Model           string
	EmbeddingModel  string
	// BaseURL is the REST host (default official Gemini; overridable via
	// GEMINI_BASE_URL for proxies such as gemini-bypass.vercel.app).
	BaseURL string
	HTTP    *http.Client
}

// NewGeminiClient builds the two-LLM client. Pass an empty embeddingAPIKey to
// reuse the generative key for both models, and an empty baseURL to use the
// official Gemini endpoint. A baseURL that already ends with /v1beta (or a
// trailing slash) is accepted and normalized.
func NewGeminiClient(apiKey string, embeddingAPIKey string, model string, embeddingModel string, baseURL string) *GeminiClient {
	if strings.TrimSpace(embeddingAPIKey) == "" {
		embeddingAPIKey = apiKey
	}
	return &GeminiClient{
		APIKey:          apiKey,
		EmbeddingAPIKey: embeddingAPIKey,
		Model:           model,
		EmbeddingModel:  embeddingModel,
		BaseURL:         NormalizeGeminiBaseURL(baseURL),
		HTTP:            &http.Client{Timeout: 90 * time.Second},
	}
}

// NormalizeGeminiBaseURL cleans a configured Gemini base URL: empty falls
// back to the official endpoint, trailing slashes and an explicit /v1beta
// suffix are stripped (endpoint() re-appends the version path itself).
func NormalizeGeminiBaseURL(baseURL string) string {
	base := strings.TrimSpace(baseURL)
	if base == "" {
		return defaultGeminiBaseURL
	}
	base = strings.TrimRight(base, "/")
	base = strings.TrimSuffix(base, "/v1beta")
	base = strings.TrimSuffix(base, "/")
	if base == "" || !strings.Contains(base, "://") {
		return defaultGeminiBaseURL
	}
	return base
}

// GeminiInlineData carries a base64 image attachment for multimodal
// generateContent requests (DROID.md chat upload image).
type GeminiInlineData struct {
	MimeType string `json:"mimeType,omitempty"`
	Data     string `json:"data,omitempty"`
}

type GeminiPart struct {
	Text       string            `json:"text,omitempty"`
	InlineData *GeminiInlineData `json:"inlineData,omitempty"`
}

type GeminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []GeminiPart `json:"parts"`
}

type GeminiGenerationConfig struct {
	Temperature     float32 `json:"temperature,omitempty"`
	MaxOutputTokens int     `json:"maxOutputTokens,omitempty"`
}

type GeminiGenerateRequest struct {
	SystemInstruction *GeminiContent         `json:"systemInstruction,omitempty"`
	Contents          []GeminiContent        `json:"contents"`
	GenerationConfig  GeminiGenerationConfig `json:"generationConfig"`
}

type GeminiGenerateResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
		// FinishReason tells the caller how the candidate stopped —
		// "MAX_TOKENS" means the answer was cut by the output budget
		// (docs/my_concern.md §3.8: the caller then runs a continuation
		// pass instead of shipping a truncated multi-part answer).
		FinishReason string `json:"finishReason,omitempty"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback,omitempty"`
	// UsageMetadata carries the token counts of the call (DROID.md messages
	// metrics: tokens_in = promptTokenCount, tokens_out =
	// candidatesTokenCount); absent on some error payloads.
	UsageMetadata *struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		TotalTokenCount      int `json:"totalTokenCount"`
	} `json:"usageMetadata,omitempty"`
	Error *GeminiError `json:"error,omitempty"`
}

// GeminiUsage is the generateContent result plus its token usage so callers
// can record messages.tokens_in/tokens_out (DROID.md chat flow step 5:
// "backend mencatat riwayat pesan, metrik latensi, dan token ke database").
// FinishReason is "MAX_TOKENS" when the reply was cut by the output budget
// (docs/my_concern.md §3.8) — empty on normal stops.
type GeminiUsage struct {
	Text         string
	TokensIn     int
	TokensOut    int
	FinishReason string
}

type GeminiEmbedRequest struct {
	Content  GeminiContent `json:"content"`
	TaskType string        `json:"taskType,omitempty"`
	// Model is required by batchEmbedContents (each entry must name the
	// model); embedContent takes it from the URL and rejects the field.
	Model string `json:"model,omitempty"`
	// OutputDimensionality pins the vector size to match the pgvector
	// column type vector(768). Without it models such as
	// gemini-embedding-001 return 3072-dim vectors and inserts fail.
	OutputDimensionality int `json:"outputDimensionality,omitempty"`
}

type GeminiEmbedResponse struct {
	Embedding struct {
		Values []float32 `json:"values"`
	} `json:"embedding"`
	Error *GeminiError `json:"error,omitempty"`
}

// EmbeddingDimension is the fixed vector size of the pgvector columns
// (document_chunks.embedding, faqs.embedding). Every embedding request pins
// outputDimensionality to this value and results are validated against it.
const EmbeddingDimension = 768

// outputDimensionality returns the value to send for a model: only the
// Matryoshka "gemini-embedding-*" models accept outputDimensionality, while
// older fixed-size embedding models reject the field (they also ignore it,
// so the result is validated against EmbeddingDimension either way).
func outputDimensionality(model string) int {
	if strings.Contains(strings.ToLower(model), "gemini-embedding") {
		return EmbeddingDimension
	}
	return 0
}

type GeminiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

func (e *GeminiError) Error() string {
	return fmt.Sprintf("gemini error %d %s: %s", e.Code, e.Status, e.Message)
}

// IsGeminiLocationUnsupported reports whether err is the Gemini rejection
// "400 FAILED_PRECONDITION: User location is not supported for the API use"
// — the caller's region/network lies outside the area the AI provider
// serves, so retrying the request will NOT help (DROID.md fix-list). The
// chat flow answers with a dedicated location fallback for this case
// instead of the transient "coba beberapa saat lagi" copy.
func IsGeminiLocationUnsupported(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *GeminiError
	if errors.As(err, &apiErr) {
		return apiErr.Code == http.StatusBadRequest &&
			(strings.EqualFold(apiErr.Status, "FAILED_PRECONDITION") ||
				strings.Contains(strings.ToLower(apiErr.Message), "user location is not supported"))
	}
	// Safety net for chains where the typed error was flattened to text.
	return strings.Contains(err.Error(), "User location is not supported for the API use")
}

// qualifiedModel prefixes a bare model name with "models/" as the REST API
// expects (both in URLs and in the batchEmbedContents request entries).
func (g *GeminiClient) qualifiedModel(model string) string {
	if strings.HasPrefix(model, "models/") {
		return model
	}
	return "models/" + model
}

func (g *GeminiClient) endpoint(model string, method string) string {
	return fmt.Sprintf("%s/v1beta/%s:%s", g.BaseURL, g.qualifiedModel(model), method)
}

func (g *GeminiClient) postJSON(ctx context.Context, url string, apiKey string, payload any, result any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("failed to build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	q := req.URL.Query()
	q.Set("key", apiKey)
	req.URL.RawQuery = q.Encode()

	res, err := g.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("gemini request failed: %w", err)
	}
	defer func() {
		_ = res.Body.Close()
	}()

	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("failed to read gemini response: %w", err)
	}

	if err := json.Unmarshal(raw, result); err != nil {
		return fmt.Errorf("failed to decode gemini response (status %d): %w", res.StatusCode, err)
	}

	if res.StatusCode != http.StatusOK {
		if apiErr := extractGeminiError(result); apiErr != nil {
			return apiErr
		}
		return fmt.Errorf("gemini returned status %d", res.StatusCode)
	}

	return nil
}

// extractGeminiError pulls an embedded error object out of a decoded response
// struct (works via a minimal dynamic probe on the tail of the struct).
func extractGeminiError(result any) *GeminiError {
	switch v := result.(type) {
	case *GeminiGenerateResponse:
		return v.Error
	case *GeminiEmbedResponse:
		return v.Error
	}
	return nil
}

// EmbedBatch embeds document chunks with the configured embedding model
// (LLM-2), used by the embedded ingest worker (merged worker, DROID.md).
// Each text goes through the SINGLE embedContent endpoint with taskType
// RETRIEVAL_DOCUMENT — not batchEmbedContents: the gemini-bypass proxy
// (GEMINI_BASE_URL) only implements embedContent/generateContent, so batch
// calls 404 and every ingest of an active document failed with no chunks
// left behind (DROID.md fix-list: dokumen aktif tapi tidak ditemukan). The
// i-th result corresponds to the i-th input text (768-dim float32); each
// chunk gets one retry on failure before the batch gives up.
func (g *GeminiClient) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if g.EmbeddingAPIKey == "" {
		return nil, fmt.Errorf("GEMINI_EMBEDDING_API_KEY (or GEMINI_API_KEY) is not configured")
	}

	vectors := make([][]float32, len(texts))
	for i, text := range texts {
		vec, err := g.embedDocumentOnce(ctx, text)
		if err != nil {
			// One retry: proxies occasionally drop the first request.
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Second):
			}
			vec, err = g.embedDocumentOnce(ctx, text)
			if err != nil {
				return nil, fmt.Errorf("embed chunk %d of %d: %w", i+1, len(texts), err)
			}
		}
		vectors[i] = vec
	}
	return vectors, nil
}

// embedDocumentOnce embeds one document chunk via the single embedContent
// endpoint (taskType RETRIEVAL_DOCUMENT). The model rides in the URL — the
// embedContent body rejects a model field.
func (g *GeminiClient) embedDocumentOnce(ctx context.Context, text string) ([]float32, error) {
	request := GeminiEmbedRequest{
		Content:              GeminiContent{Parts: []GeminiPart{{Text: text}}},
		TaskType:             "RETRIEVAL_DOCUMENT",
		OutputDimensionality: outputDimensionality(g.EmbeddingModel),
	}

	var response GeminiEmbedResponse
	if err := g.postJSON(ctx, g.endpoint(g.EmbeddingModel, "embedContent"), g.EmbeddingAPIKey, &request, &response); err != nil {
		return nil, err
	}
	if len(response.Embedding.Values) == 0 {
		return nil, fmt.Errorf("gemini returned an empty embedding")
	}
	if len(response.Embedding.Values) != EmbeddingDimension {
		return nil, fmt.Errorf("gemini returned %d dimensions, want %d", len(response.Embedding.Values), EmbeddingDimension)
	}
	return response.Embedding.Values, nil
}

// EmbedDocument embeds one STORED knowledge text (document chunk or FAQ row)
// using the configured embedding model (LLM-2) with taskType
// RETRIEVAL_DOCUMENT (docs/score.md §3.1: korpus tersimpan harus memakai
// RETRIEVAL_DOCUMENT, bukan RETRIEVAL_QUERY, agar ruang vektor query dan
// dokumen terpisah dan skornya lebih tajam). One retry on failure.
func (g *GeminiClient) EmbedDocument(ctx context.Context, text string) ([]float32, error) {
	if g.EmbeddingAPIKey == "" {
		return nil, fmt.Errorf("GEMINI_EMBEDDING_API_KEY (or GEMINI_API_KEY) is not configured")
	}
	vec, err := g.embedDocumentOnce(ctx, text)
	if err != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
		vec, err = g.embedDocumentOnce(ctx, text)
		if err != nil {
			return nil, err
		}
	}
	return vec, nil
}

// EmbedQuery embeds a user question using the configured embedding model
// (LLM-2) with taskType RETRIEVAL_QUERY.
func (g *GeminiClient) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	if g.EmbeddingAPIKey == "" {
		return nil, fmt.Errorf("GEMINI_EMBEDDING_API_KEY (or GEMINI_API_KEY) is not configured")
	}

	request := GeminiEmbedRequest{
		Content:              GeminiContent{Parts: []GeminiPart{{Text: text}}},
		TaskType:             "RETRIEVAL_QUERY",
		OutputDimensionality: outputDimensionality(g.EmbeddingModel),
	}

	var response GeminiEmbedResponse
	if err := g.postJSON(ctx, g.endpoint(g.EmbeddingModel, "embedContent"), g.EmbeddingAPIKey, &request, &response); err != nil {
		return nil, err
	}
	if len(response.Embedding.Values) == 0 {
		return nil, fmt.Errorf("gemini returned an empty embedding")
	}
	if len(response.Embedding.Values) != EmbeddingDimension {
		return nil, fmt.Errorf("gemini returned %d dimensions, want %d", len(response.Embedding.Values), EmbeddingDimension)
	}

	return response.Embedding.Values, nil
}

// GenerateAnswer calls generateContent with a system instruction and a
// single user turn (LLM-1), returning the concatenated candidate text plus
// the token usage of the call.
func (g *GeminiClient) GenerateAnswer(ctx context.Context, systemInstruction string, userText string, temperature float32, maxOutputTokens int) (GeminiUsage, error) {
	if g.APIKey == "" {
		return GeminiUsage{}, fmt.Errorf("GEMINI_API_KEY is not configured")
	}

	request := GeminiGenerateRequest{
		SystemInstruction: &GeminiContent{Parts: []GeminiPart{{Text: systemInstruction}}},
		Contents: []GeminiContent{
			{Role: "user", Parts: []GeminiPart{{Text: userText}}},
		},
		GenerationConfig: GeminiGenerationConfig{
			Temperature:     temperature,
			MaxOutputTokens: maxOutputTokens,
		},
	}

	var response GeminiGenerateResponse
	if err := g.postJSON(ctx, g.endpoint(g.Model, "generateContent"), g.APIKey, &request, &response); err != nil {
		return GeminiUsage{}, err
	}

	answer := extractGenerateResult(response)
	if answer.Text == "" {
		return GeminiUsage{}, fmt.Errorf("gemini returned an empty answer")
	}

	return answer, nil
}

// GenerateAnswerWithImage is the multimodal variant of GenerateAnswer
// (DROID.md chat upload image): the image is attached inline (base64) so
// LLM-1 can see it, optionally together with retrieved context text.
func (g *GeminiClient) GenerateAnswerWithImage(ctx context.Context, systemInstruction string, userText string, imageMime string, imageData []byte, temperature float32, maxOutputTokens int) (GeminiUsage, error) {
	if g.APIKey == "" {
		return GeminiUsage{}, fmt.Errorf("GEMINI_API_KEY is not configured")
	}

	parts := []GeminiPart{{
		InlineData: &GeminiInlineData{
			MimeType: imageMime,
			Data:     base64.StdEncoding.EncodeToString(imageData),
		},
	}}
	if strings.TrimSpace(userText) != "" {
		parts = append(parts, GeminiPart{Text: userText})
	}

	request := GeminiGenerateRequest{
		SystemInstruction: &GeminiContent{Parts: []GeminiPart{{Text: systemInstruction}}},
		Contents: []GeminiContent{
			{Role: "user", Parts: parts},
		},
		GenerationConfig: GeminiGenerationConfig{
			Temperature:     temperature,
			MaxOutputTokens: maxOutputTokens,
		},
	}

	var response GeminiGenerateResponse
	if err := g.postJSON(ctx, g.endpoint(g.Model, "generateContent"), g.APIKey, &request, &response); err != nil {
		return GeminiUsage{}, err
	}

	answer := extractGenerateResult(response)
	if answer.Text == "" {
		return GeminiUsage{}, fmt.Errorf("gemini returned an empty answer")
	}

	return answer, nil
}

// rerankSystemInstruction drives the optional LLM-1 reranker (docs/score.md
// §3.4 / §7 checklist "(Opsional) Reranker LLM-1 atas top-8 kandidat"):
// given a question and numbered candidate excerpts, LLM-1 picks which ones
// actually answer it, best first. Reply is a bare comma-separated number
// list so parsing stays trivial.
const rerankSystemInstruction = `Kamu menilai relevansi potongan dokumen terhadap sebuah pertanyaan kepegawaian.
Balas HANYA daftar nomor kandidat yang benar-benar menjawab pertanyaan, diurutkan dari yang paling relevan, dipisah koma, tanpa teks lain.
Contoh jawaban: 3,1,5
Bila tidak ada kandidat yang relevan, balas hanya: 0`

// ParseRerankReply extracts the ranked 0-based candidate indexes from a
// reranker reply ("3,1,5" → [2,0,4]). Numbers outside 1..count and
// duplicates are dropped; an empty result means "keep the original order"
// (the model either refused or found nothing — the caller decides).
func ParseRerankReply(reply string, count int) []int {
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r == ',', r == ' ', r == '\n', r == '\t':
			return r
		default:
			return -1
		}
	}, reply)
	ranked := []int{}
	seen := map[int]bool{}
	for _, part := range strings.Split(cleaned, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || n > count || seen[n-1] {
			continue
		}
		seen[n-1] = true
		ranked = append(ranked, n-1)
	}
	return ranked
}

// Rerank asks LLM-1 which of the numbered candidate excerpts actually answer
// the question (docs/score.md §3.4) and returns their 0-based indexes in
// ranked order. One extra generateContent call per question — enabled
// selectively by api (RAG_RERANK_ENABLED); any failure surfaces as an
// error so the caller can keep the retrieval order (best-effort).
func (g *GeminiClient) Rerank(ctx context.Context, question string, candidates []string) ([]int, error) {
	if g.APIKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY is not configured")
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "Pertanyaan: %s\n\nKandidat:\n", question)
	for i, candidate := range candidates {
		fmt.Fprintf(&builder, "[%d] %s\n\n", i+1, candidate)
	}

	var response GeminiGenerateResponse
	request := GeminiGenerateRequest{
		SystemInstruction: &GeminiContent{Parts: []GeminiPart{{Text: rerankSystemInstruction}}},
		Contents: []GeminiContent{
			{Role: "user", Parts: []GeminiPart{{Text: builder.String()}}},
		},
		GenerationConfig: GeminiGenerationConfig{
			Temperature:     0,
			MaxOutputTokens: 64,
		},
	}
	if err := g.postJSON(ctx, g.endpoint(g.Model, "generateContent"), g.APIKey, &request, &response); err != nil {
		return nil, err
	}
	answer := extractGenerateResult(response)
	if answer.Text == "" {
		return nil, fmt.Errorf("gemini rerank returned an empty answer")
	}
	return ParseRerankReply(answer.Text, len(candidates)), nil
}

// documentExtractionInstruction drives the ingest vision fallback (DROID.md
// fix-list "contentnya bukan hanya teks tapi juga image yang berisikan
// teks"): LLM-1 reads scanned pages and rewrites their text verbatim. The
// [page N] markers matter — the chunker derives page_number metadata from
// them, so the vision path must emit the same convention as the local PDF
// parser.
const documentExtractionInstruction = `Kamu adalah mesin ekstraksi teks dokumen.
Tulis ulang SELURUH teks yang terlihat pada dokumen berikut, apa adanya dan berurutan.
- Jangan meringkas, jangan menerjemahkan, jangan menambahkan komentar atau jawaban.
- Pertahankan penomoran (BAB, Pasal, angka, tanggal, nama) persis seperti tertulis.
- Tabel ditulis ulang baris per baris dengan pemisah " | ".
- Mulai setiap halaman dengan baris "[page N]" (N = nomor halaman dokumen, berurutan dari 1).
- Jika sebuah halaman memang tanpa teks, lewati penandaannya.
Output HANYA teks hasil ekstraksi.`

// partialExtractionSuffix narrows the extraction to specific pages — used
// for MIXED PDFs where the local parser already read the text pages and only
// the scanned/image pages need vision (DROID.md fix-list).
const partialExtractionSuffix = `

PENTING: ekstrak teks HANYA dari halaman-halaman berikut (abaikan halaman lain
sepenuhnya): %s. Tetap awali tiap hasil halaman dengan baris "[page N]" sesuai
nomor halaman dokumen aslinya.`

// ExtractDocumentText feeds a document (typically a scanned/image-only PDF)
// to LLM-1 as inlineData and returns the extracted plain text, which then
// flows into the normal chunk + embed pipeline. Extraction only: temperature
// 0 and no citation flags. An empty pages slice extracts every page; a
// non-empty one restricts the model to those page numbers (mixed PDFs). The
// call gets its own slower HTTP client — reading many scanned pages easily
// outlives the default 90s chat budget — and is bounded by the caller's
// context.
func (g *GeminiClient) ExtractDocumentText(ctx context.Context, mimeType string, data []byte, pages []int) (string, error) {
	// Whole-document and partial extractions share the adaptive path: a
	// MAX_TOKENS truncation halves the page list (sync dari c-office-chatbot
	// extractDocumentPagesAdaptive) and an unsplittable request fails
	// honestly instead of returning silently truncated text.
	return g.extractDocumentPagesAdaptive(ctx, mimeType, data, pages)
}

// extractDocumentPagesAdaptive retries a MAX_TOKENS-truncated extraction by
// splitting the requested pages in half (each half becomes its own request
// with a page-scoped instruction); a single page that still truncates is an
// error, never a silently cut-off text.
func (g *GeminiClient) extractDocumentPagesAdaptive(ctx context.Context, mimeType string, data []byte, pages []int) (string, error) {
	answer, err := g.extractDocumentPagesOnce(ctx, mimeType, data, pages)
	if err != nil {
		return "", err
	}
	if isMaxTokensFinishReason(answer.FinishReason) {
		if len(pages) > 1 {
			mid := len(pages) / 2
			left, err := g.extractDocumentPagesAdaptive(ctx, mimeType, data, pages[:mid])
			if err != nil {
				return "", err
			}
			right, err := g.extractDocumentPagesAdaptive(ctx, mimeType, data, pages[mid:])
			if err != nil {
				return "", err
			}
			return strings.TrimSpace(left + "\n\n" + right), nil
		}
		return "", fmt.Errorf("gemini extraction output truncated at max tokens (pages=%d)", len(pages))
	}
	return answer.Text, nil
}

// isMaxTokensFinishReason matches the Gemini finishReason value for an
// output cut at maxOutputTokens (case-insensitive, whitespace-tolerant).
func isMaxTokensFinishReason(reason string) bool {
	return strings.EqualFold(strings.TrimSpace(reason), "MAX_TOKENS")
}

// extractDocumentPagesOnce performs the single-page-list extraction call:
// the instruction scopes which pages to read (empty list = whole document)
// and the slow HTTP client tolerates a 5-minute vision round trip.
func (g *GeminiClient) extractDocumentPagesOnce(ctx context.Context, mimeType string, data []byte, pages []int) (GeminiUsage, error) {
	if g.APIKey == "" {
		return GeminiUsage{}, fmt.Errorf("GEMINI_API_KEY is not configured")
	}

	instruction := documentExtractionInstruction
	if len(pages) > 0 {
		numbers := make([]string, 0, len(pages))
		for _, number := range pages {
			numbers = append(numbers, strconv.Itoa(number))
		}
		instruction += fmt.Sprintf(partialExtractionSuffix, strings.Join(numbers, ", "))
	}

	// Shallow copy with a slower HTTP client; the shared instance stays
	// untouched (chat calls race on it) and keeps its 90s timeout.
	slow := *g
	slow.HTTP = &http.Client{Timeout: 5 * time.Minute}

	request := GeminiGenerateRequest{
		SystemInstruction: &GeminiContent{Parts: []GeminiPart{{Text: instruction}}},
		Contents: []GeminiContent{
			{Role: "user", Parts: []GeminiPart{{
				InlineData: &GeminiInlineData{
					MimeType: mimeType,
					Data:     base64.StdEncoding.EncodeToString(data),
				},
			}}},
		},
		GenerationConfig: GeminiGenerationConfig{
			Temperature:     0,
			MaxOutputTokens: 8192,
		},
	}

	var response GeminiGenerateResponse
	if err := slow.postJSON(ctx, slow.endpoint(slow.Model, "generateContent"), slow.APIKey, &request, &response); err != nil {
		return GeminiUsage{}, err
	}

	answer := extractGenerateResult(response)
	if answer.Text == "" {
		return GeminiUsage{}, fmt.Errorf("gemini returned no extracted text")
	}
	return answer, nil
}

// extractGenerateResult joins the candidate texts of a generateContent
// response with its token usage metadata (when Gemini sends it).
func extractGenerateResult(response GeminiGenerateResponse) GeminiUsage {
	var builder strings.Builder
	for _, candidate := range response.Candidates {
		for _, part := range candidate.Content.Parts {
			builder.WriteString(part.Text)
		}
	}

	usage := GeminiUsage{Text: strings.TrimSpace(builder.String())}
	if len(response.Candidates) > 0 {
		usage.FinishReason = response.Candidates[0].FinishReason
	}
	if response.UsageMetadata != nil {
		usage.TokensIn = response.UsageMetadata.PromptTokenCount
		usage.TokensOut = response.UsageMetadata.CandidatesTokenCount
	}
	return usage
}
