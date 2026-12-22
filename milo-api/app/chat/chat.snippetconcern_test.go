package chat

import (
	"context"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/milo-chatbot/milo-api/entity"
)

// docs/my_concern.md §3.3 (P1/P12): buildCitations kini memilih window
// kalimat yang mendukung jawaban, bukan 300 rune pertama chunk.
func TestBuildCitationsSnippetWindowSupportsAnswer(t *testing.T) {
	documentID := nextTestID()
	intro := "Pasal 14 menetapkan ketentuan umum kepegawaian yang berlaku bagi seluruh karyawan tetap maupun kontrak di lingkungan perusahaan. "
	supporting := "Pegawai tetap berhak atas cuti besar setelah 6 tahun masa kerja tanpa potongan gaji dan tanpa kehilangan jenjang kenaikan pangkatnya. "
	trailing := "Sisa cuti tahunan yang tidak diambil oleh pegawai hangus pada akhir tahun berjalan tanpa dapat diganti dengan uang."
	chunks := []VectorResult{
		chunkResult(documentID, 12, "Bab IV", "Pasal 14", intro+supporting+trailing, 0.82),
	}

	citations, _ := buildCitations(chunks, nil, "kapan cuti besar bisa diambil?", "cuti besar setelah 6 tahun masa kerja")

	if len(citations) != 1 {
		t.Fatalf("expected 1 citation, got %d", len(citations))
	}
	snippet := citations[0].Snippet
	if !strings.Contains(snippet, "cuti besar setelah 6 tahun") {
		t.Fatalf("snippet harus memuat kalimat penopang jawaban, got %q", snippet)
	}
	if strings.Contains(snippet, "ketentuan umum kepegawaian") {
		t.Fatalf("kalimat pengantar tidak boleh memakan anggaran snippet, got %q", snippet)
	}
}

// docs/my_concern.md §3.9 (P11): snippet membawa header lokasinya sendiri,
// kecuali kutipannya sudah dibuka label itu.
func TestPrefixSnippetHeader(t *testing.T) {
	if got, want := prefixSnippetHeader("Pegawai berhak atas cuti besar.", "Pasal 14 ayat (1)", "Bab IV"), "Pasal 14 ayat (1) — Pegawai berhak atas cuti besar."; got != want {
		t.Fatalf("header = %q, ingin %q", got, want)
	}
	if got := prefixSnippetHeader("Pasal 14 ayat (1) menetapkan cuti besar.", "Pasal 14 ayat (1)", "Bab IV"); got != "Pasal 14 ayat (1) menetapkan cuti besar." {
		t.Fatalf("kutipan yang sudah dibuka label tidak digandakan, got %q", got)
	}
	if got, want := prefixSnippetHeader("Ketentuan tanpa pasal.", "", "BAB II"), "BAB II — Ketentuan tanpa pasal."; got != want {
		t.Fatalf("fallback bab = %q, ingin %q", got, want)
	}
	if got := prefixSnippetHeader("Ketentuan polos.", "", ""); got != "Ketentuan polos." {
		t.Fatalf("dokumen tanpa label tetap polos, got %q", got)
	}
	if got := prefixSnippetHeader("", "Pasal 1", ""); got != "" {
		t.Fatalf("snippet kosong tetap kosong, got %q", got)
	}
}

// docs/my_concern.md §3.5 (P6) + DROID.md fix-list terbaru ("untuk snippet
// lebih baik gabungan antar masing-masing data snippets"): chip gabungan
// satu dokumen membawa snippets[] per posisi (teks + halaman + label) dan
// snippet string-nya adalah GABUNGAN kutipan semua baris — bukan baris
// pertama/terbaik saja.
func TestMergeCitationsByDocumentShipsSnippetList(t *testing.T) {
	citations := []CitationData{
		{SourceType: "document", DocumentTitle: "Peraturan Kepegawaian 2026", PageNumber: 3, Pasal: "Pasal 14 ayat (1)", Snippet: "snippet halaman 3", Score: 0.70, Location: "Hal. 3 Pasal 14 ayat (1)"},
		{SourceType: "document", DocumentTitle: "Peraturan Kepegawaian 2026", PageNumber: 12, Pasal: "Pasal 15", Snippet: "snippet halaman 12 terbaik", Score: 0.91, Location: "Hal. 12 Pasal 15"},
		{SourceType: "document", DocumentTitle: "Peraturan Kepegawaian 2026", PageNumber: 14, Pasal: "Pasal 17", Snippet: "snippet halaman 14", Score: 0.75, Location: "Hal. 14 Pasal 17"},
	}

	merged, remap := mergeCitationsByDocument(citations)

	if len(merged) != 1 {
		t.Fatalf("tiga baris satu dokumen menjadi satu chip, got %d", len(merged))
	}
	chip := merged[0]
	if len(chip.Snippets) != 3 {
		t.Fatalf("chip harus membawa 3 snippet posisi, got %d", len(chip.Snippets))
	}
	if chip.Snippets[0].Page != 3 || chip.Snippets[0].Label != "Pasal 14 ayat (1)" || chip.Snippets[0].Text != "snippet halaman 3" {
		t.Fatalf("snippet posisi pertama tidak utuh: %+v", chip.Snippets[0])
	}
	if chip.Snippets[2].Page != 14 || chip.Snippets[2].Label != "Pasal 17" {
		t.Fatalf("snippet posisi terakhir tidak utuh: %+v", chip.Snippets[2])
	}
	if want := "snippet halaman 3 … snippet halaman 12 terbaik … snippet halaman 14"; chip.Snippet != want {
		t.Fatalf("snippet string harus gabungan semua baris, got %q", chip.Snippet)
	}
	if chip.Score != 0.91 {
		t.Fatalf("skor chip = %v, ingin 0.91 (skor terbaik)", chip.Score)
	}
	if remap[1] != 1 || remap[2] != 1 || remap[3] != 1 {
		t.Fatalf("semua baris memetakan ke chip yang sama, got %v", remap)
	}

	// Single-row citation: no snippets[] needed — its own snippet says it.
	single, _ := mergeCitationsByDocument(citations[:1])
	if len(single) == 1 && single[0].Snippets != nil {
		t.Fatalf("baris tunggal tidak membutuhkan snippets[], got %+v", single[0].Snippets)
	}
}

// DROID.md fix-list terbaru (gabungan snippet): baris snippet kosong
// (legacy) dan kutipan duplikat dilipat keluar dari gabungan — urutan
// dipertahankan, pemisah ellipsis.
func TestJoinCitationSnippets(t *testing.T) {
	rows := []CitationData{
		{Snippet: "  kutipan pertama  "},
		{Snippet: ""},
		{Snippet: "kutipan kedua"},
		{Snippet: "kutipan pertama"}, // duplikat case-insensitive
	}
	if got, want := joinCitationSnippets(rows), "kutipan pertama … kutipan kedua"; got != want {
		t.Fatalf("joinCitationSnippets = %q, ingin %q", got, want)
	}
	if got := joinCitationSnippets([]CitationData{{Snippet: ""}, {Snippet: " "}}); got != "" {
		t.Fatalf("semua kosong = string kosong, got %q", got)
	}
	if got := joinCitationSnippets(nil); got != "" {
		t.Fatalf("tanpa baris = string kosong, got %q", got)
	}
}

// docs/my_concern.md §3.7 P10 (deep link): fragmen "#page=N" menempel pada
// URL presign; tanpa halaman/tanpa URL tidak ada fragmen.
func TestWithPageFragment(t *testing.T) {
	if got, want := withPageFragment("https://minio.local/bucket/doc.pdf?X-Amz-Signature=abc", 12), "https://minio.local/bucket/doc.pdf?X-Amz-Signature=abc#page=12"; got != want {
		t.Fatalf("withPageFragment = %q, ingin %q", got, want)
	}
	if got := withPageFragment("https://minio.local/bucket/doc.pdf", 0); got != "https://minio.local/bucket/doc.pdf" {
		t.Fatalf("halaman 0 tidak menempel fragmen, got %q", got)
	}
	if got := withPageFragment("", 12); got != "" {
		t.Fatalf("URL kosong tetap kosong, got %q", got)
	}
}

// docs/my_concern.md §3.6 (P7): sitasi FAQ lama dengan snippet beku kosong
// diisi jawaban FAQ terkini saat dibaca; baris ber-snippet tidak diubah.
func TestApplyFaqSnippet(t *testing.T) {
	faqID := nextTestID()
	answers := map[int64]string{faqID: "Pegawai mengajukan cuti besar paling lambat 30 hari sebelumnya melalui form SDM."}

	filled := citationToData(entity.MessageCitation{FaqID: &faqID, DocumentTitle: "Cuti besar?"})
	applyFaqSnippet(&filled, entity.MessageCitation{FaqID: &faqID}, answers)
	if !strings.Contains(filled.Snippet, "30 hari sebelumnya") {
		t.Fatalf("snippet FAQ harus terisi jawaban FAQ, got %q", filled.Snippet)
	}

	kept := citationToData(entity.MessageCitation{FaqID: &faqID, DocumentTitle: "Cuti besar?", Snippet: "jawaban lama"})
	applyFaqSnippet(&kept, entity.MessageCitation{FaqID: &faqID, Snippet: "jawaban lama"}, answers)
	if kept.Snippet != "jawaban lama" {
		t.Fatalf("snippet beku tidak boleh ditimpa, got %q", kept.Snippet)
	}

	document := citationToData(entity.MessageCitation{DocumentTitle: "Peraturan", Snippet: "kutipan"})
	applyFaqSnippet(&document, entity.MessageCitation{}, answers)
	if document.Snippet != "kutipan" {
		t.Fatalf("sitasi dokumen tidak tersentuh, got %q", document.Snippet)
	}

	missing := citationToData(entity.MessageCitation{FaqID: &faqID, DocumentTitle: "FAQ?"})
	applyFaqSnippet(&missing, entity.MessageCitation{FaqID: &faqID}, map[int64]string{})
	if missing.Snippet != "" {
		t.Fatalf("FAQ tanpa jawaban tersimpan tetap kosong, got %q", missing.Snippet)
	}
}

// DROID.md fix-list terbaru (detail chat — "sitasinya masih terpisah ...
// apabila dokumen sama maka digabung dan menggunakan snippets ... untuk
// snippet lebih baik gabungan antar masing-masing data snippets"): replay
// transkrip memutar baris message_citations SATU CHIP PER BARIS, lalu
// detail menggabungkan baris satu dokumen menjadi SATU chip — snippets[]
// per baris, snippet = gabungan kutipannya, dan marker [n] teks jawaban
// direnumber mengikuti chip baru.
func TestDetailReplayMergesSameDocumentRows(t *testing.T) {
	rows := []entity.MessageCitation{
		{DocumentTitle: "Peraturan Kepegawaian 2026", PageNumber: 3, Bab: "Bab IV", Pasal: "Pasal 14 ayat (1)", Snippet: "Cuti besar setelah 6 tahun masa kerja."},
		{DocumentTitle: "Peraturan Kepegawaian 2026", PageNumber: 12, Bab: "Bab IV", Pasal: "Pasal 15", Snippet: "Sisa cuti hangus akhir tahun."},
	}

	citations := make([]CitationData, 0, len(rows))
	for _, row := range rows {
		citations = append(citations, citationToData(row))
	}

	displayText, merged := mergeFileRequestCitations("Cuti besar diatur [1], sementara sisa cuti [2] hangus.", citations)

	if len(merged) != 1 {
		t.Fatalf("baris satu dokumen harus menjadi satu chip, got %d", len(merged))
	}
	chip := merged[0]
	if len(chip.Snippets) != 2 {
		t.Fatalf("chip harus membawa snippet per baris, got %d", len(chip.Snippets))
	}
	if chip.Snippets[0].Page != 3 || chip.Snippets[0].Label != "Pasal 14 ayat (1)" {
		t.Fatalf("snippet baris pertama tidak utuh: %+v", chip.Snippets[0])
	}
	if want := "Cuti besar setelah 6 tahun masa kerja. … Sisa cuti hangus akhir tahun."; chip.Snippet != want {
		t.Fatalf("snippet = gabungan kutipan baris, got %q", chip.Snippet)
	}
	if want := "Hal. 3 dan 12 Bab IV Pasal 14 ayat (1), Pasal 15"; chip.Location != want {
		t.Fatalf("location = gabungan posisi baris, got %q", chip.Location)
	}
	if want := "Cuti besar diatur [1], sementara sisa cuti [1] hangus."; displayText != want {
		t.Fatalf("marker [n] harus mengikuti chip gabungan, got %q", displayText)
	}
}

// DROID.md fix-list terbaru ("sama seperti send message"): giliran RAG
// biasa (ber-marker [n]) kini juga menggabungkan chip dokumen yang sama —
// teks direnumber ke posisi gabungan, baris PRE-MERGE yang dibekukan, dan
// replay detail menggabungkan ulang menjadi chip + teks yang PERSIS sama
// dengan pengiriman live.
func TestRagAnswerMergeFreezeReplayCycle(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	unmerged := []CitationData{
		{SourceType: "document", SourceID: "901", DocumentTitle: "Peraturan Kepegawaian 2026", PageNumber: 3, Bab: "Bab IV", Pasal: "Pasal 14 ayat (1)", Snippet: "Cuti besar setelah 6 tahun masa kerja.", Score: 0.82, Location: "Hal. 3 Bab IV Pasal 14 ayat (1)"},
		{SourceType: "document", SourceID: "902", DocumentTitle: "Peraturan Kepegawaian 2026", PageNumber: 12, Bab: "Bab IV", Pasal: "Pasal 15", Snippet: "Sisa cuti hangus akhir tahun.", Score: 0.75, Location: "Hal. 12 Bab IV Pasal 15"},
	}

	// Live (ekor generateAnswer): merge + renumber marker teks.
	liveText, liveCitations := mergeFileRequestCitations("Cuti besar diatur [1], sementara sisa cuti [2] hangus.", unmerged)
	if len(liveCitations) != 1 || liveCitations[0].Snippets == nil || len(liveCitations[0].Snippets) != 2 {
		t.Fatalf("live harus satu chip gabungan ber-snippets[], got %+v", liveCitations)
	}

	// Freeze PRE-MERGE (kontrak ekor generate yang baru) + replay detail.
	rows := u.toCitations(nextTestID(), cachedAnswer{Citations: liveCitations, FreezeCitations: unmerged}, "test-session", "TEST")
	if len(rows) != 2 {
		t.Fatalf("freeze harus mempertahankan baris pre-merge, got %d baris", len(rows))
	}
	replayed := make([]CitationData, 0, len(rows))
	for _, row := range rows {
		replayed = append(replayed, citationToData(row))
	}
	displayText, merged := mergeFileRequestCitations(liveText, replayed)

	if len(merged) != 1 {
		t.Fatalf("replay harus satu chip, got %d", len(merged))
	}
	if merged[0].Snippet != liveCitations[0].Snippet || merged[0].Location != liveCitations[0].Location {
		t.Fatalf("chip replay harus identik dengan live, got %+v vs %+v", merged[0], liveCitations[0])
	}
	if len(merged[0].Snippets) != 2 || merged[0].Snippets[0].Page != 3 || merged[0].Snippets[1].Page != 12 {
		t.Fatalf("snippets[] replay utuh: %+v", merged[0].Snippets)
	}
	if displayText != liveText {
		t.Fatalf("teks replay = %q, ingin identik dengan live %q", displayText, liveText)
	}
}

// docs/my_concern.md §3.7 (P9): presignCitations jujur soal ketersediaan
// tautan dan menempel deep link halaman — penyimpanan tidak aktif pun
// (public pass-through) tetap melaporkan url_available.
func TestPresignCitationsReportsAvailability(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	citations := []CitationData{
		{SourceType: "document", DocumentTitle: "Peraturan", URL: "https://res.cloudinary.com/demo/peraturan.pdf", PageNumber: 7},
		{SourceType: "document", DocumentTitle: "Tanpa tautan"},
	}

	resolved := u.presignCitations(context.Background(), citations, "test-session", "TEST")

	if resolved[0].URLAvailable != true {
		t.Fatalf("tautan publik harus url_available=true, got %v (url %q)", resolved[0].URLAvailable, resolved[0].URL)
	}
	if !strings.HasSuffix(resolved[0].URL, "#page=7") {
		t.Fatalf("tautan harus membawa deep link halaman, got %q", resolved[0].URL)
	}
	if resolved[0].URLExpiresAt != "" {
		t.Fatalf("tautan permanen tidak membawa url_expires_at, got %q", resolved[0].URLExpiresAt)
	}
	if resolved[1].URLAvailable != false {
		t.Fatalf("tanpa tautan harus url_available=false, got %v", resolved[1].URLAvailable)
	}
}
