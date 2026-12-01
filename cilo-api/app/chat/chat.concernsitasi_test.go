package chat

import (
	"strings"
	"testing"
)

// docs/my_concern_sitasi.md Langkah 5 (kasus versi): parseVersionKey orders
// the common version label shapes numerically — "v1.10" > "v1.9" (bukan
// leksikografis), "v1" < "v1.2", tahun 2026 > 2019, label tanpa angka tidak
// sebanding.
func TestParseVersionKey(t *testing.T) {
	cases := []struct {
		version string
		key     versionKey
		ok      bool
	}{
		{"v1", versionKey{1}, true},
		{"V1 ", versionKey{1}, true},
		{"v1.2", versionKey{1, 2}, true},
		{"v1.10", versionKey{1, 10}, true},
		{"2019", versionKey{2019}, true},
		{"2026-01", versionKey{2026, 1}, true},
		{"v2 - 2026-01-15", versionKey{2, 2026, 1, 15}, true},
		{"final", versionKey{}, false},
		{"", versionKey{}, false},
	}
	for _, testCase := range cases {
		key, ok := parseVersionKey(testCase.version)
		if ok != testCase.ok || key != testCase.key {
			t.Errorf("parseVersionKey(%q) = %v, %v; ingin %v, %v", testCase.version, key, ok, testCase.key, testCase.ok)
		}
	}
	if compareVersionKeys(versionKey{1}, versionKey{0}) <= 0 {
		t.Error("versionKey harus terurut numerik")
	}
	if compareVersionKeys(versionKey{1, 10}, versionKey{1, 9}) <= 0 {
		t.Error("v1.10 harus LEBIH BARU dari v1.9 (numerik, bukan leksikografis)")
	}
	if compareVersionKeys(versionKey{1}, versionKey{1, 2}) >= 0 {
		t.Error("v1 harus LEBIH LAMA dari v1.2")
	}
}

// docs/my_concern_sitasi.md Langkah 5: per judul, hanya chunk VERSI
// TERBARU yang lolos — chunk versi lama masuk pool superseded; dokumen
// berbeda judul tidak saling menyingkirkan; judul kosong tidak digabung.
func TestPreferLatestVersions(t *testing.T) {
	sopID := nextTestID()
	oldID := nextTestID()
	latest, superseded := preferLatestVersions([]VectorResult{
		{ID: nextTestID(), DocumentID: sopID, DocumentTitle: "SOP Cuti", DocumentVersion: "v2", Content: "baru", Score: 0.70},
		{ID: nextTestID(), DocumentID: oldID, DocumentTitle: "SOP Cuti", DocumentVersion: "v1", Content: "lama", Score: 0.80},
		{ID: nextTestID(), DocumentID: nextTestID(), DocumentTitle: "Panduan Izin", DocumentVersion: "v1", Content: "izin", Score: 0.60},
	})
	if len(latest) != 2 || len(superseded) != 1 {
		t.Fatalf("dua judul = dua kandidat terbaru + satu superseded, got %d/%d", len(latest), len(superseded))
	}
	if latest[0].DocumentVersion != "v2" {
		t.Fatalf("versi terbaru harus menang meski skornya lebih rendah, got %s", latest[0].DocumentVersion)
	}
	if superseded[0].DocumentVersion != "v1" {
		t.Fatalf("chunk versi lama masuk pool superseded, got %s", superseded[0].DocumentVersion)
	}

	// Judul sama versi sama (re-upload) → id dokumen (created_at proxy)
	// yang memutuskan.
	sameTitle := nextTestID()
	latest, superseded = preferLatestVersions([]VectorResult{
		{ID: nextTestID(), DocumentID: sameTitle, DocumentTitle: "Nota Dinas", DocumentVersion: "v1", Content: "lama", Score: 0.9},
		{ID: nextTestID(), DocumentID: nextTestID(), DocumentTitle: "Nota Dinas", DocumentVersion: "v1", Content: "baru", Score: 0.8},
	})
	if len(latest) != 1 || len(superseded) != 1 || latest[0].Content != "baru" {
		t.Fatalf("versi sama → dokumen ter-ingest menang, got latest=%+v superseded=%d", latest, len(superseded))
	}

	// Judul kosong tidak pernah digabungkan dengan sesamanya.
	latest, superseded = preferLatestVersions([]VectorResult{
		{ID: nextTestID(), DocumentTitle: "", DocumentVersion: "v1", Content: "a", Score: 0.9},
		{ID: nextTestID(), DocumentTitle: "", DocumentVersion: "v2", Content: "b", Score: 0.8},
	})
	if len(latest) != 2 || len(superseded) != 0 {
		t.Fatalf("chunk tanpa judul tidak boleh digabung, got %d/%d", len(latest), len(superseded))
	}
}

// docs/my_concern_sitasi.md Langkah 1 (celah 2): chunk yang disuntikkan
// ensureNonAnchorChunks ditandai ContextOnly — bahan bacaan, bukan sumber
// yang boleh disitasi.
func TestEnsureNonAnchorChunksMarksInjectedContextOnly(t *testing.T) {
	anchor := nextTestID()
	other := nextTestID()
	categoryOf := func(id int64) *int64 { return &id }

	chunks := []VectorResult{}
	for i := 0; i < contextChunkLimit; i++ {
		chunk := chunkResult(nextTestID(), 10+i, "Bab I", "Pasal 1", "anchor", 0.95)
		chunk.CategoryID = categoryOf(anchor)
		chunks = append(chunks, chunk)
	}
	strongA := chunkResult(nextTestID(), 20, "Bab II", "Pasal 2", "lintas a", 0.90)
	strongA.CategoryID = categoryOf(other)
	strongB := chunkResult(nextTestID(), 21, "Bab III", "Pasal 3", "lintas b", 0.88)
	strongB.CategoryID = categoryOf(other)
	gated := append(chunks, strongA, strongB)

	selected := ensureNonAnchorChunks(chunks, gated, categoryOf(anchor), 50)
	marked := 0
	for _, chunk := range selected {
		if chunk.ContextOnly {
			marked++
		}
	}
	if marked != 2 {
		t.Fatalf("dua chunk non-anchor yang disuntikkan harus ContextOnly, got %d of %d", marked, len(selected))
	}
}

// docs/my_concern_sitasi.md Langkah 1: chunk ContextOnly tampil di prompt
// dengan label [konteks tambahan] TANPA nomor, dan penomoran [n] hanya
// dihitung atas chunk yang boleh disitasi (buildCitations sejajar).
func TestBuildPromptContextOnlyUnnumbered(t *testing.T) {
	chunks := []VectorResult{
		chunkResult(nextTestID(), 5, "Bab I", "Pasal 1", "utama", 0.9),
		{ID: nextTestID(), DocumentID: nextTestID(), DocumentTitle: "Laporan Tahunan", PageNumber: 2, Content: "penumpang", ContextOnly: true},
		chunkResult(nextTestID(), 7, "Bab II", "Pasal 2", "utama dua", 0.85),
	}

	prompt := buildPrompt("berapa cuti?", chunks, nil, "", "", 0.75)
	if !strings.Contains(prompt, "[konteks tambahan] Laporan Tahunan") {
		t.Fatalf("chunk ContextOnly harus berlabel [konteks tambahan], got %q", prompt)
	}
	if strings.Contains(prompt, "[3]") {
		t.Fatalf("chunk ContextOnly tidak boleh mendapat nomor, got %q", prompt)
	}
	if !strings.Contains(prompt, "[1] Panduan Cuti") || !strings.Contains(prompt, "[2] Panduan Cuti") {
		t.Fatalf("chunk sitasi harus bernomor [1] dan [2], got %q", prompt)
	}

	// Penomoran buildCitations harus sejajar: dua sitasi, sourceMap tanpa
	// entri untuk chunk ContextOnly.
	citations, sourceMap := buildCitations(chunks, nil, "berapa cuti?", "jawaban")
	if len(citations) != 2 {
		t.Fatalf("chunk ContextOnly tidak boleh menjadi sitasi, got %d", len(citations))
	}
	if len(sourceMap) != 2 {
		t.Fatalf("sourceMap hanya memuat sumber bernomor, got %v", sourceMap)
	}
}

// docs/my_concern_sitasi.md Langkah 4 (kasus versi): dua versi dokumen
// yang sama TETAP dua chip terpisah — tidak dilebur jadi satu chip campuran.
func TestMergeCitationsByDocumentSeparatesVersions(t *testing.T) {
	citations := []CitationData{
		{DocumentTitle: "SOP Cuti", DocumentVersion: "v1", PageNumber: 3, Bab: "Bab I", Pasal: "Pasal 1", Snippet: "v1 sini", Score: 0.7},
		{DocumentTitle: "SOP Cuti", DocumentVersion: "v2", PageNumber: 9, Bab: "Bab II", Pasal: "Pasal 4", Snippet: "v2 sini", Score: 0.8},
		{DocumentTitle: "Panduan Izin", DocumentVersion: "v1", PageNumber: 2, Snippet: "izin", Score: 0.6},
	}

	merged, remap := mergeCitationsByDocument(citations)
	if len(merged) != 3 {
		t.Fatalf("dua versi + satu dokumen lain = 3 chip, got %d", len(merged))
	}
	if merged[0].DocumentVersion != "v1" || merged[1].DocumentVersion != "v2" {
		t.Fatalf("chip v1 dan v2 tetap terpisah, got %+v", merged)
	}
	if remap[1] != 1 || remap[2] != 2 || remap[3] != 3 {
		t.Fatalf("remap identitas untuk tiga chip berbeda, got %v", remap)
	}
}

// docs/my_concern_sitasi.md Langkah 4: narasi permintaan berkas menyertakan
// versi hanya bila judul itu memang muncul dengan lebih dari satu versi.
func TestFileCitationNarrativeVersionLabels(t *testing.T) {
	single := []CitationData{{DocumentTitle: "SOP Cuti", DocumentVersion: "v2", Location: "Hal. 9"}}
	if strings.Contains(fileCitationNarrative(single), "v2") {
		t.Fatalf("versi tunggal tidak perlu disebut, got %q", fileCitationNarrative(single))
	}
	dual := []CitationData{
		{DocumentTitle: "SOP Cuti", DocumentVersion: "v1", Location: "Hal. 3"},
		{DocumentTitle: "SOP Cuti", DocumentVersion: "v2", Location: "Hal. 9"},
	}
	narrative := fileCitationNarrative(dual)
	if !strings.Contains(narrative, "SOP Cuti, v1") || !strings.Contains(narrative, "SOP Cuti, v2") {
		t.Fatalf("narasi harus membedakan dua versi, got %q", narrative)
	}
}

// docs/my_concern_sitasi.md Langkah 3 (celah 3): replay permintaan berkas
// hanya mengirim dokumen yang DISITASI teks pesan sebelumnya — penanda [n]
// memilih CHIP (posisi gabungan), dan SEMUA baris chip terpilih ikut agar
// location gabungannya utuh; teks tanpa penanda jatuh ke chip terkuat per
// dokumen (versi duplikat dirapatkan).
func TestResolveReferencedCitations(t *testing.T) {
	rows := []CitationData{
		{DocumentTitle: "SOP Cuti", DocumentVersion: "v1", PageNumber: 3, Snippet: "baris 1", Score: 0.8},
		{DocumentTitle: "SOP Cuti", DocumentVersion: "v1", PageNumber: 5, Snippet: "baris 2", Score: 0.7},
		{DocumentTitle: "Laporan Tahunan", DocumentVersion: "v1", PageNumber: 11, Snippet: "laporan", Score: 0.6},
	}

	// Marker "[1]" = chip dokumen pertama → dua baris SOP Cuti ikut,
	// Laporan Tahunan tidak dikirim lagi.
	kept := resolveReferencedCitations("Jawaban soal cuti [1].", rows)
	if len(kept) != 2 || kept[0].DocumentTitle != "SOP Cuti" || kept[1].DocumentTitle != "SOP Cuti" {
		t.Fatalf("marker [1] harus mempertahankan seluruh baris dokumen pertama, got %+v", kept)
	}

	// Marker dua chip → semua baris.
	kept = resolveReferencedCitations("Kombinasi [1, 2].", rows)
	if len(kept) != 3 {
		t.Fatalf("marker [1, 2] harus mempertahankan semua baris, got %+v", kept)
	}

	// Teks tanpa penanda + dua versi dokumen sama → chip TERKUAT per
	// dokumen (v2 skornya lebih tinggi → v1 gugur).
	versioned := append(append([]CitationData{}, rows...),
		CitationData{DocumentTitle: "SOP Cuti", DocumentVersion: "v2", PageNumber: 20, Snippet: "versi baru", Score: 0.9},
	)
	kept = resolveReferencedCitations("Menurut SOP Cuti, demikian.", versioned)
	titles := map[string]int{}
	for _, row := range kept {
		titles[row.DocumentTitle+"\x00"+row.DocumentVersion]++
	}
	if titles["SOP Cuti\x00v1"] != 0 || titles["SOP Cuti\x00v2"] != 1 || titles["Laporan Tahunan\x00v1"] != 1 {
		t.Fatalf("tanpa penanda: satu versi terkuat per dokumen, got %+v", titles)
	}

	// Penanda di luar jangkauan tidak boleh mengosongkan hasil.
	kept = resolveReferencedCitations("kenapa [2026] begitu", rows)
	if len(kept) == 0 {
		t.Fatal("hasil resolve tidak boleh kosong")
	}
}
