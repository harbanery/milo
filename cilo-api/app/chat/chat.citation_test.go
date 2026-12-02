package chat

import (
	"strings"
	"testing"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// testIDSeq hands out unique bigint ids for test fixtures (DROID.md
// fix-list db campion: id bigint, bukan uuid).
var testIDSeq int64

func nextTestID() int64 {
	testIDSeq++
	return testIDSeq
}

// chunkResult builds a VectorResult for the citation tests.
func chunkResult(documentID int64, pageNumber int, bab string, pasal string, content string, score float64) VectorResult {
	return VectorResult{
		ID:            nextTestID(),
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
	documentID := nextTestID()
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Klaim kesehatan wajib menyertakan kuitansi asli.", 0.82),
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Batas pengajuan adalah 14 hari kerja.", 0.79),
	}

	citations, sourceMap := buildCitations(chunks, nil, "", "")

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
	if citations[0].Snippet != "Pasal 8 — Klaim kesehatan wajib menyertakan kuitansi asli. Batas pengajuan adalah 14 hari kerja." {
		t.Fatalf("merged citation must join the chunk contents behind its location label (docs/my_concern.md §3.9), got %q", citations[0].Snippet)
	}
}

// DROID.md fix-list: citations from the SAME document split into separate
// citations once they come from DIFFERENT paragraphs (different
// page/bab/pasal).
func TestBuildCitationsSplitsDifferentParagraphs(t *testing.T) {
	documentID := nextTestID()
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Klaim kesehatan wajib menyertakan kuitansi asli.", 0.82),
		chunkResult(documentID, 15, "Bab V", "Pasal 2", "Cuti tahunan diberikan 12 hari.", 0.77),
	}

	citations, _ := buildCitations(chunks, nil, "", "")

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

// DROID.md fix-list: FAQ knowledge stays OUT of the citations — an FAQ
// shows up in the chat text bubble only; the citation list carries
// DOCUMENT citations alone.
func TestBuildCitationsMixesFAQAndDocuments(t *testing.T) {
	documentID := nextTestID()
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Klaim kesehatan wajib menyertakan kuitansi asli.", 0.82),
	}
	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Question: "Bagaimana prosedur klaim?", Answer: "Serahkan kuitansi ke HR.", Status: entity.FaqActive}, Score: 0.91},
		{Faq: entity.Faq{Question: "Berapa batas pengajuan?", Answer: "14 hari kerja.", Status: entity.FaqNeedsReview}, Score: 0.74},
	}

	citations, _ := buildCitations(chunks, nil, "", "")

	if len(citations) != 1 {
		t.Fatalf("expected the 1 document citation only, got %d", len(citations))
	}
	if citations[0].SourceType != "document" {
		t.Fatalf("citations must be documents only, got %q", citations[0].SourceType)
	}
	for _, faq := range faqs {
		if citations[0].Title == faq.Question {
			t.Fatal("FAQ must never reach a citation")
		}
	}
}

// selectRetrieval must keep FAQs AND chunks that clear the threshold
// (DROID.md fix-list: multi-source, no longer either/or) and drop the rest.
func TestSelectRetrievalKeepsFAQsAndChunksTogether(t *testing.T) {
	chunks := []VectorResult{
		chunkResult(nextTestID(), 12, "Bab IV", "Pasal 8", "a", 0.82), // 82 >= 50
		chunkResult(nextTestID(), 15, "Bab V", "Pasal 2", "b", 0.41),  // 41 < 50
	}
	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Status: entity.FaqActive}, Score: 0.74},      // 74 >= 50
		{Faq: entity.Faq{Status: entity.FaqInactive}, Score: 0.90},    // NONAKTIF never
		{Faq: entity.Faq{Status: entity.FaqNeedsReview}, Score: 0.66}, // 66 >= 50
		{Faq: entity.Faq{Status: entity.FaqActive}, Score: 0.30},      // 30 < 50
	}

	selectedChunks, selectedFaqs := selectRetrieval(chunks, faqs, 50)

	if len(selectedChunks) != 1 {
		t.Fatalf("expected 1 above-threshold chunk, got %d", len(selectedChunks))
	}
	if len(selectedFaqs) != 2 {
		t.Fatalf("expected 2 above-threshold eligible FAQs, got %d", len(selectedFaqs))
	}
}

// docs/score.md case (DROID.md fix-list: dokumen/FAQ aktif + chunk &
// embedding ada namun jawaban kadang tidak berasal dari sumbernya): the
// category anchor must follow the MAJORITY of the selected candidates, not
// the single top score. docs/my_concern.md §3.3 (fix-list terbaru: soft
// category bias menggantikan pembuangan keras): the off-topic chunk is no
// longer DROPPED — it stays but ranks BELOW the on-topic majority (its
// selection score is scaled by softCategoryBias), so the context is led by
// the category the question is actually about.
func TestSelectRetrievalMajorityCategoryAnchor(t *testing.T) {
	cuti := nextTestID()
	pesangon := nextTestID()
	categoryOf := func(id int64) *int64 { return &id }

	// One off-topic pesangon chunk outscores the on-topic cuti chunks.
	chunks := []VectorResult{
		chunkResult(nextTestID(), 3, "Bab I", "Pasal 1", "pesangon", 0.60),
		chunkResult(nextTestID(), 8, "Bab II", "Pasal 3", "cuti a", 0.55),
		chunkResult(nextTestID(), 9, "Bab II", "Pasal 5", "cuti c", 0.51),
		// A category-less chunk never votes and always survives unbiased.
		chunkResult(nextTestID(), 2, "Bab I", "Pasal 2", "tanpa kategori", 0.52),
	}
	chunks[0].CategoryID = categoryOf(pesangon)
	chunks[1].CategoryID = categoryOf(cuti)
	chunks[2].CategoryID = categoryOf(cuti)

	selectedChunks, _ := selectRetrieval(chunks, nil, 50)

	if len(selectedChunks) != 4 {
		t.Fatalf("soft bias keeps every gated chunk, got %d", len(selectedChunks))
	}
	if selectedChunks[0].Content != "cuti a" {
		t.Fatalf("the majority cuti anchor must lead the context ahead of the higher raw score, got %q", selectedChunks[0].Content)
	}
	pesangonAt, cutiAt := -1, -1
	for i, chunk := range selectedChunks {
		if chunk.Content == "pesangon" {
			pesangonAt = i
		}
		if chunk.Content == "cuti a" {
			cutiAt = i
		}
	}
	if pesangonAt == -1 || cutiAt == -1 || cutiAt > pesangonAt {
		t.Fatalf("the off-topic chunk must rank BELOW the on-topic chunks (soft bias), got order %+v", selectedChunks)
	}
}

// A tie (one candidate per category) resolves to the higher-scored
// candidate's category — that anchor keeps the top of the selection while
// the other candidate stays in the context (soft bias, docs/my_concern.md
// §3.3: pertanyaan lintas kategori tidak lagi kehilangan separuh konteks).
func TestSelectRetrievalCategoryTieKeepsHigherScore(t *testing.T) {
	cuti := nextTestID()
	lembur := nextTestID()
	categoryOf := func(id int64) *int64 { return &id }

	chunks := []VectorResult{
		chunkResult(nextTestID(), 8, "Bab II", "Pasal 3", "cuti", 0.62),
		chunkResult(nextTestID(), 4, "Bab I", "Pasal 1", "lembur", 0.58),
	}
	chunks[0].CategoryID = categoryOf(cuti)
	chunks[1].CategoryID = categoryOf(lembur)

	selectedChunks, _ := selectRetrieval(chunks, nil, 50)

	if len(selectedChunks) != 2 {
		t.Fatalf("tie with soft bias keeps both chunks, got %d", len(selectedChunks))
	}
	if *selectedChunks[0].CategoryID != cuti {
		t.Fatalf("the anchor's cuti chunk must lead the selection, got %+v", selectedChunks)
	}
}

// DROID.md fix-list: the [n] markers in the answer text must match the FINAL
// document citation count - merges and hidden chunks renumber the prompt
// sources, so a single-citation reply must not carry "[1, 2, 4]".
func TestRenumberCitationMarkersSingleCitation(t *testing.T) {
	documentID := nextTestID()
	anchor := nextTestID()
	other := nextTestID()
	categoryOf := func(id int64) *int64 { return &id }
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "a", 0.82),
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "b", 0.79),
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "c", 0.77),
	}
	for i := range chunks {
		chunks[i].CategoryID = categoryOf(anchor)
	}
	// The 4th prompt source is a cross-category chunk: hidden from the
	// citations.
	offTopic := chunkResult(nextTestID(), 3, "Bab I", "Pasal 1", "d", 0.76)
	offTopic.CategoryID = categoryOf(other)
	chunks = append(chunks, offTopic)

	citations, sourceMap := buildCitations(chunks, categoryOf(anchor), "", "")
	if len(citations) != 1 {
		t.Fatalf("expected the merged paragraph as the only citation, got %d", len(citations))
	}

	got := renumberCitationMarkers("Jawaban [1, 2, 4] dan [3] serta tahun [2026] tetap.", sourceMap, len(chunks))
	want := "Jawaban [1] dan [1] serta tahun [2026] tetap."
	if got != want {
		t.Fatalf("renumbered text mismatch:\n got %q\nwant %q", got, want)
	}
}

// Markers referencing only hidden sources disappear; ranges expand;
// out-of-range brackets (legal cites, years) stay verbatim.
func TestRenumberCitationMarkersMixedSources(t *testing.T) {
	documentID := nextTestID()
	anchor := nextTestID()
	other := nextTestID()
	categoryOf := func(id int64) *int64 { return &id }
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "a", 0.82),
		chunkResult(documentID, 15, "Bab V", "Pasal 2", "b", 0.77),
	}
	for i := range chunks {
		chunks[i].CategoryID = categoryOf(anchor)
	}
	// The 3rd prompt source is a cross-category chunk: hidden.
	offTopic := chunkResult(nextTestID(), 3, "Bab I", "Pasal 1", "c", 0.76)
	offTopic.CategoryID = categoryOf(other)
	chunks = append(chunks, offTopic)

	citations, sourceMap := buildCitations(chunks, categoryOf(anchor), "", "")
	if len(citations) != 2 {
		t.Fatalf("expected 2 document citations (cross-category hidden), got %d", len(citations))
	}
	maxSource := len(chunks)
	// Prompt numbering: chunk a=1, chunk b=2, cross-category chunk=3 (hidden).
	if sourceMap[1] != 1 || sourceMap[2] != 2 || sourceMap[3] != 0 {
		t.Fatalf("unexpected source map: %v", sourceMap)
	}

	cases := map[string]string{
		"Rincian [2, 3] ada.":     "Rincian [2] ada.",
		"Lihat [1-3] ya.":         "Lihat [1, 2] ya.",
		"Sumber [3] tersembunyi.": "Sumber tersembunyi.",
		"Pasal [8] tetap.":        "Pasal [8] tetap.",
		"Tanpa penanda.":          "Tanpa penanda.",
	}
	for input, want := range cases {
		if got := renumberCitationMarkers(input, sourceMap, maxSource); got != want {
			t.Fatalf("renumber(%q) = %q, want %q", input, got, want)
		}
	}
}

// DROID.md fix-list: FAQs are supporting CONTEXT TEXT, never numbered
// sources — the prompt labels them "[FAQ]" while only documents carry the
// numbered "[Sumber n]" labels the answer may cite. AKTIF FAQs lead
// (paling utama), PERLU_TINJAUAN FAQs close, NONAKTIF never appear.
func TestBuildPromptNumbersDocumentsOnly(t *testing.T) {
	documentID := nextTestID()
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "isi dokumen", 0.82),
	}
	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Question: "FAQ tinjauan", Answer: "r", Status: entity.FaqNeedsReview}, Score: 0.93},
		{Faq: entity.Faq{Question: "FAQ nonaktif", Answer: "n", Status: entity.FaqInactive}, Score: 0.99},
		{Faq: entity.Faq{Question: "FAQ aktif", Answer: "a", Status: entity.FaqActive}, Score: 0.88},
	}

	prompt := buildPrompt("pertanyaan?", chunks, faqs, "", "", 0.75)

	if !strings.Contains(prompt, "[FAQ] FAQ aktif") {
		t.Fatalf("AKTIF FAQ must lead the context as unnumbered text, got %q", prompt)
	}
	if !strings.Contains(prompt, "[1] Panduan Cuti") {
		t.Fatalf("the document must carry the plain [n] source label, got %q", prompt)
	}
	if strings.Contains(prompt, "[Sumber ") {
		t.Fatalf("the verbose [Sumber n] label must be gone (fix-list: nomor sitasi [n]), got %q", prompt)
	}
	if strings.Contains(prompt, "[2]") {
		t.Fatalf("no second numbered source may exist (FAQs are unnumbered), got %q", prompt)
	}
	reviewAt := strings.Index(prompt, "[FAQ] FAQ tinjauan")
	docAt := strings.Index(prompt, "[1] Panduan Cuti")
	if reviewAt == -1 || docAt == -1 || reviewAt < docAt {
		t.Fatalf("PERLU_TINJAUAN FAQ must follow the documents, got %q", prompt)
	}
	if strings.Contains(prompt, "FAQ nonaktif") {
		t.Fatalf("NONAKTIF FAQ must never reach the prompt, got %q", prompt)
	}
}

// DROID.md fix-list ("nama file/dokumen harus lengkap"): the numbered source
// line carries the document's COMPLETE stored file name so LLM-1 can narrate
// it ("Menurut <nama file>, ..."); without a file name the label stays plain.
func TestBuildPromptCarriesDocumentFileName(t *testing.T) {
	documentID := nextTestID()
	named := chunkResult(documentID, 12, "Bab IV", "Pasal 8", "isi dokumen", 0.82)
	named.DocumentFileName = "Panduan Cuti 2026 - v2 - 2026-01-15.pdf"
	plain := chunkResult(documentID, 13, "Bab IV", "Pasal 8", "isi kedua", 0.80)

	prompt := buildPrompt("pertanyaan?", []VectorResult{named, plain}, nil, "", "", 0.75)

	if !strings.Contains(prompt, "[1] Panduan Cuti (berkas: Panduan Cuti 2026 - v2 - 2026-01-15.pdf) (halaman 12") {
		t.Fatalf("the source line must carry the complete file name, got %q", prompt)
	}
	if !strings.Contains(prompt, "[2] Panduan Cuti (halaman 13") {
		t.Fatalf("a chunk without a file name must keep the plain label, got %q", prompt)
	}
}

// DROID.md fix-list terbaru (flag sitasi: "serta tambahkan ayat (beserta
// huruf misalkan '... ayat (1) huruf a ...') jika memungkinkan (!IMPORTANT)"):
// the numbered source label carries the chunk's bab/pasal (as filled by the
// chunker — the pasal already folds its ayat/huruf sub-levels in) so LLM-1
// can cite them in the narrative; a chunk without them keeps the plain
// "halaman N, chunk M" location.
func TestBuildPromptCarriesBabPasalInSourceLabel(t *testing.T) {
	documentID := nextTestID()
	withStructure := chunkResult(documentID, 12, "Bab IV", "Pasal 8", "isi dokumen", 0.82)
	withAyatHuruf := chunkResult(documentID, 14, "Bab IV", "Pasal 7 ayat (1) huruf a", "isi ketiga", 0.81)
	withoutStructure := chunkResult(documentID, 13, "", "", "isi kedua", 0.80)

	prompt := buildPrompt("pertanyaan?", []VectorResult{withStructure, withAyatHuruf, withoutStructure}, nil, "", "", 0.75)

	// DROID.md fix-list terbaru ("masih case 'Pasal 2 chunk 26' dan bukan
	// ayat"): nomor chunk tidak lagi ikut label sumber — LLM-1 pernah
	// menirunya ke narasi jawaban.
	if !strings.Contains(prompt, "[1] Panduan Cuti (halaman 12, Bab IV, Pasal 8)") {
		t.Fatalf("the source label must carry the chunk's bab/pasal, got %q", prompt)
	}
	if !strings.Contains(prompt, "[2] Panduan Cuti (halaman 14, Bab IV, Pasal 7 ayat (1) huruf a)") {
		t.Fatalf("the source label must carry the pasal with its ayat/huruf, got %q", prompt)
	}
	if !strings.Contains(prompt, "[3] Panduan Cuti (halaman 13)") {
		t.Fatalf("a chunk without bab/pasal must keep the plain location, got %q", prompt)
	}
	if strings.Contains(prompt, "chunk ") || strings.Contains(prompt, "chunk\n") {
		t.Fatalf("the source label must not carry the internal chunk index, got %q", prompt)
	}
}

// DROID.md fix-list: the answer must follow the discussed category "dari
// data kategori master data dan kategori quick chat" — buildPrompt anchors
// it as a "Kategori pembahasan" line between the question and the context;
// an empty line (uncategorised match) keeps the old layout.
func TestBuildPromptIncludesCategoryLine(t *testing.T) {
	chunks := []VectorResult{
		chunkResult(nextTestID(), 12, "Bab IV", "Pasal 8", "isi dokumen", 0.82),
	}
	categoryLine := "Kategori pembahasan: Time Management (kategori quick chat: Time Management)"

	prompt := buildPrompt("pertanyaan?", chunks, nil, categoryLine, "", 0.75)

	if !strings.Contains(prompt, categoryLine) {
		t.Fatalf("the category anchor line must reach the prompt, got %q", prompt)
	}
	questionAt := strings.Index(prompt, "Pertanyaan: pertanyaan?")
	categoryAt := strings.Index(prompt, categoryLine)
	contextAt := strings.Index(prompt, "Konteks:")
	if questionAt == -1 || categoryAt == -1 || contextAt == -1 ||
		questionAt > categoryAt || categoryAt > contextAt {
		t.Fatalf("layout must be question -> category -> context, got %q", prompt)
	}

	withoutCategory := buildPrompt("pertanyaan?", chunks, nil, "", "", 0.75)
	if strings.Contains(withoutCategory, "Kategori pembahasan") {
		t.Fatalf("an uncategorised match must not carry a category line, got %q", withoutCategory)
	}
}

// DROID.md fix-list (status PERLU_TINJAUAN): a review FAQ needs the
// document citations as its cross-check — "kalau tidak ada, tidak perlu
// ditampilkan". Without a surviving chunk it is dropped; AKTIF FAQs may
// still answer on their own.
func TestSelectRetrievalReviewFaqNeedsDocument(t *testing.T) {
	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Question: "FAQ aktif", Answer: "a", Status: entity.FaqActive}, Score: 0.90},
		{Faq: entity.Faq{Question: "FAQ tinjauan", Answer: "r", Status: entity.FaqNeedsReview}, Score: 0.95},
	}

	// No document chunk survives the threshold: the review FAQ disappears.
	selectedChunks, selectedFaqs := selectRetrieval(nil, faqs, 50)
	if len(selectedChunks) != 0 || len(selectedFaqs) != 1 || selectedFaqs[0].Question != "FAQ aktif" {
		t.Fatalf("review FAQ must be dropped without a document, got chunks=%d faqs=%v",
			len(selectedChunks), selectedFaqs)
	}

	// With a document chunk both FAQs stay (the FAQ knowledge rides along
	// the document citations).
	chunks := []VectorResult{chunkResult(nextTestID(), 12, "Bab IV", "Pasal 8", "dokumen", 0.82)}
	selectedChunks, selectedFaqs = selectRetrieval(chunks, faqs, 50)
	if len(selectedChunks) != 1 || len(selectedFaqs) != 2 {
		t.Fatalf("review FAQ may stay alongside a document, got chunks=%d faqs=%d",
			len(selectedChunks), len(selectedFaqs))
	}
}

// DROID.md fix-list (aturan status FAQ): AKTIF FAQs are "lebih utama &
// paling dicari" — they fill the FAQ slots first even when a
// PERLU_TINJAUAN FAQ scores higher.
func TestSelectRetrievalPrioritizesActiveFaqs(t *testing.T) {
	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Question: "tinjauan atas", Status: entity.FaqNeedsReview}, Score: 0.95},
		{Faq: entity.Faq{Question: "aktif b", Status: entity.FaqActive}, Score: 0.72},
		{Faq: entity.Faq{Question: "aktif c", Status: entity.FaqActive}, Score: 0.71},
		{Faq: entity.Faq{Question: "aktif a", Status: entity.FaqActive}, Score: 0.90},
	}

	// faqSearchLimit is 3: the three AKTIF FAQs take all slots.
	_, selectedFaqs := selectRetrieval(nil, faqs, 50)

	if len(selectedFaqs) != 3 {
		t.Fatalf("expected the 3 AKTIF FAQs to fill the slots, got %d", len(selectedFaqs))
	}
	for _, faq := range selectedFaqs {
		if faq.Status != entity.FaqActive {
			t.Fatalf("PERLU_TINJAUAN FAQ must not displace an AKTIF one, got %q", faq.Question)
		}
	}
}

// DROID.md fix-list: DOCUMENT chunks of a different category than the
// discussed context must NOT be displayed; same-category and uncategorised
// chunks stay.
func TestBuildCitationsHidesCrossCategoryChunks(t *testing.T) {
	anchor := nextTestID()
	other := nextTestID()
	categoryOf := func(id int64) *int64 { return &id }
	documentID := nextTestID()
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "a", 0.82),
	}
	chunks[0].CategoryID = categoryOf(anchor)
	offTopic := chunkResult(nextTestID(), 3, "Bab I", "Pasal 1", "b", 0.77)
	offTopic.CategoryID = categoryOf(other)
	chunks = append(chunks, offTopic)
	uncategorised := chunkResult(nextTestID(), 5, "Bab II", "Pasal 2", "c", 0.76)
	chunks = append(chunks, uncategorised)

	citations, sourceMap := buildCitations(chunks, categoryOf(anchor), "", "")

	if len(citations) != 2 {
		t.Fatalf("expected on-category + uncategorised chunk citations only, got %d", len(citations))
	}
	for _, citation := range citations {
		if citation.Snippet == "b" {
			t.Fatal("cross-category document citation must not be displayed")
		}
	}
	if sourceMap[1] != 1 || sourceMap[2] != 0 || sourceMap[3] != 2 {
		t.Fatalf("source map must hide the cross-category chunk, got %v", sourceMap)
	}
}

// DROID.md fix-list ("pembahasan CTOD tapi dapat sitasi Peraturan
// Perusahaan") + docs/my_concern.md §3.3 (soft bias menggantikan
// pembuangan): cross-category chunks and FAQs are no longer dropped — they
// rank BELOW the on-category candidates (selection score ×
// softCategoryBias) so the answer context is LED by the discussed category
// while genuinely strong cross-category context survives.
func TestSelectRetrievalSoftBiasRanksCrossCategoryLower(t *testing.T) {
	ctod := nextTestID()
	peraturan := nextTestID()
	categoryOf := func(id int64) *int64 { return &id }

	onTopic := chunkResult(nextTestID(), 12, "Bab IV", "Pasal 8", "a", 0.90)
	onTopic.CategoryID = categoryOf(ctod)
	offTopic := chunkResult(nextTestID(), 3, "Bab I", "Pasal 1", "b", 0.85)
	offTopic.CategoryID = categoryOf(peraturan)
	uncategorised := chunkResult(nextTestID(), 5, "Bab II", "Pasal 2", "c", 0.84)
	chunks := []VectorResult{onTopic, offTopic, uncategorised}

	faqs := []FaqVectorResult{
		{Faq: entity.Faq{Question: "FAQ CTOD", Answer: "a", CategoryID: categoryOf(ctod), Status: entity.FaqActive}, Score: 0.88},
		{Faq: entity.Faq{Question: "FAQ Peraturan", Answer: "b", CategoryID: categoryOf(peraturan), Status: entity.FaqActive}, Score: 0.86},
	}

	selectedChunks, selectedFaqs := selectRetrieval(chunks, faqs, 80)

	if len(selectedChunks) != 3 {
		t.Fatalf("soft bias keeps all three gated chunks, got %d", len(selectedChunks))
	}
	if selectedChunks[0].Content != "a" || selectedChunks[1].Content != "c" || selectedChunks[2].Content != "b" {
		t.Fatalf("cross-category chunk must rank below the on-category and uncategorised ones, got %+v", selectedChunks)
	}
	if len(selectedFaqs) != 2 || selectedFaqs[0].Question != "FAQ CTOD" {
		t.Fatalf("cross-category FAQ stays but ranks below the on-category FAQ, got %v", selectedFaqs)
	}
}

// DROID.md fix-list: a REFUSED answer ([[FLAG: no]]) carries no citations,
// so every [n] marker LLM-1 copied from the prompt is removed from the
// displayed text; unrelated brackets (a year) stay verbatim.
func TestStripCitationMarkersOnRefusedAnswer(t *testing.T) {
	refusal := "Maaf, informasi itu tidak ada di dokumen [1].\nCoba tanya bagian SDM [2, 3] atau cek [1-2].\nTahun berlaku: [2026]."

	stripped := stripCitationMarkers(refusal, 3)

	want := "Maaf, informasi itu tidak ada di dokumen.\nCoba tanya bagian SDM atau cek.\nTahun berlaku: [2026]."
	if stripped != want {
		t.Fatalf("stripCitationMarkers() = %q, want %q", stripped, want)
	}
	if !strings.Contains(stripped, "[2026]") {
		t.Fatalf("the year bracket must survive, got %q", stripped)
	}
}

// DROID.md fix-list ("nomor sitasi jadi [n] dan bukan [Sumber n]"): a
// verbose "[Sumber n]" spelling LLM-1 copied from an older prompt style is
// normalized to the plain "[n]" form — both when renumbering and when
// stripping the markers.
func TestSumberLabelNormalizedToPlainMarker(t *testing.T) {
	if got := normalizeSumberLabels("Lihat [Sumber 2] dan [Sumber 1, 3] ya."); got != "Lihat [2] dan [1, 3] ya." {
		t.Fatalf("normalizeSumberLabels() = %q", got)
	}

	chunks := []VectorResult{
		chunkResult(nextTestID(), 12, "Bab IV", "Pasal 8", "a", 0.82),
		chunkResult(nextTestID(), 15, "Bab V", "Pasal 2", "b", 0.77),
	}
	_, sourceMap := buildCitations(chunks, nil, "", "")

	if got := renumberCitationMarkers("Lihat [Sumber 1-2] ya.", sourceMap, 2); got != "Lihat [1, 2] ya." {
		t.Fatalf("renumber must normalize [Sumber n] first, got %q", got)
	}
	if got := stripCitationMarkers("Cek [Sumber 2] ya.", 2); got != "Cek ya." {
		t.Fatalf("strip must normalize [Sumber n] first, got %q", got)
	}
}

// DROID.md fix-list terbaru: an answer that already comes from an AKTIF
// FAQ ships WITHOUT citations ("menurut aturan faq status aktif" —
// PERLU_TINJAUAN dropped from the rule) — the FAQ text lives in the chat
// bubble, the [n] markers copied from the document sources are stripped,
// and the discussed category stays anchored for the history title. An
// answer supported by PERLU_TINJAUAN FAQs only KEEPS its document
// citations (the chunks cross-check the under-review knowledge).
// Document-only answers above the threshold keep their citations; a
// keyword-rescued match answers without citations.
func TestFinalizeAnswerCitationsFaqAnswerNeedsNoCitations(t *testing.T) {
	documentID := nextTestID()
	anchor := nextTestID()

	chunk := chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Klaim kesehatan wajib menyertakan kuitansi asli.", 0.82)
	chunk.CategoryID = &anchor
	chunks := []VectorResult{chunk}

	activeFaq := FaqVectorResult{Faq: entity.Faq{Question: "Bagaimana prosedur klaim?", Status: entity.FaqActive, CategoryID: &anchor}, Score: 0.91}
	reviewFaq := FaqVectorResult{Faq: entity.Faq{Question: "Berapa batas pengajuan?", Status: entity.FaqNeedsReview, CategoryID: &anchor}, Score: 0.74}
	// The prompt numbers the document chunks only (FAQs are [FAQ]-labelled
	// without a number), so a 1-chunk context can only produce a [1] marker.
	answer := "Jawaban dari FAQ [1] sesuai dokumen."

	// AKTIF FAQ: no citations at all, markers stripped.
	text, citations, discussed := finalizeAnswerCitations(answer, chunks, []FaqVectorResult{activeFaq}, false, 0.91, 50, "Bagaimana prosedur klaim?")
	if len(citations) != 0 {
		t.Fatalf("AKTIF FAQ answer must carry no citations, got %d", len(citations))
	}
	if strings.Contains(text, "[1]") {
		t.Fatalf("AKTIF FAQ answer must strip citation markers, got %q", text)
	}
	if discussed == nil || *discussed != anchor {
		t.Fatalf("AKTIF FAQ answer must anchor the discussed category, got %v", discussed)
	}

	// PERLU_TINJAUAN FAQ (fix-list terbaru: tinjauan left the no-citation
	// rule): the document citations stay and the marker survives.
	text, citations, discussed = finalizeAnswerCitations(answer, chunks, []FaqVectorResult{reviewFaq}, false, 0.91, 50, "Bagaimana prosedur klaim?")
	if len(citations) != 1 || citations[0].SourceType != "document" {
		t.Fatalf("PERLU_TINJAUAN answer must keep its document citations, got %+v", citations)
	}
	if !strings.Contains(text, "[1]") {
		t.Fatalf("PERLU_TINJAUAN answer must keep its renumbered marker, got %q", text)
	}
	if discussed == nil || *discussed != anchor {
		t.Fatalf("PERLU_TINJAUAN answer must anchor the discussed category, got %v", discussed)
	}

	// Document-only answers above the threshold keep their citation and
	// the renumbered marker.
	text, citations, discussed = finalizeAnswerCitations("Jawaban dokumen [1].", chunks, nil, false, 0.82, 50, "pertanyaan dokumen")
	if len(citations) != 1 || citations[0].SourceType != "document" {
		t.Fatalf("document-only answer must cite the document, got %+v", citations)
	}
	if !strings.Contains(text, "[1]") {
		t.Fatalf("document answer must keep its renumbered marker, got %q", text)
	}
	if discussed == nil || *discussed != anchor {
		t.Fatalf("document answer must anchor the discussed category, got %v", discussed)
	}

	// A keyword-rescued chunk answers without citations or markers.
	text, citations, _ = finalizeAnswerCitations("Jawaban rescue [1].", chunks, nil, true, 0.5, 50, "pertanyaan rescue")
	if len(citations) != 0 || strings.Contains(text, "[1]") {
		t.Fatalf("rescued answer must ship without citations or markers, got %d citations and %q", len(citations), text)
	}

	// A below-threshold document match answers without citations too.
	text, citations, _ = finalizeAnswerCitations("Jawaban lemah [1].", chunks, nil, false, 0.4, 50, "pertanyaan lemah")
	if len(citations) != 0 || strings.Contains(text, "[1]") {
		t.Fatalf("below-threshold answer must ship without citations or markers, got %d citations and %q", len(citations), text)
	}
}

// DROID.md fix-list (sitasi takeout): the displayed citations come FROM the
// bot's response. When the answer's [n] markers cite only part of the built
// citations (even same-category ones off the discussion), the uncited
// citations are taken out before display and the markers renumbered.
func TestFinalizeAnswerCitationsTakesOutUncitedCitations(t *testing.T) {
	documentID := nextTestID()

	// Two paragraphs above the threshold, but the answer cites only [1].
	twoChunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Klaim kesehatan wajib menyertakan kuitansi asli.", 0.82),
		chunkResult(documentID, 15, "Bab V", "Pasal 2", "Cuti tahunan diberikan 12 hari.", 0.77),
	}
	text, citations, _ := finalizeAnswerCitations(
		"Jumlah cuti tahunan adalah paling sedikit **12 hari kerja** [1].", twoChunks, nil, false, 0.82, 50, "berapa jatah cuti tahunan?")
	if len(citations) != 1 {
		t.Fatalf("answer citing only [1] of 2 citations must ship 1 citation, got %d", len(citations))
	}
	if citations[0].PageNumber != 12 {
		t.Fatalf("the CITED citation must be kept, got page %d", citations[0].PageNumber)
	}
	if !strings.Contains(text, "[1]") || strings.Contains(text, "[1, 2]") {
		t.Fatalf("single-citation answer must keep exactly [1], got %q", text)
	}

	// Three paragraphs, the answer cites [1, 3] — the uncited second
	// citation is taken out and the marker renumbered to [1, 2].
	threeChunks := append(twoChunks, chunkResult(documentID, 20, "Bab VI", "Pasal 4", "Lembur maksimal 18 jam per pekan.", 0.75))
	text, citations, _ = finalizeAnswerCitations(
		"Cuti tahunan minimal 12 hari [1]. Lembur maksimal 18 jam per pekan [1, 3].", threeChunks, nil, false, 0.82, 50, "berapa cuti tahunan dan batas lembur?")
	if len(citations) != 2 {
		t.Fatalf("answer citing [1, 3] of 3 citations must ship 2 citations, got %d", len(citations))
	}
	if citations[0].PageNumber != 12 || citations[1].PageNumber != 20 {
		t.Fatalf("the CITED citations must be kept in order, got pages %d and %d",
			citations[0].PageNumber, citations[1].PageNumber)
	}
	if !strings.Contains(text, "[1, 2]") || strings.Contains(text, "[1, 3]") {
		t.Fatalf("markers must be renumbered to the taken-out list [1, 2], got %q", text)
	}
}

// docs/my_concern_part3.md §3.2 (C1, menggantikan aturan lama "satu chip
// per dokumen"): an answer WITHOUT any [n] marker narrows to the documents
// it actually NARRATES — a name-free reply ships the SINGLE strongest chip
// across documents (top-1 GLOBAL, citationNarrativeDocLimit = 1), a reply
// naming a document keeps that document, and an explicit semua/daftar
// request (documentEnumerate on the query) keeps every candidate.
func TestFinalizeAnswerCitationsNarrowsToOnePerDocumentWithoutMarkers(t *testing.T) {
	documentID := nextTestID()
	sameDoc := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 8", "Klaim kesehatan wajib menyertakan kuitansi asli.", 0.82),
		chunkResult(documentID, 15, "Bab V", "Pasal 2", "Cuti tahunan diberikan 12 hari.", 0.77),
	}

	text, citations, _ := finalizeAnswerCitations("Jawaban ringkas tanpa penanda nomor.", sameDoc, nil, false, 0.82, 50, "pertanyaan ringkas")
	if len(citations) != 1 {
		t.Fatalf("marker-free answer over one document must ship one chip, got %d", len(citations))
	}
	if citations[0].PageNumber != 12 {
		t.Fatalf("the strongest chip of the document must stay, got page %d", citations[0].PageNumber)
	}
	if strings.Contains(text, "[") {
		t.Fatalf("answer without markers must not gain any, got %q", text)
	}

	// Two documents, no markers, no narrated names → TOP-1 GLOBAL: only the
	// strongest chip ships (C1: default jumlah chip = 1).
	otherDoc := nextTestID()
	otherChunk := chunkResult(otherDoc, 30, "Bab I", "Pasal 1", "Izin sakit wajib surat dokter.", 0.79)
	otherChunk.DocumentTitle = "SOP Izin Sakit"
	multiDoc := append(append([]VectorResult{}, sameDoc...), otherChunk)
	_, citations, _ = finalizeAnswerCitations("Jawaban ringkas tanpa penanda nomor.", multiDoc, nil, false, 0.82, 50, "pertanyaan ringkas")
	if len(citations) != 1 {
		t.Fatalf("marker-free name-free answer must ship the single strongest chip, got %d", len(citations))
	}
	if citations[0].DocumentTitle != "Panduan Cuti" {
		t.Fatalf("the strongest chip (0.82) must win, got %+v", citations[0])
	}

	// The answer NARRATES one document by name (tanpa [n]) → hanya dokumen
	// yang disebut yang ikut (docs/my_concern_part3.md §3.2 baris 3).
	_, citations, _ = finalizeAnswerCitations("Menurut SOP Izin Sakit, izin sakit wajib surat dokter.", multiDoc, nil, false, 0.82, 50, "pertanyaan ringkas")
	if len(citations) != 1 || citations[0].DocumentTitle != "SOP Izin Sakit" {
		t.Fatalf("narrated document must be the one shipped, got %+v", citations)
	}

	// User eksplisit minta SEMUA (C2) → semua kandidat tetap ikut
	// (pencapaian per paragraf satu dokumen menyusul digabung oleh
	// mergeFileRequestCitations di jalur generate — di sini di level chip
	// buildCitations: 2 paragraf Panduan Cuti + 1 chip SOP Izin Sakit).
	_, citations, _ = finalizeAnswerCitations("Jawaban ringkas tanpa penanda nomor.", multiDoc, nil, false, 0.82, 50, "tampilkan semua dokumen terkait izin")
	if len(citations) != 3 {
		t.Fatalf("enumerate request must keep every candidate chip, got %d", len(citations))
	}
	titles := map[string]bool{}
	for _, citation := range citations {
		titles[citation.DocumentTitle] = true
	}
	if len(titles) != 2 {
		t.Fatalf("both documents must stay represented, got %+v", citations)
	}
}
