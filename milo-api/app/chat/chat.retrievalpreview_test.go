package chat

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/milo-chatbot/milo-api/entity"
	"github.com/milo-chatbot/milo-api/helper"
)

// DROID.md fix-list (endpoint Postman & Swagger untuk nilai akurasi/confidence
// & vector vs threshold): previewDocument harus menghitung score_percent 2
// desimal, flag passes_threshold pada skala persen yang sama dengan
// selectRetrieval (docs/score.md §1: threshold 50 = cosine 0.50), dan memotong
// snippet panjang tanpa memotong yang pendek.
func TestPreviewDocumentThresholdAndSnippet(t *testing.T) {
	long := strings.Repeat("kalimat kepegawaian. ", 30) // 630 chars
	chunk := VectorResult{
		ID:              7,
		DocumentID:      3,
		DocumentTitle:   "Peraturan Cuti",
		DocumentVersion: "v1.2",
		PageNumber:      4,
		Bab:             "Bab II",
		Pasal:           "Pasal 3",
		Content:         long,
		Score:           0.6237,
	}

	preview := previewDocument(chunk, 50, true)
	if preview.ScorePercent != 62.37 {
		t.Errorf("score_percent = %v, ingin 62.37", preview.ScorePercent)
	}
	if !preview.PassesThreshold {
		t.Error("0.6237 (62.37%) harus lolos threshold 50")
	}
	if !preview.Selected {
		t.Error("selected harus diteruskan apa adanya")
	}
	if preview.ChunkID != 7 || preview.Title != "Peraturan Cuti" || preview.PageNumber != 4 ||
		preview.Bab != "Bab II" || preview.Pasal != "Pasal 3" || preview.Version != "v1.2" {
		t.Errorf("metadata chunk tidak terbawa utuh: %+v", preview)
	}
	// docs/my_concern.md §3.7 (P5: 300 rune vs 200 byte): snippet preview
	// kini memakai anggaran CitationSnippetMaxRunes (300) dengan pemotongan
	// rune-safe per batas kata + elipsis (back-off ke kata membuat jumlah
	// rune bisa sedikit di bawah anggaran, tidak pernah melebihi).
	if runes := utf8.RuneCountInString(preview.Snippet); runes > helper.CitationSnippetMaxRunes+1 || !strings.HasSuffix(preview.Snippet, "…") {
		t.Errorf("snippet panjang harus dipotong maksimal %d rune + elipsis, dapat %d karakter", helper.CitationSnippetMaxRunes, runes)
	}

	short := previewDocument(VectorResult{ID: 1, Content: "cuti 12 hari", Score: 0.42}, 50, false)
	if short.Snippet != "cuti 12 hari" {
		t.Errorf("snippet pendek tidak boleh dipotong: %q", short.Snippet)
	}
	if short.PassesThreshold {
		t.Error("0.42 (42%) tidak boleh lolos threshold 50")
	}
	if short.Selected {
		t.Error("kandidat tak terpilih harus selected=false")
	}
	// Batas persis: skor tepat sama dengan threshold dihitung LULUS
	// (selectRetrieval memakai >=, bukan >).
	edge := previewDocument(VectorResult{ID: 2, Content: "x", Score: 0.5}, 50, true)
	if !edge.PassesThreshold {
		t.Error("0.50 persis sama dengan threshold 50 harus lolos (>=)")
	}
}

// previewFaq memakai perhitungan yang sama dan membawa status FAQ apa adanya.
func TestPreviewFaqPercentAndThreshold(t *testing.T) {
	faq := FaqVectorResult{Faq: entity.Faq{ID: 9, Question: "Berapa hari cuti tahunan?", Answer: "12 hari kerja.", Status: entity.FaqActive}, Score: 0.87129}

	preview := previewFaq(faq, 85, true)
	if preview.ScorePercent != 87.13 {
		t.Errorf("score_percent = %v, ingin 87.13", preview.ScorePercent)
	}
	if !preview.PassesThreshold {
		t.Error("87.13% harus lolos threshold 85")
	}
	if preview.FaqID != 9 || preview.Question != "Berapa hari cuti tahunan?" ||
		preview.Status != entity.FaqActive || !preview.Selected {
		t.Errorf("identitas/status/selected FAQ tidak terbawa: %+v", preview)
	}

	low := previewFaq(FaqVectorResult{Faq: entity.Faq{ID: 10, Question: "pertanyaan lain", Status: entity.FaqNeedsReview}, Score: 0.31}, 85, false)
	if low.PassesThreshold || low.Selected {
		t.Error("FAQ 31% di bawah threshold harus passes_threshold=false selected=false")
	}
}
