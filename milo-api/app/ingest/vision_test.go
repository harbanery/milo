package ingest

import (
	"context"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/milo-chatbot/milo-api/helper"
)

// DROID.md fix-list ("contentnya bukan hanya teks tapi juga image yang
// berisikan teks"): scanned/image pages of a PDF are re-extracted through
// Gemini vision before chunking. These tests pin the guard rails around that
// path (the happy path needs a live Gemini call and is covered by a real
// reindex instead).
func newVisionTestService(visionFallback bool, gemini *helper.GeminiClient) *Service {
	return NewService(nil, logrus.New(), gemini, nil, nil, visionFallback)
}

func TestExtractViaVisionDisabledFailsExplicitly(t *testing.T) {
	service := newVisionTestService(false, helper.NewGeminiClient("key", "", "gemini-flash-lite-latest", "gemini-embedding-001", ""))
	local := helper.PDFParseResult{TotalPages: 3, EmptyPages: []int{1, 2, 3}}

	_, err := service.extractViaVision(context.Background(), nil, []byte("%PDF-1.4 fake"), local)
	if err == nil {
		t.Fatal("a scanned pdf must fail when the vision fallback is disabled")
	}
	if !strings.Contains(err.Error(), "INGEST_VISION_FALLBACK") {
		t.Fatalf("the error must point at the switch, got %q", err.Error())
	}
}

func TestExtractViaVisionNeedsGeminiKey(t *testing.T) {
	service := newVisionTestService(true, helper.NewGeminiClient("", "", "gemini-flash-lite-latest", "gemini-embedding-001", ""))
	local := helper.PDFParseResult{TotalPages: 3, EmptyPages: []int{1, 2, 3}}

	_, err := service.extractViaVision(context.Background(), nil, []byte("%PDF-1.4 fake"), local)
	if err == nil {
		t.Fatal("the vision fallback must fail loudly without GEMINI_API_KEY")
	}
	if !strings.Contains(err.Error(), "GEMINI_API_KEY") {
		t.Fatalf("the error must mention the missing key, got %q", err.Error())
	}
}
