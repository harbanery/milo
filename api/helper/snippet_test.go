package helper

import (
	"strings"
	"testing"
)

// DROID.md fix-list ("snippet ... juga tolong diperbaiki"): the 300-rune
// snippet cut must not stop mid-word — it backs off to the last whitespace
// and marks the truncation with an ellipsis.
func TestTruncateWords(t *testing.T) {
	cases := []struct {
		name  string
		input string
		max   int
		want  string
	}{
		{"fits untouched", "Klaim kesehatan wajib kuitansi asli.", 300, "Klaim kesehatan wajib kuitansi asli."},
		{"exact fit untouched", "empat kata pendek", 18, "empat kata pendek"},
		{
			"cuts at word boundary with ellipsis",
			"Klaim kesehatan wajib menyertakan kuitansi asli untuk diproses",
			40,
			"Klaim kesehatan wajib menyertakan…",
		},
		{"single long word hard-cuts", strings.Repeat("x", 50), 10, strings.Repeat("x", 10) + "…"},
		{"empty", "", 10, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := TruncateWords(tc.input, tc.max); got != tc.want {
				t.Errorf("TruncateWords(%q, %d) = %q, want %q", tc.input, tc.max, got, tc.want)
			}
		})
	}
}

func TestTruncateWordsNeverMidWord(t *testing.T) {
	input := "Pesangon dibayarkan kepada pekerja tetap yang mengalami pemutusan hubungan kerja"
	got := TruncateWords(input, 45)
	trimmed := strings.TrimSuffix(got, "…")
	if len([]rune(trimmed)) >= len([]rune(input)) {
		t.Fatalf("TruncateWords(%q, 45) = %q, want a real cut", input, got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("a cut snippet must carry the ellipsis, got %q", got)
	}
	// The kept text must be a PREFIX of the input that ends exactly at a
	// whitespace boundary — never in the middle of a word.
	if !strings.HasPrefix(input, trimmed) {
		t.Fatalf("cut text %q is not a prefix of the input %q", trimmed, input)
	}
	rest := []rune(input)[len([]rune(trimmed)):]
	if len(rest) > 0 && rest[0] != ' ' {
		t.Fatalf("snippet cut mid-word: %q (continues with %q)", got, string(rest[:1]))
	}
}

// DROID.md fix-list (snippet diperbaiki): merging same-paragraph chunks must
// not repeat the chunker's 150-rune overlap in the quoted snippet.
func TestJoinChunkContentsDropsOverlap(t *testing.T) {
	first := "Klaim kesehatan wajib menyertakan kuitansi asli dan formulir ke bagian HR."
	// The next chunk starts with the tail of the previous one (seeded overlap).
	second := "ke bagian HR. Batas pengajuan adalah 14 hari kerja."

	joined := JoinChunkContents([]string{first, second}, ChunkOverlapChars)

	want := "Klaim kesehatan wajib menyertakan kuitansi asli dan formulir ke bagian HR. Batas pengajuan adalah 14 hari kerja."
	if joined != want {
		t.Fatalf("JoinChunkContents() = %q, want %q", joined, want)
	}
	if strings.Count(joined, "ke bagian HR") != 1 {
		t.Fatalf("the overlap must appear once, got %q", joined)
	}
}

func TestJoinChunkContentsWithoutOverlapKeepsBoth(t *testing.T) {
	joined := JoinChunkContents([]string{"Kalimat pertama.", "Kalimat kedua."}, ChunkOverlapChars)
	if joined != "Kalimat pertama. Kalimat kedua." {
		t.Fatalf("JoinChunkContents() = %q", joined)
	}
}

func TestJoinChunkContentsSkipsEmptyAndTrims(t *testing.T) {
	joined := JoinChunkContents([]string{"  Hanya satu bagian.  ", "", "   "}, ChunkOverlapChars)
	if joined != "Hanya satu bagian." {
		t.Fatalf("JoinChunkContents() = %q, want the single trimmed part", joined)
	}
}
