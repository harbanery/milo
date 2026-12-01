package chat

import (
	"strings"
	"testing"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// docs/my_concern.md §3.5/§4.2.5 (fix-list terbaru: "satu pertanyaan → satu
// jawaban lengkap & mencapai target akurasi"): ambang adaptif — kandidat
// peringkat 2-5 yang sedikit di bawah ambang tetap ikut saat top retrieval
// sendiri dekat ambang; kandidat lemah tidak pernah lolos.
func TestSelectRetrievalAdaptiveWindowAdmitsNearMisses(t *testing.T) {
	// top 0.55, second 0.47 — threshold 50: 0.47 biasanya terbuang, kini
	// ikut (effective = min(50, 55-8) = 47).
	chunks := []VectorResult{
		chunkResult(nextTestID(), 3, "Bab I", "Pasal 1", "top", 0.55),
		chunkResult(nextTestID(), 4, "Bab I", "Pasal 2", "near miss", 0.47),
		chunkResult(nextTestID(), 5, "Bab I", "Pasal 3", "jauh di bawah", 0.20),
	}
	selected, _ := selectRetrieval(chunks, nil, 50)
	if len(selected) != 2 {
		t.Fatalf("near-miss chunk harus ikut lewat jendela relatif, got %d: %+v", len(selected), selected)
	}
	if selected[1].Content != "near miss" {
		t.Fatalf("chunk 0.47 harus lolos ambang adaptif, got %+v", selected)
	}
}

// Lantai absolut (minimumRetrievalScore): saat seluruh retrieval lemah,
// jendela relatif tidak menyeret kandidat di bawah 35 masuk konteks —
// jalur fallback/keyword rescue tetap jujur.
func TestSelectRetrievalAdaptiveFloorBlocksJunk(t *testing.T) {
	chunks := []VectorResult{
		chunkResult(nextTestID(), 3, "Bab I", "Pasal 1", "lemah", 0.34),
	}
	selected, _ := selectRetrieval(chunks, nil, 50)
	if len(selected) != 0 {
		t.Fatalf("chunk 0.34 tidak boleh lolos lantai 35, got %d", len(selected))
	}
}

// docs/my_concern.md §3.3: minimal 2 chunk non-anchor yang lolos ambang
// absolut dijamin ikut konteks meski soft bias menenggelamkannya.
func TestSelectRetrievalGuaranteesStrongNonAnchorChunks(t *testing.T) {
	anchor := nextTestID()
	other := nextTestID()
	categoryOf := func(id int64) *int64 { return &id }

	// 6 chunk anchor mengisi seluruh anggaran konteks, 2 chunk non-anchor
	// kuat (≥ ambang absolut) harus tetap mendapat tempat.
	chunks := []VectorResult{}
	for i := 0; i < contextChunkLimit; i++ {
		chunk := chunkResult(nextTestID(), 10+i, "Bab I", "Pasal 1", "anchor", 0.70)
		chunk.CategoryID = categoryOf(anchor)
		chunks = append(chunks, chunk)
	}
	strongA := chunkResult(nextTestID(), 20, "Bab II", "Pasal 2", "lintas a", 0.90)
	strongA.CategoryID = categoryOf(other)
	strongB := chunkResult(nextTestID(), 21, "Bab II", "Pasal 3", "lintas b", 0.88)
	strongB.CategoryID = categoryOf(other)
	chunks = append(chunks, strongA, strongB)

	selected, _ := selectRetrieval(chunks, nil, 50)
	if len(selected) > contextChunkLimit {
		t.Fatalf("anggaran konteks tidak boleh dilampaui, got %d", len(selected))
	}
	count := 0
	for _, chunk := range selected {
		if chunk.CategoryID != nil && *chunk.CategoryID == other {
			count++
		}
	}
	if count < 2 {
		t.Fatalf("minimal 2 chunk non-anchor kuat harus ikut, got %d: %+v", count, selected)
	}
}

// docs/my_concern.md §3.4 (pasal-level stitching): chunk satu dokumen yang
// berbagi pasal ditempatkan BERSEBELAHAN di prompt (stabil menurut
// kemunculan pertama) supaya LLM-1 membaca pasalnya utuh.
func TestGroupChunksByPasalContiguous(t *testing.T) {
	documentID := nextTestID()
	other := nextTestID()
	chunks := []VectorResult{
		chunkResult(documentID, 1, "Bab I", "Pasal 1", "a", 0.9),
		chunkResult(other, 1, "Bab I", "Pasal 1", "x", 0.85),
		chunkResult(documentID, 2, "Bab I", "Pasal 1", "b", 0.8),
		chunkResult(documentID, 3, "Bab I", "Pasal 5", "c", 0.75),
	}

	grouped := groupChunksByPasal(chunks)

	if grouped[0].Content != "a" || grouped[1].Content != "b" {
		t.Fatalf("chunk ber-pasal sama harus bersebelahan, got %+v", grouped)
	}
	seenX, seenC := false, false
	for _, chunk := range grouped {
		if chunk.Content == "x" {
			seenX = true
		}
		if chunk.Content == "c" {
			seenC = true
		}
	}
	if !seenX || !seenC {
		t.Fatalf("tidak ada chunk yang hilang saat pengelompokan, got %+v", grouped)
	}
}

// docs/my_concern.md §3.1 (riwayat masuk prompt): blok riwayat ditempatkan
// setelah pertanyaan, jelas dipisah dari konteks dokumen, dan dilarang
// menjadi sumber jawaban.
func TestBuildPromptRendersHistoryBlock(t *testing.T) {
	chunks := []VectorResult{chunkResult(nextTestID(), 3, "Bab I", "Pasal 1", "isi", 0.8)}
	history := "Riwayat percakapan terakhir (hanya untuk memahami rujukan pertanyaan seperti \"yang tadi\"/\"batasnya\" — BUKAN sumber jawaban, jangan mengutipnya):\nPengguna: berapa jatah cuti tahunan?\nCilo: 12 hari kerja."

	prompt := buildPrompt("kalau yang tadi gimana batasnya?", chunks, nil, "", history)

	questionAt := strings.Index(prompt, "Pertanyaan: kalau yang tadi gimana batasnya?")
	historyAt := strings.Index(prompt, "Riwayat percakapan terakhir")
	contextAt := strings.Index(prompt, "Konteks:")
	if questionAt == -1 || historyAt == -1 || contextAt == -1 || questionAt > historyAt || historyAt > contextAt {
		t.Fatalf("layout harus pertanyaan -> riwayat -> konteks, got %q", prompt)
	}
	if !strings.Contains(prompt, "BUKAN sumber jawaban") {
		t.Fatalf("riwayat harus dilarang menjadi sumber jawaban, got %q", prompt)
	}
}

// docs/my_concern.md §3.10 + docs/my_concern_answer.md Langkah 2: hanya
// jawaban terjawab non-klarifikasi bermutu yang boleh masuk cache global —
// penolakan/ask tidak di-cache, dan kini juga jawaban non-RAG, rendah
// confidence, tanpa dukungan sumber (sitasi/FAQ), atau ber-kartu kontak.
func TestCacheableAnswer(t *testing.T) {
	admitted := cachedAnswer{
		Answered:   true,
		IsAsk:      false,
		Source:     entity.SourceRAG,
		Confidence: 0.9,
		Citations:  []CitationData{{DocumentTitle: "SOP Cuti"}},
	}
	if ok, reason := cacheableAnswer(admitted); !ok {
		t.Errorf("jawaban terjawab bermutu harus bisa di-cache, reason %q", reason)
	}
	faqBacked := admitted
	faqBacked.Citations = nil
	faqBacked.FaqBacked = true
	if ok, reason := cacheableAnswer(faqBacked); !ok {
		t.Errorf("jawaban ber-basis FAQ AKTIF tetap layak di-cache, reason %q", reason)
	}
	if ok, _ := cacheableAnswer(cachedAnswer{Answered: false, IsAsk: false}); ok {
		t.Error("penolakan tidak boleh di-cache (diputar ulang ke percakapan lain)")
	}
	if ok, _ := cacheableAnswer(cachedAnswer{Answered: true, IsAsk: true}); ok {
		t.Error("jawaban klarifikasi tidak boleh di-cache")
	}
	if ok, reason := cacheableAnswer(cachedAnswer{Answered: true, Source: entity.SourceCache, Confidence: 0.9, Citations: []CitationData{{}}}); ok {
		t.Errorf("jawaban non-RAG tidak boleh di-cache, reason %q", reason)
	}
	low := admitted
	low.Confidence = 0.5
	if ok, reason := cacheableAnswer(low); ok {
		t.Errorf("jawaban confidence rendah tidak boleh di-cache, reason %q", reason)
	}
	if lowReason := reasonOf(low); lowReason != "low-confidence" {
		t.Errorf("alasan penolakan = %q, ingin low-confidence", lowReason)
	}
	unsupported := admitted
	unsupported.Citations = nil
	if ok, reason := cacheableAnswer(unsupported); ok {
		t.Errorf("jawaban tanpa dukungan sumber tidak boleh di-cache, reason %q", reason)
	}
	withCard := admitted
	withCard.ContactCard = &ContactCardData{CategoryName: "HC"}
	if ok, reason := cacheableAnswer(withCard); ok {
		t.Errorf("jawaban ber-kartu kontak tidak boleh di-cache, reason %q", reason)
	}
}

// reasonOf is the test-side shortcut of the admission refusal reason.
func reasonOf(answer cachedAnswer) string {
	ok, reason := cacheableAnswer(answer)
	if ok {
		return ""
	}
	return reason
}

// docs/my_concern.md §4.4 aturan 4/5: deteksi balasan klarifikasi kalimat
// dan pengulangan pertanyaan.
func TestClarificationReplyDetection(t *testing.T) {
	replies := []string{
		"maksud saya yang untuk karyawan kontrak",
		"yang untuk cuti tahunan",
		"kalau untuk karyawan kontrak",
	}
	for _, message := range replies {
		if !isClarificationReply(message) {
			t.Errorf("isClarificationReply(%q) = false, ingin true", message)
		}
	}

	fresh := []string{
		"berapa gaji tahunan?",
		"bagaimana cara mengajukan cuti",
		"apakah ada batas usia",
		"tolong jelaskan peraturan lembur",
		"pertanyaan baru yang cukup panjang sekali dan jelas bukan jawaban klarifikasi",
	}
	for _, message := range fresh {
		if isClarificationReply(message) {
			t.Errorf("isClarificationReply(%q) = true, ingin false (pertanyaan baru)", message)
		}
	}

	if !sameQuestion("Berapa jatah cuti tahunan?", "berapa jatah cuti  tahunan?") {
		t.Error("sameQuestion harus mencocokkan normalisasi spasi/huruf")
	}
	if sameQuestion("berapa cuti tahunan?", "berapa cuti melahirkan?") {
		t.Error("pertanyaan berbeda tidak boleh dianggap pengulangan")
	}
}

// flagInstruction kini meminta jawaban parsial menyertai klarifikasi
// (docs/my_concern.md §4.4 aturan 6) dan anggaran token dinaikkan ke 2048.
func TestConcernInstructionAndBudget(t *testing.T) {
	if !strings.Contains(flagInstruction, "sampaikan DULU bagian jawaban yang SUDAH pasti") {
		t.Error("flagInstruction harus meminta jawaban parsial menyertai klarifikasi")
	}
	if answerMaxOutputTokens != 2048 {
		t.Errorf("answerMaxOutputTokens = %d, ingin 2048", answerMaxOutputTokens)
	}
	if contextChunkLimit != 6 {
		t.Errorf("contextChunkLimit = %d, ingin 6 (anggaran konteks my_concern §3.4)", contextChunkLimit)
	}
}
