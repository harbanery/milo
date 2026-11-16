package chat

import (
	"testing"

	"github.com/google/uuid"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// chunkResult builds a VectorResult for the citation tests.
func chunkResult(documentID uuid.UUID, pageNumber int, bab string, pasal string, content string, score float64) VectorResult {
	return VectorResult{
		ID:            uuid.New(),
		DocumentID:    documentID,
		DocumentTitle: "Panduan Cuti",
		PageNumber:    pageNumber,
		Bab:           bab,
		Pasal:         pasal,
		Content:       content,
		Score:         score,
	}
}

// DROID.md fix-list: several citations may come from ONE document — they
// merge into a single citation while they share one paragraph (same
// page/bab/pasal).
func TestBuildCitationsMergesSameParagraphChunks(t *testing.T) {
	documentID := uuid.New()
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Klaim kesehatan wajib menyertakan kuitansi asli.", 0.82),
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Batas pengajuan adalah 14 hari kerja.", 0.79),
	}

	citations, sourceMap := buildCitations(chunks, nil, nil)

	if len(citations) != 1 {
		t.Fatalf("same-paragraph chunks must merge into 1 citation, got %d", len(citations))
	}
	if sourceMap[1] != 1 || sourceMap[2] != 1 {
		t.Fatalf("both merged chunks must map to citation 1, got %v", sourceMap)
	}
	if citations[0].SourceType != "document" {
		t.Fatalf("expected document citation, got %q", citations[0].SourceType)
	}
	if citations[0].Score != 0.82 {
		t.Fatalf("merged citation must keep the best score, got %v", citations[0].Score)
	}
	if citations[0].PageNumber != 12 || citations[0].Bab != "Bab IV" || citations[0].Pasal != "Pasal 8" {
		t.Fatalf("merged citation must keep the paragraph location, got page=%d bab=%q pasal=%q",
			citations[0].PageNumber, citations[0].Bab, citations[0].Pasal)
	}
	if citations[0].Snippet != "Klaim kesehatan wajib menyertakan kuitansi asli. Batas pengajuan adalah 14 hari kerja." {
		t.Fatalf("merged citation must join the chunk contents, got %q", citations[0].Snippet)
	}
}

// DROID.md fix-list: citations from the SAME document split into separate
// citations once they come from DIFFERENT paragraphs (different
// page/bab/pasal).
func TestBuildCitationsSplitsDifferentParagraphs(t *testing.T) {
	documentID := uuid.New()
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Klaim kesehatan wajib menyertakan kuitansi asli.", 0.82),
		chunkResult(documentID, 15, "Bab V", "Pasal 2", "Cuti tahunan diberikan 12 hari.", 0.77),
	}

	citations, _ := buildCitations(chunks, nil, nil)

	if len(citations) != 2 {
		t.Fatalf("different-paragraph chunks must stay separate, got %d citations", len(citations))
	}
	if citations[0].PageNumber != 12 || citations[1].PageNumber != 15 {
		t.Fatalf("citations must keep their own paragraph location, got pages %d and %d",
			citations[0].PageNumber, citations[1].PageNumber)
	}
	if citations[0].Snippet == citations[1].Snippet {
		t.Fatal("different paragraphs must not share a snippet")
	}
}

// DROID.md fix-list: multi-source citations — FAQs and document chunks are
// cited together; each FAQ stays its own citation after the documents.
func TestBuildCitationsMixesFAQAndDocuments(t *testing.T) {
	documentID := uuid.New()
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Klaim kesehatan wajib menyertakan kuitansi asli.", 0.82),
	}
	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Question: "Bagaimana prosedur klaim?", Answer: "Serahkan kuitansi ke HR."}, Score: 0.91},
		{Faq: entity.Faq{Question: "Berapa batas pengajuan?", Answer: "14 hari kerja."}, Score: 0.74},
	}

	// No anchor category: uncategorised FAQs stay visible.
	citations, _ := buildCitations(chunks, faqs, nil)

	if len(citations) != 3 {
		t.Fatalf("expected 1 document + 2 FAQ citations, got %d", len(citations))
	}
	if citations[0].SourceType != "document" {
		t.Fatalf("document citation must come first, got %q", citations[0].SourceType)
	}
	if citations[1].SourceType != "faq" || citations[2].SourceType != "faq" {
		t.Fatalf("FAQ citations must follow the documents, got %q and %q",
			citations[1].SourceType, citations[2].SourceType)
	}
	if citations[1].Title != "Bagaimana prosedur klaim?" {
		t.Fatalf("FAQ citation title must be the question, got %q", citations[1].Title)
	}
}

// DROID.md fix-list: an FAQ from a DIFFERENT category than the discussed
// context must NOT be displayed; same-category and uncategorised FAQs stay.
func TestBuildCitationsHidesCrossCategoryFAQs(t *testing.T) {
	anchor := uuid.New()
	other := uuid.New()
	categoryOf := func(id uuid.UUID) *uuid.UUID { return &id }
	chunks := []VectorResult{
		{CategoryID: categoryOf(anchor), Score: 0.82},
	}
	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Question: "FAQ satu kategori", Answer: "a", CategoryID: categoryOf(anchor)}, Score: 0.88},
		{Faq: entity.Faq{Question: "FAQ beda kategori", Answer: "b", CategoryID: categoryOf(other)}, Score: 0.85},
		{Faq: entity.Faq{Question: "FAQ tanpa kategori", Answer: "c"}, Score: 0.80},
	}

	citations, _ := buildCitations(chunks, faqs, categoryOf(anchor))

	if len(citations) != 3 {
		t.Fatalf("expected 1 document + 2 FAQ citations (cross-category hidden), got %d", len(citations))
	}
	for _, citation := range citations {
		if citation.Title == "FAQ beda kategori" {
			t.Fatal("cross-category FAQ citation must not be displayed")
		}
	}
	if citations[1].Title != "FAQ satu kategori" || citations[2].Title != "FAQ tanpa kategori" {
		t.Fatalf("same-category and uncategorised FAQs must stay, got %q and %q",
			citations[1].Title, citations[2].Title)
	}
}

// selectRetrieval must keep FAQs AND chunks that clear the threshold
// (DROID.md fix-list: multi-source, no longer either/or) and drop the rest.
func TestSelectRetrievalKeepsFAQsAndChunksTogether(t *testing.T) {
	chunks := []VectorResult{
		chunkResult(uuid.New(), 12, "Bab IV", "Pasal 8", "a", 0.82), // 82 >= 50
		chunkResult(uuid.New(), 15, "Bab V", "Pasal 2", "b", 0.41),  // 41 < 50
	}
	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Status: entity.FaqActive}, Score: 0.74},          // 74 >= 50
		{Faq: entity.Faq{Status: entity.FaqInactive}, Score: 0.90},        // NONAKTIF never
		{Faq: entity.Faq{Status: entity.FaqNeedsReview}, Score: 0.66},     // 66 >= 50
		{Faq: entity.Faq{Status: entity.FaqActive}, Score: 0.30},          // 30 < 50
	}

	selectedChunks, selectedFaqs := selectRetrieval(chunks, faqs, 50)

	if len(selectedChunks) != 1 {
		t.Fatalf("expected 1 above-threshold chunk, got %d", len(selectedChunks))
	}
	if len(selectedFaqs) != 2 {
		t.Fatalf("expected 2 above-threshold eligible FAQs, got %d", len(selectedFaqs))
	}
}

// DROID.md fix-list: the [n] markers in the answer text must match the FINAL
// citation count - merges and hidden FAQs renumber the prompt sources, so a
// single-citation reply must not carry "[1, 2, 4]".
func TestRenumberCitationMarkersSingleCitation(t *testing.T) {
	documentID := uuid.New()
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "a", 0.82),
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "b", 0.79),
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "c", 0.77),
	}
	anchor := uuid.New()
	other := uuid.New()
	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Question: "FAQ beda kategori", Answer: "x", CategoryID: &other}, Score: 0.9},
	}

	citations, sourceMap := buildCitations(chunks, faqs, &anchor)
	if len(citations) != 1 {
		t.Fatalf("expected the merged paragraph as the only citation, got %d", len(citations))
	}

	got := renumberCitationMarkers("Jawaban [1, 2, 4] dan [3] serta tahun [2026] tetap.", sourceMap, len(chunks)+len(faqs))
	want := "Jawaban [1] dan [1] serta tahun [2026] tetap."
	if got != want {
		t.Fatalf("renumbered text mismatch:\n got %q\nwant %q", got, want)
	}
}

// Markers referencing only hidden sources disappear; ranges expand;
// out-of-range brackets (legal cites, years) stay verbatim.
func TestRenumberCitationMarkersMixedSources(t *testing.T) {
	documentID := uuid.New()
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "a", 0.82),
		chunkResult(documentID, 15, "Bab V", "Pasal 2", "b", 0.77),
	}
	anchor := uuid.New()
	other := uuid.New()
	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Question: "FAQ satu kategori", Answer: "x", CategoryID: &anchor}, Score: 0.9},
		{Faq: entity.Faq{Question: "FAQ beda kategori", Answer: "y", CategoryID: &other}, Score: 0.85},
	}

	citations, sourceMap := buildCitations(chunks, faqs, &anchor)
	if len(citations) != 3 {
		t.Fatalf("expected 2 documents + 1 FAQ citation, got %d", len(citations))
	}
	maxSource := len(chunks) + len(faqs)

	cases := map[string]string{
		"Rincian [2, 4] ada.":  "Rincian [2] ada.",
		"Lihat [1-3] ya.":      "Lihat [1, 2, 3] ya.",
		"Sumber [4] tersembunyi.": "Sumber tersembunyi.",
		"Pasal [8] tetap.":     "Pasal [8] tetap.",
		"Tanpa penanda.":       "Tanpa penanda.",
	}
	for input, want := range cases {
		if got := renumberCitationMarkers(input, sourceMap, maxSource); got != want {
			t.Fatalf("renumber(%q) = %q, want %q", input, got, want)
		}
	}
}
