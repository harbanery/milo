package helper

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"
)

// docs/my_concern.md §3.3 (P1): the snippet window must quote the sentence
// that SUPPORTS the answer — when the budget only fits the answering
// sentence plus one neighbour, the unrelated opening sentence is dropped.
func TestSnippetWindowPicksSupportingSentence(t *testing.T) {
	intro := "Pasal 14 menetapkan ketentuan umum kepegawaian yang berlaku bagi seluruh karyawan tetap maupun kontrak di lingkungan perusahaan. "
	supporting := "Pegawai tetap berhak atas cuti besar setelah 6 tahun masa kerja tanpa potongan gaji dan tanpa kehilangan jenjang kenaikan pangkatnya. "
	trailing := "Sisa cuti tahunan yang tidak diambil oleh pegawai hangus pada akhir tahun berjalan tanpa dapat diganti dengan uang."
	chunk := intro + supporting + trailing

	snippet := SnippetWindow(chunk, "kapan cuti besar bisa diambil?", "cuti besar setelah 6 tahun masa kerja", CitationSnippetMaxRunes)

	if !strings.Contains(snippet, "cuti besar setelah 6 tahun") {
		t.Fatalf("snippet harus memuat kalimat yang menjawab, got %q", snippet)
	}
	if strings.Contains(snippet, "ketentuan umum kepegawaian") {
		t.Fatalf("kalimat pengantar tidak boleh memakan anggaran snippet, got %q", snippet)
	}
}

// docs/my_concern.md §3.3 (P2): a chunk that opens on a mid-sentence
// fragment (legacy overlap ingest) must not leak the fragment into the
// snippet.
func TestSnippetWindowDropsLeadingFragment(t *testing.T) {
	chunk := "kerja, maka pegawai berhak atas cuti besar setelah 6 tahun masa kerja. " +
		"Batas pengajuan adalah 14 hari kerja sebelum cuti dimulai."

	snippet := SnippetWindow(chunk, "cuti besar", "setelah 6 tahun", CitationSnippetMaxRunes)

	if strings.HasPrefix(snippet, "kerja,") {
		t.Fatalf("fragmen kalimat tanpa subjek tidak boleh membuka snippet, got %q", snippet)
	}
}

// Empty query/answer: every sentence scores alike, so the window keeps the
// old behavior of quoting from the FRONT — only sentence-aligned.
func TestSnippetWindowEmptySignalsQuoteFromFront(t *testing.T) {
	chunk := "Kalimat pertama menjadi kutipan. Kalimat kedua menyusul bila anggaran cukup. Kalimat ketiga juga."

	snippet := SnippetWindow(chunk, "", "", CitationSnippetMaxRunes)

	if !strings.HasPrefix(snippet, "Kalimat pertama") {
		t.Fatalf("tanpa sinyal, snippet harus dibuka dari depan, got %q", snippet)
	}
}

// The window never exceeds the rune budget and always ends word-safe.
func TestSnippetWindowRespectsBudget(t *testing.T) {
	chunk := strings.Repeat("Kalimat kepegawaian yang cukup panjang untuk dihitung. ", 40)

	snippet := SnippetWindow(chunk, "kepegawaan", "kalimat kepegawaian", CitationSnippetMaxRunes)

	if runes := utf8.RuneCountInString(snippet); runes > CitationSnippetMaxRunes+1 {
		t.Fatalf("snippet = %d rune, ingin <= %d (+elipsis)", runes, CitationSnippetMaxRunes)
	}
}

// SplitSentences closes on . ; : ? ! followed by whitespace, keeps
// paragraph headings as their own units, and never splits "1.000" or
// "No.17".
func TestSplitSentencesBoundaries(t *testing.T) {
	text := "Pasal 8\n\nGaji pokok sebesar Rp1.000.000 dibayarkan tiap tanggal 28. " +
		"Batas pengajuan 14 hari; keterlambatan ditolak. Batas kedua: 30 hari."

	sentences := SplitSentences(text)
	if len(sentences) != 6 {
		t.Fatalf("sentences = %d, ingin 6 (heading + 5 unit .;:): %q", len(sentences), sentences)
	}
	if sentences[0] != "Pasal 8" {
		t.Fatalf("heading paragraf menjadi unit sendiri, got %q", sentences[0])
	}
	if !strings.HasPrefix(sentences[1], "Gaji pokok sebesar Rp1.000.000") {
		t.Fatalf("'1.000.000' tidak boleh terpotong sebagai akhir kalimat, got %q", sentences[1])
	}
}

// ChunkMeta.EmbedBody: the overlap context rides in the EMBED text only —
// the stored Content never opens on the previous chunk's fragment
// (docs/my_concern.md §3.2 rule 5).
func TestChunkEmbedBodyCarriesPrefixOnly(t *testing.T) {
	meta := ChunkMeta{
		Content:     "Pegawai tetap berhak atas cuti besar setelah 6 tahun masa kerja.",
		EmbedPrefix: "sebagaimana dimaksud pada Pasal 13, maka",
	}
	if got, want := meta.EmbedBody(), "sebagaimana dimaksud pada Pasal 13, maka Pegawai tetap berhak atas cuti besar setelah 6 tahun masa kerja."; got != want {
		t.Fatalf("EmbedBody = %q, ingin %q", got, want)
	}
	if plain := (ChunkMeta{Content: "isi"}).EmbedBody(); plain != "isi" {
		t.Fatalf("tanpa prefix EmbedBody = content, got %q", plain)
	}
}

// docs/my_concern.md §3.1 (P3): the chunk's Pasal label lists EVERY
// ayat/huruf its content walks through — the range, not the open point.
func TestChunkTextWithMetaStampsAyatRange(t *testing.T) {
	body := func(marker string) string { return marker + " " + strings.Repeat("isi ", 25) } // ~110 rune
	text := "Pasal 14\n\n" + body("(1) ayat satu") +
		"\n\n" + body("a. huruf a") +
		"\n\n" + body("b. huruf b") +
		"\n\n" + body("(2) ayat dua") +
		"\n\n" + body("(3) ayat tiga")

	chunks := ChunkTextWithMeta(text)
	if len(chunks) != 1 {
		t.Fatalf("paragraf pendek (~570 rune total) harus tetap satu chunk, got %d", len(chunks))
	}
	if got, want := chunks[0].Pasal, "Pasal 14 ayat (1), (2), dan (3)"; got != want {
		t.Fatalf("label rentang = %q, ingin %q", got, want)
	}
}

// Single-ayat range keeps its huruf detail (docs/my_concern.md §3.1).
func TestChunkTextWithMetaSingleAyatKeepsHuruf(t *testing.T) {
	body := func(marker string) string { return marker + " " + strings.Repeat("isi ", 25) }
	text := "Pasal 8\n\n" + body("(1) ayat satu") + "\n\n" + body("a. huruf a") + "\n\n" + body("b. huruf b")

	chunks := ChunkTextWithMeta(text)
	if len(chunks) != 1 {
		t.Fatalf("got %d chunks, ingin 1", len(chunks))
	}
	if got, want := chunks[0].Pasal, "Pasal 8 ayat (1) huruf a dan b"; got != want {
		t.Fatalf("label = %q, ingin %q", got, want)
	}
}

// docs/my_concern.md §3.2 rule 1: a chunk never crosses a Pasal heading.
func TestChunkTextWithMetaNeverCrossesPasal(t *testing.T) {
	text := "Pasal 1\n\nKetentuan pertama singkat.\n\nPasal 2\n\nKetentuan kedua singkat."

	chunks := ChunkTextWithMeta(text)
	if len(chunks) != 2 {
		t.Fatalf("tiap pasal menjadi chunk sendiri, got %d", len(chunks))
	}
	if chunks[0].Pasal != "Pasal 1" || strings.Contains(chunks[0].Content, "Ketentuan kedua") {
		t.Fatalf("chunk 0 tidak boleh melintasi batas pasal: %+v", chunks[0])
	}
	if chunks[1].Pasal != "Pasal 2" || strings.Contains(chunks[1].Content, "Ketentuan pertama") {
		t.Fatalf("chunk 1 tidak boleh membawa isi pasal sebelumnya: %+v", chunks[1])
	}
	if chunks[1].EmbedPrefix != "" {
		t.Fatalf("seed overlap tidak boleh melintasi batas pasal, got %q", chunks[1].EmbedPrefix)
	}
}

// The size-flush seed rides in EmbedPrefix while Content opens at a
// paragraph start (docs/my_concern.md §3.2 rule 5).
func TestChunkTextWithMetaSeedStaysOutOfContent(t *testing.T) {
	para := strings.Repeat("Ketentuan pasal pertama yang panjang sekali. ", 13) // ~572 rune
	text := para + "\n\n" + "Paragraf kedua yang lebih pendek dari batas chunk."

	chunks := ChunkTextWithMeta(text)
	if len(chunks) < 2 {
		t.Fatalf("paragraf pertama harus memicu flush, got %d chunks", len(chunks))
	}
	last := chunks[len(chunks)-1]
	if !strings.HasPrefix(last.Content, "Paragraf kedua") {
		t.Fatalf("content chunk terakhir harus dibuka dari awal paragrafnya, got %q", last.Content)
	}
	if last.EmbedPrefix == "" {
		t.Fatal("EmbedPrefix harus membawa ekor chunk sebelumnya untuk teks embedding")
	}
	if strings.HasPrefix(last.Content, last.EmbedPrefix) {
		t.Fatalf("content tidak boleh diawali seed overlap, got %q", last.Content)
	}
	if !strings.HasSuffix(chunks[len(chunks)-2].Content, strings.TrimSpace(last.EmbedPrefix)) {
		t.Fatalf("EmbedPrefix harus berupa ekor chunk sebelumnya, got %q", last.EmbedPrefix)
	}
}

// ResolveCitationLink on a nil storage provider: public URLs pass through
// with NO expiry (permanent Cloudinary), minio references degrade to ""
// (docs/my_concern.md §3.7 P9).
func TestResolveCitationLinkNilStorage(t *testing.T) {
	var storage *Storage

	url, expiresAt := storage.ResolveCitationLink(context.Background(), "https://res.cloudinary.com/demo/file.pdf")
	if url != "https://res.cloudinary.com/demo/file.pdf" || expiresAt != nil {
		t.Fatalf("URL publik harus lolos tanpa waktu kedaluwarsa, got (%q, %v)", url, expiresAt)
	}

	url, expiresAt = storage.ResolveCitationLink(context.Background(), "minio://milo/documents/file.pdf")
	if url != "" || expiresAt != nil {
		t.Fatalf("referensi minio tanpa provider harus menjadi tautan kosong, got (%q, %v)", url, expiresAt)
	}
}
