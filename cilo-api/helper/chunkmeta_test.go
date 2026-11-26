package helper

import (
	"strings"
	"testing"
)

// DROID.md fix-list: "untuk document chunking, dapatkan page number, bab,
// dan pasal karena untuk saat ini hanya content saja yang terisi" — the
// meta-aware chunker must lift "[page N]" markers into PageNumber (stripped
// from content) and carry the last BAB/Pasal heading into every chunk.
func TestChunkTextWithMetaPageMarkers(t *testing.T) {
	// ~594 runes: inside the 600–900 sweet spot (docs/score.md §3.2) and
	// below ChunkMaxChars=800, so each page paragraph stays ONE chunk.
	long := strings.Repeat("Ketentuan halaman ini ", 27)
	text := "[page 1]\n\nPendahuluan. " + long +
		"\n\n[page 2]\n\n" + "Isi halaman dua. " + long

	chunks := ChunkTextWithMeta(text)
	if len(chunks) != 2 {
		t.Fatalf("chunks = %d, want 2 (paragraphs big enough to flush each page)", len(chunks))
	}

	if chunks[0].PageNumber != 1 || chunks[1].PageNumber != 2 {
		t.Errorf("PageNumber = %d, %d; want 1, 2", chunks[0].PageNumber, chunks[1].PageNumber)
	}
	for i, chunk := range chunks {
		if strings.Contains(chunk.Content, "[page") {
			t.Errorf("chunk %d still contains the page marker: %q", i, chunk.Content)
		}
	}
	if !strings.Contains(chunks[0].Content, "Pendahuluan") {
		t.Errorf("chunk 0 content = %q, want the page-1 paragraph", chunks[0].Content)
	}
}

func TestChunkTextWithMetaBabPasalCarryForward(t *testing.T) {
	// Each section is a heading paragraph plus a ~700-rune body, so the
	// accumulator flushes per section and each chunk opens right after its
	// heading.
	body := func(marker string) string { return marker + " " + strings.Repeat("isi ", 175) }
	text := "BAB I PENDAHULUAN\n\n" + body("ketentuan-bab-satu") +
		"\n\nPasal 12\n\n" + body("ketentuan-pasal-12") +
		"\n\nPASAL 13\n\n" + body("ketentuan-pasal-13") +
		"\n\nBAB III\n\n" + body("ketentuan-bab-tiga")

	chunks := ChunkTextWithMeta(text)
	if len(chunks) < 4 {
		t.Fatalf("chunks = %d, want >= 4 (one per section)", len(chunks))
	}

	find := func(marker string) ChunkMeta {
		t.Helper()
		for _, chunk := range chunks {
			if strings.Contains(chunk.Content, marker) {
				return chunk
			}
		}
		t.Fatalf("no chunk contains %q", marker)
		return ChunkMeta{}
	}

	if got := find("ketentuan-bab-satu"); got.Bab != "BAB I" || got.Pasal != "" {
		t.Errorf("bab-satu chunk = Bab %q Pasal %q; want BAB I, empty", got.Bab, got.Pasal)
	}
	if got := find("ketentuan-pasal-12"); got.Bab != "BAB I" || got.Pasal != "Pasal 12" {
		t.Errorf("pasal-12 chunk = Bab %q Pasal %q; want BAB I, Pasal 12", got.Bab, got.Pasal)
	}
	if got := find("ketentuan-pasal-13"); got.Pasal != "Pasal 13" {
		t.Errorf("pasal-13 chunk Pasal = %q, want Pasal 13 (uppercase heading canonicalized)", got.Pasal)
	}
	if got := find("ketentuan-bab-tiga"); got.Bab != "BAB III" || got.Pasal != "Pasal 13" {
		t.Errorf("bab-tiga chunk = Bab %q Pasal %q; want BAB III carrying Pasal 13", got.Bab, got.Pasal)
	}
}

func TestChunkTextWithMetaDigitBabAndInlineReferenceIgnored(t *testing.T) {
	text := "BAB 2\n\nKetentuan umum.\n\nSesuai Pasal 3 ayat (2), sisa cuti dibayar."

	chunks := ChunkTextWithMeta(text)
	if len(chunks) != 1 {
		t.Fatalf("chunks = %d, want 1 (short text)", len(chunks))
	}
	if chunks[0].Bab != "BAB 2" {
		t.Errorf("Bab = %q, want BAB 2 (digit heading canonicalized)", chunks[0].Bab)
	}
	if chunks[0].Pasal != "" {
		t.Errorf("Pasal = %q, want empty — inline 'Pasal 3' must NOT flip the heading state", chunks[0].Pasal)
	}
}

func TestChunkTextWithMetaNoMarkersUnknownPage(t *testing.T) {
	chunks := ChunkTextWithMeta("Dokumen DOCX tanpa konsep halaman.\n\nTetap di-chunk normal.")
	if len(chunks) != 1 {
		t.Fatalf("chunks = %d, want 1", len(chunks))
	}
	if chunks[0].PageNumber != 0 || chunks[0].Bab != "" || chunks[0].Pasal != "" {
		t.Errorf("meta = %+v; want zero values for marker-less text", chunks[0])
	}
}

// ChunkText must keep returning exactly the chunker's contents so existing
// callers keep their boundaries.
func TestChunkTextMatchesMetaContents(t *testing.T) {
	text := "Paragraf satu.\n\nParagraf dua.\n\nBAB IV\n\n" + strings.Repeat("x ", 700)
	plain := ChunkText(text)
	meta := ChunkTextWithMeta(text)
	if len(plain) != len(meta) {
		t.Fatalf("ChunkText = %d chunks, ChunkTextWithMeta = %d; want equal", len(plain), len(meta))
	}
	for i := range plain {
		if plain[i] != meta[i].Content {
			t.Errorf("chunk %d differs:\nplain %q\nmeta  %q", i, plain[i], meta[i].Content)
		}
	}
}

func TestChunkTextWithMetaMarkerOnlyTextYieldsNoChunks(t *testing.T) {
	if got := ChunkTextWithMeta("[page 7]"); len(got) != 0 {
		t.Fatalf("chunks = %d, want 0 for marker-only text", len(got))
	}
}

// DROID.md fix-list terbaru ("serta tambahkan ayat (beserta huruf
// misalkan '... ayat (1) huruf a ...') jika memungkinkan (!IMPORTANT)" dan
// "tolong sitasinya, baik bab, pasal, ayat beserta huruf, atau halaman"):
// the chunker folds the ayat "(N)" and huruf "a." sub-levels into the Pasal
// label — "Pasal 8 ayat (1)", "Pasal 8 ayat (1) huruf a" — resetting them
// when the enclosing Pasal changes, and ignoring them outside a Pasal.
func TestChunkTextWithMetaAyatHurufLevels(t *testing.T) {
	// Each section is a heading paragraph plus a ~700-rune body, so the
	// accumulator flushes per section and each chunk OPENS at its heading
	// (metadata = where the chunk opens, per the original chunker rule).
	body := func(marker string) string { return marker + " " + strings.Repeat("isi ", 175) }
	text := "Pasal 8\n\n" + body("ketentuan-pasal-8") +
		"\n\n" + body("(1) ketentuan-ayat-satu") +
		"\n\na. " + body("ketentuan-huruf-a") +
		"\n\n" + body("(2) ketentuan-ayat-dua") +
		"\n\nb. " + body("ketentuan-huruf-b") +
		"\n\nPasal 9\n\n" + body("ketentuan-pasal-9") +
		"\n\na. " + body("ketentuan-huruf-pasal-9")

	chunks := ChunkTextWithMeta(text)
	if len(chunks) < 7 {
		t.Fatalf("chunks = %d, want >= 7 (one per section)", len(chunks))
	}

	find := func(marker string) ChunkMeta {
		t.Helper()
		for _, chunk := range chunks {
			if strings.Contains(chunk.Content, marker) {
				return chunk
			}
		}
		t.Fatalf("no chunk contains %q", marker)
		return ChunkMeta{}
	}

	if got := find("ketentuan-pasal-8"); got.Pasal != "Pasal 8" {
		t.Errorf("pasal-8 chunk Pasal = %q; want Pasal 8", got.Pasal)
	}
	if got := find("ketentuan-ayat-satu"); got.Pasal != "Pasal 8 ayat (1)" {
		t.Errorf("ayat-1 chunk Pasal = %q; want Pasal 8 ayat (1)", got.Pasal)
	}
	if got := find("ketentuan-huruf-a"); got.Pasal != "Pasal 8 ayat (1) huruf a" {
		t.Errorf("huruf-a chunk Pasal = %q; want Pasal 8 ayat (1) huruf a", got.Pasal)
	}
	if got := find("ketentuan-ayat-dua"); got.Pasal != "Pasal 8 ayat (2)" {
		t.Errorf("ayat-2 chunk Pasal = %q; want Pasal 8 ayat (2) (huruf reset by the new ayat)", got.Pasal)
	}
	if got := find("ketentuan-huruf-b"); got.Pasal != "Pasal 8 ayat (2) huruf b" {
		t.Errorf("huruf-b chunk Pasal = %q; want Pasal 8 ayat (2) huruf b", got.Pasal)
	}
	if got := find("ketentuan-pasal-9"); got.Pasal != "Pasal 9" {
		t.Errorf("pasal-9 chunk Pasal = %q; want Pasal 9 (ayat/huruf reset by the new Pasal)", got.Pasal)
	}
	if got := find("ketentuan-huruf-pasal-9"); got.Pasal != "Pasal 9 huruf a" {
		t.Errorf("huruf-pasal-9 chunk Pasal = %q; want Pasal 9 huruf a (letters hanging directly under the Pasal)", got.Pasal)
	}
}

// Ayat/huruf markers outside a Pasal (SOP-style "(1) klik tombol…" lists)
// must never pollute the chunk location (DROID.md fix-list terbaru: ayat
// hanya jika memungkinkan — gating keeps it to legal structure).
func TestChunkTextWithMetaAyatHurufOnlyInsidePasal(t *testing.T) {
	text := "SOP Pengajuan.\n\n(1) Klik tombol ajukan.\n\na. Lengkapi formulir."

	chunks := ChunkTextWithMeta(text)
	if len(chunks) != 1 {
		t.Fatalf("chunks = %d, want 1 (short text)", len(chunks))
	}
	if chunks[0].Pasal != "" {
		t.Errorf("Pasal = %q; want empty — ayat/huruf without a Pasal must be ignored", chunks[0].Pasal)
	}
}

// LatestHeadingInText re-stamps a citation with the heading in effect
// INSIDE the quoted snippet (DROID.md fix-list: "sitasi akurat dengan
// jawaban yang diterima") — a chunk stores where it opens, but one chunk
// can span several BAB/Pasal headings.
func TestLatestHeadingInText(t *testing.T) {
	text := "Pasal 8\n\nKlaim kesehatan wajib menyertakan kuitansi asli.\n\nPasal 9\n\nBatas pengajuan 14 hari kerja.\n\nSesuai Pasal 3 ayat (2), sisa cuti dibayar."

	// Whole text: the LAST paragraph-leading heading wins (Pasal 9); the
	// inline "Pasal 3" reference never flips the state.
	bab, pasal := LatestHeadingInText(text, 0)
	if bab != "" || pasal != "Pasal 9" {
		t.Errorf("whole text = (%q, %q); want (\"\", \"Pasal 9\") — inline references ignored", bab, pasal)
	}

	// Limited to the first paragraph's region: still Pasal 8.
	_, pasal = LatestHeadingInText(text, 60)
	if pasal != "Pasal 8" {
		t.Errorf("limited to head = %q; want Pasal 8 (heading before the cut)", pasal)
	}

	// BAB headings canonicalize like the chunker ("bab ii" -> "BAB II").
	bab, pasal = LatestHeadingInText("bab ii\n\nIsi bab.\n\nPasal 12\n\nIsi pasal.", 0)
	if bab != "BAB II" || pasal != "Pasal 12" {
		t.Errorf("canonical = (%q, %q); want (BAB II, Pasal 12)", bab, pasal)
	}

	// No headings at all: both empty so callers keep their chunk metadata.
	bab, pasal = LatestHeadingInText("Teks biasa tanpa heading.", 0)
	if bab != "" || pasal != "" {
		t.Errorf("heading-less text = (%q, %q); want empty", bab, pasal)
	}
}

// DROID.md fix-list terbaru ("ayat beserta huruf"): the citation re-stamp
// walks ayat/huruf markers exactly like the chunker — "Pasal 8 ayat (1)
// huruf a" inside the quoted snippet, reset by a new Pasal, and ignored
// when no Pasal is in scope.
func TestLatestHeadingInTextAyatHuruf(t *testing.T) {
	text := "Pasal 8\n\n(1) Setiap pegawai berhak atas cuti tahunan.\n\na. Cuti dihitung dalam hari kerja.\n\nPasal 9\n\n(3) Batas pengajuan 14 hari kerja."

	if _, pasal := LatestHeadingInText(text, 0); pasal != "Pasal 9 ayat (3)" {
		t.Errorf("whole text pasal = %q; want Pasal 9 ayat (3) (ayat reset by the new Pasal)", pasal)
	}

	// Cut before the huruf paragraph: the ayat is in effect, huruf not yet.
	if _, pasal := LatestHeadingInText(text, len("Pasal 8\n\n(1) Setiap pegawai berhak atas cuti tahunan.\n\na.")); pasal != "Pasal 8 ayat (1) huruf a" {
		t.Errorf("limited past the huruf = %q; want Pasal 8 ayat (1) huruf a", pasal)
	}

	// Ayat/huruf markers with no Pasal heading in scope: both stay empty so
	// the caller keeps the chunk's stored metadata.
	if _, pasal := LatestHeadingInText("(1) SOP tanpa pasal.\n\na. Langkah pertama.", 0); pasal != "" {
		t.Errorf("pasal-less text = %q; want empty (markers outside a Pasal ignored)", pasal)
	}

	// Inline ayat references never flip the state (paragraph-leading only).
	if _, pasal := LatestHeadingInText("Pasal 8\n\nSesuai ayat (2) huruf b, sisa cuti dibayar.", 0); pasal != "Pasal 8" {
		t.Errorf("inline reference text = %q; want Pasal 8 (inline 'ayat (2) huruf b' ignored)", pasal)
	}
}

// DROID.md fix-list terbaru ("baik multiple atau single sesuai best
// practicesnya"): the citation label lists EVERY distinct ayat/huruf the
// quoted snippet covers — "Pasal 8 ayat (1) dan (2)", "(1), (2), dan (3)",
// "ayat (1) huruf a dan b" — instead of only the last marker in effect.
func TestLatestHeadingInTextMultipleAyatHuruf(t *testing.T) {
	// Two ayat: the label lists both (the huruf detail drops — the list
	// already scopes the quote).
	text := "Pasal 8\n\n(1) Setiap pegawai berhak atas cuti tahunan.\n\n(2) Cuti tahunan dihitung dalam hari kerja."
	if _, pasal := LatestHeadingInText(text, 0); pasal != "Pasal 8 ayat (1) dan (2)" {
		t.Errorf("two-ayat snippet = %q; want Pasal 8 ayat (1) dan (2)", pasal)
	}

	// Three ayat: the full Indonesian list form.
	text = "Pasal 8\n\n(1) Isi pertama.\n\n(2) Isi kedua.\n\n(3) Isi ketiga."
	if _, pasal := LatestHeadingInText(text, 0); pasal != "Pasal 8 ayat (1), (2), dan (3)" {
		t.Errorf("three-ayat snippet = %q; want Pasal 8 ayat (1), (2), dan (3)", pasal)
	}

	// One ayat with several huruf: the huruf list survives.
	text = "Pasal 8\n\n(1) Setiap pegawai berhak.\n\na. Cuti tahunan.\n\nb. Cuti melahirkan."
	if _, pasal := LatestHeadingInText(text, 0); pasal != "Pasal 8 ayat (1) huruf a dan b" {
		t.Errorf("single-ayat multi-huruf snippet = %q; want Pasal 8 ayat (1) huruf a dan b", pasal)
	}

	// Letters hanging directly under the Pasal, several of them.
	text = "Pasal 10\n\na. Syarat pengajuan.\n\nb. Batas waktu."
	if _, pasal := LatestHeadingInText(text, 0); pasal != "Pasal 10 huruf a dan b" {
		t.Errorf("pasal-level multi-huruf snippet = %q; want Pasal 10 huruf a dan b", pasal)
	}

	// A new Pasal resets the collection, and duplicate markers (chunk-
	// overlap remnants) never duplicate the list.
	text = "Pasal 8\n\n(1) Isi.\n\n(2) Isi.\n\nPasal 9\n\n(3) Isi.\n\n(3) Isi."
	if _, pasal := LatestHeadingInText(text, 0); pasal != "Pasal 9 ayat (3)" {
		t.Errorf("pasal switch + duplicate marker = %q; want Pasal 9 ayat (3)", pasal)
	}
}
