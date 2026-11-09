package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// geminiAPIBase is the Gemini v1beta REST base URL (SPEC section 4).
	geminiAPIBase = "https://generativelanguage.googleapis.com/v1beta"
	// geminiMaxBatch is the maximum number of texts per batchEmbedContents call.
	geminiMaxBatch = 32
	// geminiEmbeddingDim is the expected vector dimension (text-embedding-004).
	geminiEmbeddingDim = 768
	// geminiMaxAttempts bounds retries on transient (429/5xx/network) errors.
	geminiMaxAttempts = 3
	// geminiTaskType marks the texts we index as retrieval documents.
	geminiTaskType = "RETRIEVAL_DOCUMENT"
)

// GeminiClient calls the Gemini embedding REST API with typed payloads.
// It implements LLM-2 of the two-LLM architecture (DROID.md): the embedding
// model that turns document chunks into vectors so cilo-api can search them;
// the generative LLM-1 lives in cilo-api.
type GeminiClient struct {
	apiKey     string
	model      string
	httpClient *http.Client
}

// NewGeminiClient builds an embedding client for the configured model.
func NewGeminiClient(embeddingAPIKey, embeddingModel string) *GeminiClient {
	return &GeminiClient{
		apiKey:     strings.TrimSpace(embeddingAPIKey),
		model:      strings.TrimSpace(embeddingModel),
		httpClient: &http.Client{Timeout: 90 * time.Second},
	}
}

// Typed request/response structs — no dynamic maps (SPEC section 4).

type geminiPart struct {
	Text string `json:"text"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiEmbedContentRequest struct {
	Model    string        `json:"model"`
	Content  geminiContent `json:"content"`
	TaskType string        `json:"taskType,omitempty"`
}

type geminiBatchEmbedContentsRequest struct {
	Requests []geminiEmbedContentRequest `json:"requests"`
}

type geminiEmbeddingValues struct {
	Values []float32 `json:"values"`
}

type geminiBatchEmbedContentsResponse struct {
	Embeddings []geminiEmbeddingValues `json:"embeddings"`
}

type geminiAPIError struct {
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

// EmbedBatch embeds texts with the configured model, splitting the input into
// sub-batches of at most 32 texts per batchEmbedContents call (SPEC section 5).
// The i-th result corresponds to the i-th input text (768-dim float32).
func (g *GeminiClient) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if g.apiKey == "" {
		return nil, errors.New("GEMINI_EMBEDDING_API_KEY (or GEMINI_API_KEY) is not configured")
	}
	if g.model == "" {
		return nil, errors.New("GEMINI_EMBEDDING_MODEL is not configured")
	}

	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += geminiMaxBatch {
		end := start + geminiMaxBatch
		if end > len(texts) {
			end = len(texts)
		}
		vectors, err := g.batchEmbedOnce(ctx, texts[start:end])
		if err != nil {
			return nil, fmt.Errorf("embed batch [%d:%d]: %w", start, end, err)
		}
		out = append(out, vectors...)
	}
	return out, nil
}

func (g *GeminiClient) batchEmbedOnce(ctx context.Context, texts []string) ([][]float32, error) {
	payload := geminiBatchEmbedContentsRequest{Requests: make([]geminiEmbedContentRequest, 0, len(texts))}
	for _, text := range texts {
		payload.Requests = append(payload.Requests, geminiEmbedContentRequest{
			Model:    "models/" + g.model,
			Content:  geminiContent{Parts: []geminiPart{{Text: text}}},
			TaskType: geminiTaskType,
		})
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/models/%s:batchEmbedContents", geminiAPIBase, g.model) +
		"?key=" + url.QueryEscape(g.apiKey)

	var lastErr error
	for attempt := 1; attempt <= geminiMaxAttempts; attempt++ {
		vectors, retryable, err := g.callBatchEmbed(ctx, endpoint, body, len(texts))
		if err == nil {
			return vectors, nil
		}
		lastErr = err
		if !retryable {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt) * time.Second):
		}
	}
	return nil, fmt.Errorf("gemini batchEmbedContents failed after %d attempts: %w", geminiMaxAttempts, lastErr)
}

func (g *GeminiClient) callBatchEmbed(ctx context.Context, endpoint string, body []byte, want int) ([][]float32, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, false, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return nil, true, fmt.Errorf("call gemini: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, true, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, retryable, fmt.Errorf("gemini api status %d: %s", resp.StatusCode, geminiErrorMessage(respBody))
	}

	var parsed geminiBatchEmbedContentsResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, false, fmt.Errorf("decode response: %w", err)
	}
	if len(parsed.Embeddings) != want {
		return nil, false, fmt.Errorf("gemini returned %d embeddings, want %d", len(parsed.Embeddings), want)
	}

	vectors := make([][]float32, want)
	for i, embedding := range parsed.Embeddings {
		if len(embedding.Values) != geminiEmbeddingDim {
			return nil, false, fmt.Errorf("embedding %d has %d dimensions, want %d", i, len(embedding.Values), geminiEmbeddingDim)
		}
		vectors[i] = embedding.Values
	}
	return vectors, false, nil
}

func geminiErrorMessage(body []byte) string {
	var apiErr geminiAPIError
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Error.Message != "" {
		return apiErr.Error.Message
	}
	msg := strings.TrimSpace(string(body))
	if runes := []rune(msg); len(runes) > 300 {
		msg = string(runes[:300]) + "..."
	}
	return msg
}
