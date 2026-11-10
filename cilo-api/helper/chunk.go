package helper

import (
	"strings"
	"unicode/utf8"
)

// Chunking targets (SPEC section 5): accumulate paragraphs up to ~1200
// characters, carrying 150 characters of overlap from the previous chunk tail.
const (
	ChunkMaxChars     = 1200
	ChunkOverlapChars = 150
)

// ChunkText splits plain text into overlapping chunks: it splits by paragraph,
// accumulates paragraphs up to ChunkMaxChars runes and seeds each new chunk
// with the last ChunkOverlapChars runes of the previous chunk. Paragraphs
// longer than ChunkMaxChars are hard-split into windows that also overlap.
func ChunkText(text string) []string {
	var chunks []string

	var current []string // paragraphs accumulated into the current chunk
	currentLen := 0      // approximate rune length of current (incl. separators)

	flush := func() {
		if currentLen == 0 {
			return
		}
		s := strings.TrimSpace(strings.Join(current, "\n\n"))
		if s != "" {
			chunks = append(chunks, s)
		}
		current = current[:0]
		currentLen = 0
	}

	seedOverlap := func() {
		if len(chunks) == 0 {
			return
		}
		tail := tailRunes(chunks[len(chunks)-1], ChunkOverlapChars)
		if tail == "" {
			return
		}
		current = append(current, tail)
		currentLen = utf8.RuneCountInString(tail) + 2
	}

	for _, para := range strings.Split(text, "\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		n := utf8.RuneCountInString(para)

		// Oversized paragraph: flush, then hard-split into overlapping windows.
		if n > ChunkMaxChars {
			flush()
			for _, piece := range splitLongParagraph(para, ChunkMaxChars, ChunkOverlapChars) {
				if piece = strings.TrimSpace(piece); piece != "" {
					chunks = append(chunks, piece)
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
			seedOverlap()
			sep = 0
			if currentLen > 0 {
				sep = 2
			}
		}
		current = append(current, para)
		currentLen += sep + n
	}
	flush()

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
