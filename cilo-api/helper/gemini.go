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
	"strings"
	"time"
)

// const geminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"
const geminiBaseURL = "https://gemini-gateway-bb26.vercel.app/v1beta"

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
	HTTP            *http.Client
}

// NewGeminiClient builds the two-LLM client. Pass an empty embeddingAPIKey to
// reuse the generative key for both models.
func NewGeminiClient(apiKey string, embeddingAPIKey string, model string, embeddingModel string) *GeminiClient {
	if strings.TrimSpace(embeddingAPIKey) == "" {
		embeddingAPIKey = apiKey
	}
	return &GeminiClient{
		APIKey:          apiKey,
		EmbeddingAPIKey: embeddingAPIKey,
		Model:           model,
		EmbeddingModel:  embeddingModel,
		HTTP:            &http.Client{Timeout: 90 * time.Second},
	}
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
type GeminiUsage struct {
	Text      string
	TokensIn  int
	TokensOut int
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

// GeminiBatchEmbedRequest is the batchEmbedContents payload; each entry uses
// the single-text embedContent shape (LLM-2, taskType RETRIEVAL_DOCUMENT).
type GeminiBatchEmbedRequest struct {
	Requests []GeminiEmbedRequest `json:"requests"`
}

type GeminiBatchEmbedResponse struct {
	Embeddings []struct {
		Values []float32 `json:"values"`
	} `json:"embeddings"`
	Error *GeminiError `json:"error,omitempty"`
}

// geminiMaxBatch is the maximum number of texts per batchEmbedContents call.
const geminiMaxBatch = 32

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
	return fmt.Sprintf("%s/%s:%s", geminiBaseURL, g.qualifiedModel(model), method)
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
	case *GeminiBatchEmbedResponse:
		return v.Error
	}
	return nil
}

// EmbedBatch embeds document chunks with the configured embedding model
// (LLM-2), splitting the input into sub-batches of at most 32 texts per
// batchEmbedContents call with taskType RETRIEVAL_DOCUMENT. The i-th result
// corresponds to the i-th input text (768-dim float32). Used by the embedded
// ingest worker (merged cilo-worker, DROID.md).
func (g *GeminiClient) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if g.EmbeddingAPIKey == "" {
		return nil, fmt.Errorf("GEMINI_EMBEDDING_API_KEY (or GEMINI_API_KEY) is not configured")
	}

	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += geminiMaxBatch {
		end := start + geminiMaxBatch
		if end > len(texts) {
			end = len(texts)
		}
		vectors, err := g.embedBatchOnce(ctx, texts[start:end])
		if err != nil {
			return nil, fmt.Errorf("embed batch [%d:%d]: %w", start, end, err)
		}
		out = append(out, vectors...)
	}
	return out, nil
}

func (g *GeminiClient) embedBatchOnce(ctx context.Context, texts []string) ([][]float32, error) {
	request := GeminiBatchEmbedRequest{Requests: make([]GeminiEmbedRequest, 0, len(texts))}
	for _, text := range texts {
		request.Requests = append(request.Requests, GeminiEmbedRequest{
			// batchEmbedContents resolves the model per entry; the URL
			// model alone is not enough (400 "model is not specified").
			Model:                g.qualifiedModel(g.EmbeddingModel),
			Content:              GeminiContent{Parts: []GeminiPart{{Text: text}}},
			TaskType:             "RETRIEVAL_DOCUMENT",
			OutputDimensionality: outputDimensionality(g.EmbeddingModel),
		})
	}

	var response GeminiBatchEmbedResponse
	if err := g.postJSON(ctx, g.endpoint(g.EmbeddingModel, "batchEmbedContents"), g.EmbeddingAPIKey, &request, &response); err != nil {
		return nil, err
	}
	if len(response.Embeddings) != len(texts) {
		return nil, fmt.Errorf("gemini returned %d embeddings, want %d", len(response.Embeddings), len(texts))
	}

	vectors := make([][]float32, len(texts))
	for i, embedding := range response.Embeddings {
		if len(embedding.Values) == 0 {
			return nil, fmt.Errorf("embedding %d is empty", i)
		}
		if len(embedding.Values) != EmbeddingDimension {
			return nil, fmt.Errorf("embedding %d has %d dimensions, want %d", i, len(embedding.Values), EmbeddingDimension)
		}
		vectors[i] = embedding.Values
	}
	return vectors, nil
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
	if response.UsageMetadata != nil {
		usage.TokensIn = response.UsageMetadata.PromptTokenCount
		usage.TokensOut = response.UsageMetadata.CandidatesTokenCount
	}
	return usage
}
