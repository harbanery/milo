package helper

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// pasal17Paragraph builds the reflowed-PDF shape of the DROID.md report
// case ("pastikan jawaban tidak terpotong ... karena ada nomor sitasi dari
// generate answer"): ONE long paragraph listing a pasal's huruf items, the
// way ReflowText merges the extracted PDF lines.
func pasal17Paragraph() string {
	item := "mengikuti pendidikan formal yang bukan merupakan tugas belajar dari Perusahaan; atau " +
		"mengikuti suami/istri yang menempatkan tugas tetapnya di luar negeri; atau "
	return "Cuti di luar tanggungan Perusahaan diberikan untuk jangka waktu paling lama 3 (tiga) tahun dengan alasan permohonan sebagai berikut: " +
		strings.Repeat(item, 6)
}

// TestSplitLongParagraphCutsAtBoundary pins the fix for the mid-word chunk
// cut: every window of an oversized paragraph must end at a sentence
// boundary (or at least a word boundary), never mid-word — LLM-1 quotes
// chunks verbatim, so "…suami/istri yang men[1]" in the chat was the chunk
// boundary bleeding into the answer.
func TestSplitLongParagraphCutsAtBoundary(t *testing.T) {
	para := pasal17Paragraph()
	runes := []rune(para)
	if len(runes) <= ChunkMaxChars {
		t.Fatalf("paragraph = %d runes, want > %d to force a split", len(runes), ChunkMaxChars)
	}

	pieces := splitLongParagraph(para, ChunkMaxChars, ChunkOverlapChars)
	if len(pieces) < 2 {
		t.Fatalf("pieces = %d, want >= 2", len(pieces))
	}

	// docs/my_concern.md §3.2 rule 5: stored contents carry NO overlap —
	// concatenating every piece must rebuild the paragraph exactly (no
	// loss, no duplication), and every piece must open at a sentence
	// boundary (the previous piece's cut) and close on one.
	var rebuilt []rune
	for i, piece := range pieces {
		pr := []rune(piece.content)

		// No mid-word END: the last rune is sentence punctuation (not a
		// dangling "b." item marker) or the paragraph's next rune is
		// whitespace (the last piece ends at the paragraph's end).
		end := len(rebuilt) + len(pr)
		last := pr[len(pr)-1]
		if len(pr) >= 2 {
			secondLast := pr[len(pr)-2]
			if secondLast >= 'a' && secondLast <= 'z' && last == '.' {
				t.Errorf("piece %d ends on a dangling item marker: %q", i, tailRunes(piece.content, 12))
			}
		}
		if !strings.ContainsRune(".;:", last) {
			if end < len(runes) && !isSpaceRune(runes[end]) {
				t.Errorf("piece %d ends mid-word: %q", i, tailRunes(piece.content, 24))
			}
		}

		// Pieces after the first open at the previous cut — a sentence
		// boundary — never mid-sentence (P2: snippet fragments).
		if i > 0 && len(pr) > 0 && len(rebuilt) > 0 {
			first := pr[0]
			if unicode.IsLower(first) && !strings.ContainsRune(".;:", runes[len(rebuilt)-1]) {
				t.Errorf("piece %d opens mid-sentence: %q", i, string(pr[:min(24, len(pr))]))
			}
		}

		// The seed is overlap-only context for the EMBED text (rule 5): it
		// duplicates the paragraph's runes right before the piece starts,
		// is word-start aligned, and never exceeds the overlap budget.
		if i > 0 {
			if piece.seed != "" {
				seedRunes := []rune(piece.seed)
				if len(seedRunes) > ChunkOverlapChars {
					t.Errorf("piece %d seed = %d runes, want <= %d", i, len(seedRunes), ChunkOverlapChars)
				}
				if len(seedRunes) <= len(rebuilt) {
					if prefix := string(rebuilt[len(rebuilt)-len(seedRunes):]); prefix != piece.seed {
						t.Errorf("piece %d seed %q is not the paragraph tail %q", i, piece.seed, prefix)
					}
				}
			}
		} else if piece.seed != "" {
			t.Errorf("first piece seed = %q, want empty (nothing precedes it)", piece.seed)
		}

		rebuilt = append(rebuilt, pr...)
	}
	if string(rebuilt) != para {
		t.Errorf("windows lost or duplicated content:\nrebuilt %q\nsource  %q", string(rebuilt), para)
	}
}

// TestSplitLongParagraphHugeWordFallback keeps the split progressing on a
// pathological no-whitespace paragraph: the boundary search finds nothing
// in reach, so the window hard-cuts at max runes.
func TestSplitLongParagraphHugeWordFallback(t *testing.T) {
	para := strings.Repeat("a", ChunkMaxChars*3)
	pieces := splitLongParagraph(para, ChunkMaxChars, ChunkOverlapChars)
	if len(pieces) != 3 {
		t.Fatalf("pieces = %d, want 3 (%d x full window, no stored overlap)", len(pieces), 3)
	}
	for i, piece := range pieces {
		if piece.content == "" {
			t.Errorf("piece %d is empty", i)
		}
	}
	if !strings.HasSuffix(para, pieces[len(pieces)-1].content) {
		t.Errorf("last piece is not the paragraph tail: %q", pieces[len(pieces)-1].content)
	}
}

// TestCutBoundaryRules pins the two punctuation guards: glued digits
// ("1.000.000") are not sentence ends, and single-letter list markers
// ("b.") never become the cut point.
func TestCutBoundaryRules(t *testing.T) {
	// The only qualifying boundary inside the search window is the ';'
	// after "dibayarkan" — the dots of "1.000.000" sit inside the window
	// but are glued to digits, so they never qualify.
	runes := []rune("tunjangan tetap bulanan 1.000.000 dibayarkan; sekaligus")
	cut := cutBoundary(runes, 0, 48)
	if cut <= 0 || cut > len(runes) {
		t.Fatalf("cut = %d, out of range", cut)
	}
	if got := string(runes[:cut]); !strings.HasSuffix(got, ";") {
		t.Errorf("cut = %q; want it to close on the semicolon", got)
	}

	// Item markers: the cut must never land right after "b.".
	runes = []rune("a. syarat pertama lengkap; b. syarat kedua lengkap; c. syarat ketiga")
	cut = cutBoundary(runes, 0, 45)
	got := string(runes[:cut])
	if strings.HasSuffix(got, "b.") || strings.HasSuffix(got, "a.") || strings.HasSuffix(got, "c.") {
		t.Errorf("cut = %q; want a full item, not a dangling marker", got)
	}
	if !strings.HasSuffix(got, ";") && !strings.HasSuffix(got, ".") {
		t.Errorf("cut = %q; want a sentence boundary", got)
	}
}

// TestTailWordsOpensAtWordStart pins the word-safe overlap seed: the seed
// stays an exact suffix of the previous chunk (JoinChunkContents still
// deduplicates it) but no longer opens mid-word.
func TestTailWordsOpensAtWordStart(t *testing.T) {
	s := "Cuti di luar tanggungan Perusahaan diberikan untuk jangka waktu"
	seed := tailWords(s, 20)
	if seed == "" {
		t.Fatal("seed is empty")
	}
	if !strings.HasSuffix(s, seed) {
		t.Errorf("seed %q is not a suffix of the source", seed)
	}
	if len(seed) < len(s) {
		prev := rune(s[len(s)-len(seed)-1])
		if !isSpaceRune(prev) {
			t.Errorf("seed %q opens mid-word (previous rune %q)", seed, prev)
		}
	}
}

// TestChunkTextWithMetaOversizedPasalEndsClean runs the whole meta-aware
// chunker over the reported case: an oversized pasal paragraph must yield
// chunks whose content ends on a sentence boundary, so a verbatim quote
// can never stop mid-word in front of its [n] marker.
func TestChunkTextWithMetaOversizedPasalEndsClean(t *testing.T) {
	para := pasal17Paragraph()
	chunks := ChunkTextWithMeta(para)
	if len(chunks) < 2 {
		t.Fatalf("chunks = %d, want >= 2 (paragraph exceeds %d runes)", len(chunks), ChunkMaxChars)
	}
	for i, chunk := range chunks {
		if chunk.Content == "" {
			t.Fatalf("chunk %d is empty", i)
		}
		idx := strings.Index(para, chunk.Content)
		if idx < 0 {
			// Flush-path chunks join seeded paragraphs with "\n\n"; the
			// oversized path (this test's shape) is a pure window slice.
			t.Fatalf("chunk %d is not a slice of the paragraph: %q", i, tailRunes(chunk.Content, 40))
		}
		end := idx + len(chunk.Content)
		last := rune(chunk.Content[len(chunk.Content)-1])
		if !strings.ContainsRune(".;:", last) {
			if end < len(para) && !isSpaceRune(rune(para[end])) {
				t.Errorf("chunk %d ends mid-word: %q", i, tailRunes(chunk.Content, 24))
			}
		}
	}
	if got := utf8.RuneCountInString(chunks[0].Content); got > ChunkMaxChars {
		t.Errorf("chunk 0 = %d runes, want <= %d", got, ChunkMaxChars)
	}
}
