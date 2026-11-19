package helper

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Chunking targets (docs/score.md §3.2): accumulate paragraphs up to ~800
// characters (sweet spot 600–900 untuk dokumen kepegawaian ber-pasal;
// >1500 membuat vektor "rata-rata" banyak topik, <400 terlalu pendek untuk
// konteks LLM-1), carrying 150 characters (~19%) of overlap from the
// previous chunk tail.
const (
	ChunkMaxChars     = 800
	ChunkOverlapChars = 150
)

// ChunkMeta is one chunk plus the document location DROID.md fix-list asks
// for ("untuk document chunking, dapatkan page number, bab, dan pasal karena
// untuk saat ini hanya content saja yang terisi"):
//
//	PageNumber — PDF page the chunk starts on (ParsePDF prefixes each page
//	             with a "[page N]" marker; the marker is parsed into this
//	             field and stripped from Content). 0 = unknown page
//	             (docx/xlsx/txt carry no page concept).
//	Bab        — last "BAB <roman|number>" heading seen before the chunk
//	             opens, canonical "BAB II" / "BAB 3" ("" before the first).
//	Pasal      — last "Pasal <number>" heading seen, canonical "Pasal 12".
type ChunkMeta struct {
	Content    string
	PageNumber int
	Bab        string
	Pasal      string
}

var (
	// pageMarkerRegex matches the standalone "[page N]" paragraphs emitted by
	// ParsePDF (kept as their own paragraph by ReflowText).
	pageMarkerRegex = regexp.MustCompile(`^\[page ([0-9]+)\]$`)
	// babRegex/pasalRegex match paragraph-leading Indonesian legal headings;
	// matching only at the start avoids flipping state on inline references
	// like "sebagaimana dimaksud dalam Pasal 3".
	babHeadingRegex   = regexp.MustCompile(`(?i)^BAB\s+([IVXLCDM]+|[0-9]+)\b`)
	pasalHeadingRegex = regexp.MustCompile(`(?i)^PASAL\s+([0-9]+)\b`)
)

// scanChunkMeta updates the running location state from a paragraph and
// returns the paragraph to accumulate: "[page N]" markers become metadata
// (removed from the text), BAB/Pasal headings update the state while staying
// part of the content.
func scanChunkMeta(para string, state *ChunkMeta) string {
	if m := pageMarkerRegex.FindStringSubmatch(para); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			state.PageNumber = n
		}
		return ""
	}
	if m := babHeadingRegex.FindStringSubmatch(para); m != nil {
		state.Bab = "BAB " + strings.ToUpper(m[1])
	}
	if m := pasalHeadingRegex.FindStringSubmatch(para); m != nil {
		state.Pasal = "Pasal " + m[1]
	}
	return para
}

// LatestHeadingInText walks text paragraph by paragraph and returns the
// BAB/Pasal location state in effect at `limit` runes in (limit <= 0 reads
// the whole text) — the same paragraph-leading headings ChunkTextWithMeta
// tracks at ingest. DROID.md fix-list ("tolong sitasinya, baik bab, pasal,
// atau halaman, tolong akurat dengan jawabannya yang diterima juga"): a
// single chunk can span several Pasal/BAB headings while its stored
// Bab/Pasal reflect where the chunk OPENS, so the citation re-stamps
// itself with the heading actually in effect inside the quoted snippet.
// Inline references ("sebagaimana dimaksud dalam Pasal 3") never match —
// only paragraph-leading headings count, mirroring scanChunkMeta.
func LatestHeadingInText(text string, limit int) (bab, pasal string) {
	if limit > 0 {
		if runes := []rune(text); len(runes) > limit {
			text = string(runes[:limit])
		}
	}
	for _, para := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(para)
		if m := babHeadingRegex.FindStringSubmatch(trimmed); m != nil {
			bab = "BAB " + strings.ToUpper(m[1])
		}
		if m := pasalHeadingRegex.FindStringSubmatch(trimmed); m != nil {
			pasal = "Pasal " + m[1]
		}
	}
	return bab, pasal
}

// ChunkTextWithMeta splits plain text into overlapping chunks (same
// boundaries as ChunkText) while tracking the location each chunk starts at:
// page markers are consumed into PageNumber, and BAB/Pasal headings carry
// forward until the next heading changes them. A chunk spanning a boundary
// keeps the metadata of where it OPENS — that is where its first cited
// sentence lives.
func ChunkTextWithMeta(text string) []ChunkMeta {
	var chunks []ChunkMeta
	var current []string // paragraphs accumulated into the current chunk
	currentLen := 0      // approximate rune length of current (incl. separators)
	state := ChunkMeta{} // running location (page/bab/pasal)
	stamp := ChunkMeta{} // location frozen when the current chunk opened
	opened := false      // whether the current chunk has its stamp frozen

	flush := func() {
		if currentLen == 0 {
			return
		}
		s := strings.TrimSpace(strings.Join(current, "\n\n"))
		if s != "" {
			stamp.Content = s
			chunks = append(chunks, stamp)
		}
		current = current[:0]
		currentLen = 0
		opened = false
	}

	for _, para := range strings.Split(text, "\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		para = scanChunkMeta(para, &state)
		if para == "" {
			continue // page marker: metadata only
		}
		n := utf8.RuneCountInString(para)

		// Oversized paragraph: flush, then hard-split into overlapping
		// windows — each window carries the location of the split.
		if n > ChunkMaxChars {
			flush()
			for _, piece := range splitLongParagraph(para, ChunkMaxChars, ChunkOverlapChars) {
				if piece = strings.TrimSpace(piece); piece != "" {
					chunks = append(chunks, ChunkMeta{
						Content:    piece,
						PageNumber: state.PageNumber,
						Bab:        state.Bab,
						Pasal:      state.Pasal,
					})
				}
			}
			continue
		}

		sep := 0
		if currentLen > 0 {
			sep = 2 // "\n\n" separator length
		}
		if currentLen > 0 && currentLen+sep+n > ChunkMaxChars {
			flush()
			if len(chunks) > 0 {
				tail := tailRunes(chunks[len(chunks)-1].Content, ChunkOverlapChars)
				if tail != "" {
					current = append(current, tail)
					currentLen = utf8.RuneCountInString(tail) + 2
				}
			}
			sep = 0
			if currentLen > 0 {
				sep = 2
			}
		}
		if !opened {
			// The chunk opens here (possibly with the overlap seed only):
			// freeze the running location. The seeded tail came from the
			// previous chunk's end, so it must not keep the old stamp.
			stamp = ChunkMeta{PageNumber: state.PageNumber, Bab: state.Bab, Pasal: state.Pasal}
			opened = true
		}
		current = append(current, para)
		currentLen += sep + n
	}
	flush()

	return chunks
}

// ChunkText splits plain text into overlapping chunks: it splits by paragraph,
// accumulates paragraphs up to ChunkMaxChars runes and seeds each new chunk
// with the last ChunkOverlapChars runes of the previous chunk. Paragraphs
// longer than ChunkMaxChars are hard-split into windows that also overlap.
// "[page N]" markers are consumed as chunk metadata (not content) — use
// ChunkTextWithMeta when the metadata matters.
func ChunkText(text string) []string {
	metas := ChunkTextWithMeta(text)
	chunks := make([]string, len(metas))
	for i, meta := range metas {
		chunks[i] = meta.Content
	}
	return chunks
}

// splitLongParagraph slices an oversized paragraph into windows of at most
// max runes; consecutive windows share `overlap` runes of context.
func splitLongParagraph(p string, max, overlap int) []string {
	if overlap >= max { // safety: never step backwards
		overlap = 0
	}
	runes := []rune(p)
	var pieces []string
	start := 0
	for start < len(runes) {
		end := start + max
		if end >= len(runes) {
			pieces = append(pieces, string(runes[start:]))
			break
		}
		pieces = append(pieces, string(runes[start:end]))
		start = end - overlap
	}
	return pieces
}

// tailRunes returns the last n runes of s.
func tailRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[len(runes)-n:])
}
