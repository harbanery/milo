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
//	Pasal      — last "Pasal <number>" heading seen, canonical "Pasal 12",
//	             plus the ayat/huruf sub-levels in effect where the chunk
//	             opens (DROID.md fix-list terbaru: "ayat beserta huruf") —
//	             e.g. "Pasal 8 ayat (1) huruf a" ("" before the first).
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
	// ayatHeadingRegex matches paragraph-leading ayat markers — "(1)",
	// "(2)"…, optionally followed by the ayat text on the same line. Only
	// counted inside a Pasal so SOP-style "(1) klik tombol…" lists never
	// pollute the citation location (huruf markers are Pasal-gated too).
	ayatHeadingRegex = regexp.MustCompile(`^\(([0-9]{1,2})\)`)
	// hurufHeadingRegex matches paragraph-leading letter markers — "a.",
	// "b)"… (single lowercase letter, Indonesian legal sub-items).
	hurufHeadingRegex = regexp.MustCompile(`^([a-z])[.)]`)
)

// chunkLocation is the running heading state shared by the meta-aware
// chunker and the citation re-stamp: the last BAB/Pasal headings seen plus
// the ayat/huruf sub-levels currently in effect under that Pasal (DROID.md
// fix-list terbaru: "serta tambahkan ayat (beserta huruf misalkan '... ayat
// (1) huruf a ...') jika memungkinkan").
type chunkLocation struct {
	bab, pasal, ayat, huruf string
}

// update folds one paragraph's leading heading (if any) into the state: a
// new BAB keeps the running Pasal (numbering is continuous across BABs in
// Indonesian legal docs — the carry-forward the original chunker had) but
// resets the ayat/huruf sub-levels, a new Pasal resets them too, and a new
// ayat resets huruf. Ayat/huruf markers only count inside a Pasal.
func (loc *chunkLocation) update(para string) {
	if m := babHeadingRegex.FindStringSubmatch(para); m != nil {
		loc.bab = "BAB " + strings.ToUpper(m[1])
		loc.ayat, loc.huruf = "", ""
		return
	}
	if m := pasalHeadingRegex.FindStringSubmatch(para); m != nil {
		loc.pasal = "Pasal " + m[1]
		loc.ayat, loc.huruf = "", ""
		return
	}
	if loc.pasal == "" {
		return
	}
	if m := ayatHeadingRegex.FindStringSubmatch(para); m != nil {
		loc.ayat = "(" + m[1] + ")"
		loc.huruf = ""
		return
	}
	if m := hurufHeadingRegex.FindStringSubmatch(para); m != nil {
		loc.huruf = m[1]
	}
}

// pasalLabel renders the Pasal field with the ayat/huruf sub-levels folded
// in: "Pasal 8", "Pasal 8 ayat (1)", "Pasal 8 ayat (1) huruf a", or
// "Pasal 8 huruf a" when the letters hang directly under the Pasal.
func (loc *chunkLocation) pasalLabel() string {
	switch {
	case loc.pasal == "":
		return ""
	case loc.ayat != "" && loc.huruf != "":
		return loc.pasal + " ayat " + loc.ayat + " huruf " + loc.huruf
	case loc.ayat != "":
		return loc.pasal + " ayat " + loc.ayat
	case loc.huruf != "":
		return loc.pasal + " huruf " + loc.huruf
	default:
		return loc.pasal
	}
}

// scanChunkMeta updates the running location state from a paragraph and
// returns the paragraph to accumulate: "[page N]" markers become metadata
// (removed from the text), BAB/Pasal/ayat/huruf headings update the state
// while staying part of the content.
func scanChunkMeta(para string, state *ChunkMeta, loc *chunkLocation) string {
	if m := pageMarkerRegex.FindStringSubmatch(para); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil {
			state.PageNumber = n
		}
		return ""
	}
	loc.update(para)
	state.Bab = loc.bab
	state.Pasal = loc.pasalLabel()
	return para
}

// citationRange collects the ayat/huruf sub-levels COVERED by a walked text
// range (the quoted snippet of a citation) so the label can carry them ALL
// — single or multiple, DROID.md fix-list terbaru ("baik multiple atau
// single sesuai best practicesnya"): one ayat keeps its huruf detail
// ("Pasal 8 ayat (1) huruf a dan b"), several ayat list them all
// ("Pasal 8 ayat (1) dan (2)" / "ayat (1), (2), dan (3)" — the huruf detail
// drops, the list already scopes the quote), and letters hanging directly
// under the Pasal stay "Pasal 8 huruf a dan b". It differs from
// chunkLocation (which freezes the single heading in effect where a chunk
// OPENS): here every distinct marker inside the range counts.
type citationRange struct {
	bab, pasal string
	ayat       []string // ordered unique ayat markers under the running Pasal
	huruf      []string // letters under the current ayat (or the Pasal, when no ayat)
}

// update folds one paragraph's leading heading (if any) into the range: a
// new BAB keeps the running Pasal (numbering is continuous across BABs)
// but resets the sub-levels, a new Pasal resets them too, and a new ayat
// resets huruf. Duplicate ayat/huruf markers (chunk-overlap remnants) are
// deduplicated. Ayat/huruf markers only count inside a Pasal.
func (r *citationRange) update(para string) {
	if m := babHeadingRegex.FindStringSubmatch(para); m != nil {
		r.bab = "BAB " + strings.ToUpper(m[1])
		r.ayat, r.huruf = nil, nil
		return
	}
	if m := pasalHeadingRegex.FindStringSubmatch(para); m != nil {
		r.pasal = "Pasal " + m[1]
		r.ayat, r.huruf = nil, nil
		return
	}
	if r.pasal == "" {
		return
	}
	if m := ayatHeadingRegex.FindStringSubmatch(para); m != nil {
		marker := "(" + m[1] + ")"
		if !containsString(r.ayat, marker) {
			r.ayat = append(r.ayat, marker)
		}
		r.huruf = nil
		return
	}
	if m := hurufHeadingRegex.FindStringSubmatch(para); m != nil {
		if !containsString(r.huruf, m[1]) {
			r.huruf = append(r.huruf, m[1])
		}
	}
}

// pasalLabel renders the collected location: "Pasal 8", "Pasal 8 ayat (1)
// huruf a", "Pasal 8 ayat (1) huruf a dan b", "Pasal 8 ayat (1) dan (2)",
// "Pasal 8 ayat (1), (2), dan (3)", or "Pasal 8 huruf a dan b".
func (r *citationRange) pasalLabel() string {
	if r.pasal == "" {
		return ""
	}
	switch {
	case len(r.ayat) == 0 && len(r.huruf) == 0:
		return r.pasal
	case len(r.ayat) == 0:
		return r.pasal + " huruf " + joinCitationItems(r.huruf)
	case len(r.ayat) == 1 && len(r.huruf) == 0:
		return r.pasal + " ayat " + r.ayat[0]
	case len(r.ayat) == 1:
		return r.pasal + " ayat " + r.ayat[0] + " huruf " + joinCitationItems(r.huruf)
	default:
		return r.pasal + " ayat " + joinCitationItems(r.ayat)
	}
}

// joinCitationItems renders an Indonesian list: "a", "a dan b",
// "(1), (2), dan (3)".
func joinCitationItems(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " dan " + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + ", dan " + items[len(items)-1]
	}
}

// containsString reports whether the slice holds the exact string.
func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

// LatestHeadingInText walks text paragraph by paragraph and returns the
// BAB plus the Pasal location COVERED by the walked range (limit > 0 cuts
// the text at `limit` runes; limit <= 0 reads the whole text) — the same
// paragraph-leading headings ChunkTextWithMeta tracks at ingest. DROID.md
// fix-list ("tolong sitasinya, baik bab, pasal, ayat beserta huruf (baik
// multiple atau single sesuai best practicesnya), atau halaman, tolong
// akurat dengan jawabannya yang diterima juga (!IMPORTANT)"): a single
// chunk can span several Pasal/BAB headings while its stored Bab/Pasal
// reflect where the chunk OPENS, so the citation re-stamps itself with the
// heading actually covered inside the quoted snippet — every distinct
// ayat/huruf marker of the running Pasal is listed, single or multiple.
// Inline references ("sebagaimana dimaksud dalam Pasal 3") never match —
// only paragraph-leading headings count, mirroring scanChunkMeta; ayat/huruf
// markers without a Pasal in scope are ignored (the caller then keeps the
// chunk's stored metadata).
func LatestHeadingInText(text string, limit int) (bab, pasal string) {
	if limit > 0 {
		if runes := []rune(text); len(runes) > limit {
			text = string(runes[:limit])
		}
	}
	covered := citationRange{}
	for _, para := range strings.Split(text, "\n") {
		covered.update(strings.TrimSpace(para))
	}
	return covered.bab, covered.pasalLabel()
}

// ChunkTextWithMeta splits plain text into overlapping chunks (same
// boundaries as ChunkText) while tracking the location each chunk starts at:
// page markers are consumed into PageNumber, and BAB/Pasal headings (with
// their ayat/huruf sub-levels, fix-list terbaru "ayat beserta huruf") carry
// forward until the next heading changes them. A chunk spanning a boundary
// keeps the metadata of where it OPENS — that is where its first cited
// sentence lives.
func ChunkTextWithMeta(text string) []ChunkMeta {
	var chunks []ChunkMeta
	var current []string   // paragraphs accumulated into the current chunk
	currentLen := 0        // approximate rune length of current (incl. separators)
	state := ChunkMeta{}   // running location (page/bab/pasal)
	loc := chunkLocation{} // running heading state feeding state.Pasal
	stamp := ChunkMeta{}   // location frozen when the current chunk opened
	opened := false        // whether the current chunk has its stamp frozen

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
		para = scanChunkMeta(para, &state, &loc)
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
				// Word-safe seed: the previous chunk ends at a paragraph
				// boundary, but its last runes can START mid-word — open the
				// new chunk at a word start instead (still an exact suffix,
				// so JoinChunkContents deduplicates it).
				tail := tailWords(chunks[len(chunks)-1].Content, ChunkOverlapChars)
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
// max runes; consecutive windows share `overlap` runes of context. The cut
// backs off to a sentence boundary (period/semicolon/colon, skipping
// single-letter item markers like "a.") and then to a word boundary so a
// window never ends mid-word — DROID.md fix-list terbaru: "pastikan jawaban
// tidak terpotong ... karena ada nomor sitasi": LLM-1 quotes the chunk
// verbatim, so a chunk cut mid-word ("...suami/istri yang men") becomes an
// answer that stops mid-word right before its [1] marker. A window with no
// boundary within reach (one huge word) still hard-cuts at max so the split
// always progresses; the next window starts `overlap` runes before the cut
// so the duplicate join (JoinChunkContents) keeps removing the shared tail.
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
		cut := cutBoundary(runes, start, end)
		pieces = append(pieces, string(runes[start:cut]))
		start = cut - overlap
		if start < 0 {
			start = 0
		}
	}
	return pieces
}

// cutBoundary picks the split index for runes[start:end]: the rune just
// past the rightmost sentence punctuation, else the last whitespace, else
// end (a single word longer than the window). The search never backs off
// further than half the window, so every cut stays > start and the split
// keeps advancing.
func cutBoundary(runes []rune, start, end int) int {
	lo := start + (end-start)/2
	for i := end - 1; i >= lo; i-- {
		switch runes[i] {
		case '.', ';', ':':
			// Punctuation glued to the next word ("1.000", "No.17") is not
			// a sentence end — check the REAL next rune, which can sit past
			// the window edge (end < len(runes) on every split path).
			if i+1 < len(runes) && !isSpaceRune(runes[i+1]) {
				continue
			}
			// "a." / "b." list markers dangle when cut right after them.
			if runes[i] == '.' && itemMarkerRune(runes, i) {
				continue
			}
			return i + 1
		}
	}
	// No sentence boundary in reach: end the window at a word boundary.
	for i := end - 1; i >= lo; i-- {
		if isSpaceRune(runes[i]) {
			return i
		}
	}
	return end
}

// itemMarkerRune reports whether runes[i]=='.' closes a single-letter list
// marker ("a." / "b." preceded by whitespace or the paragraph start).
func itemMarkerRune(runes []rune, i int) bool {
	if i == 0 {
		return false
	}
	prev := runes[i-1]
	if prev < 'a' || prev > 'z' {
		return false
	}
	return i-1 == 0 || isSpaceRune(runes[i-2]) || runes[i-2] == '('
}

// tailRunes returns the last n runes of s.
func tailRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[len(runes)-n:])
}

// tailWords returns the last n runes of s minus any leading partial word,
// so the overlap seed opens at a word start. The seed stays an exact suffix
// of s (only its length shrinks), keeping JoinChunkContents' duplicate
// removal intact.
func tailWords(s string, n int) string {
	seed := tailRunes(s, n)
	if idx := strings.IndexFunc(seed, isSpaceRune); idx >= 0 {
		seed = seed[idx+1:]
	}
	return seed
}
