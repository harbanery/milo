package helper

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Chunking targets (docs/score.md §3.2 + docs/my_concern.md §3.2): legal
// documents chunk at ~600 characters — a pasal's body rarely exceeds it,
// so one chunk stops straddling 3–4 ayat (the P3 mislabelled-location
// root); smaller units degrade LLM-1's context. The overlap no longer
// lives in the STORED content (only in the embedded text, see EmbedPrefix)
// so a citation snippet never opens on a mid-sentence fragment (P2).
const (
	ChunkMaxChars     = 600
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
//	             closes, canonical "BAB II" / "BAB 3" ("" before the first).
//	Pasal      — the "Pasal <number>" heading the chunk lives under PLUS
//	             every ayat/huruf sub-level its CONTENT walks through
//	             (docs/my_concern.md §3.1 P3: one stamp for a multi-ayat
//	             chunk mislabelled the citation) — e.g. "Pasal 8 ayat (1)
//	             huruf a" or the range "Pasal 8 ayat (1) dan (2)" ("" before
//	             the first).
//	EmbedPrefix — the chunker's overlap context (the previous chunk's tail
//	             runes) carried into the EMBEDDED text only — never into
//	             Content, so stored chunks (and the snippets quoting them)
//	             always open at a sentence/paragraph start
//	             (docs/my_concern.md §3.2 rule 5).
type ChunkMeta struct {
	Content     string
	PageNumber  int
	Bab         string
	Pasal       string
	EmbedPrefix string
}

// EmbedBody returns the text handed to the embedding model: the overlap
// context first, then the clean stored content (docs/my_concern.md §3.2
// rule 5 + §3.9 P11: the embedded text keeps the continuity the vector
// search needs, while the displayed content stays fragment-free).
func (m ChunkMeta) EmbedBody() string {
	if m.EmbedPrefix == "" {
		return m.Content
	}
	return m.EmbedPrefix + " " + m.Content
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

// ChunkTextWithMeta splits plain text into chunks while tracking the
// location each chunk covers (docs/my_concern.md §3.2):
//
//   - page markers are consumed into PageNumber (stripped from the text);
//   - a chunk NEVER crosses a BAB/Pasal heading — the heading first
//     flushes whatever is open, so one chunk lives inside one pasal
//     (rule 1: "pecah lebih dulu di batas struktur");
//   - the Pasal label is the RANGE of ayat/huruf the chunk's content
//     actually walks through (§3.1: "Pasal 14 ayat (1)–(3)"), built by
//     citationRange over the chunk's own paragraphs;
//   - paragraphs accumulate up to ChunkMaxChars; an oversized paragraph is
//     split into sentence-aligned windows whose overlap rides ONLY in
//     EmbedPrefix (rule 5: stored Content never opens on a fragment);
//   - a size flush seeds the next chunk's EmbedPrefix with the previous
//     chunk's tail words (embedding continuity), a structural flush never
//     seeds across the pasal boundary.
func ChunkTextWithMeta(text string) []ChunkMeta {
	var chunks []ChunkMeta
	var current []string       // paragraphs accumulated into the current chunk
	currentLen := 0            // approximate rune length of current (incl. separators)
	state := ChunkMeta{}       // running location (page/bab/pasal)
	loc := chunkLocation{}     // running heading state feeding state.Pasal
	openPage := 0              // page frozen when the current chunk opened
	opened := false            // whether the current chunk is open
	covered := citationRange{} // ayat/huruf range covered by the open chunk
	seed := ""                 // EmbedPrefix of the chunk being built

	flush := func() {
		if currentLen == 0 {
			return
		}
		s := strings.TrimSpace(strings.Join(current, "\n\n"))
		if s != "" {
			bab, pasal := covered.bab, covered.pasalLabel()
			if bab == "" {
				bab = loc.bab
			}
			if pasal == "" {
				pasal = loc.pasalLabel()
			}
			chunks = append(chunks, ChunkMeta{
				Content:     s,
				PageNumber:  openPage,
				Bab:         bab,
				Pasal:       pasal,
				EmbedPrefix: seed,
			})
		}
		current = current[:0]
		currentLen = 0
		opened = false
		seed = ""
	}

	open := func() {
		if opened {
			return
		}
		opened = true
		openPage = state.PageNumber
		// Seed the covered range with the heading in effect where the chunk
		// opens, then let every accumulated paragraph widen it.
		covered = citationRange{bab: loc.bab, pasal: loc.pasal}
		if loc.ayat != "" {
			covered.ayat = []string{loc.ayat}
		}
		if loc.huruf != "" {
			covered.huruf = []string{loc.huruf}
		}
	}

	for _, para := range strings.Split(text, "\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		isHeading := babHeadingRegex.MatchString(para) || pasalHeadingRegex.MatchString(para)
		para = scanChunkMeta(para, &state, &loc)
		if para == "" {
			continue // page marker: metadata only
		}
		n := utf8.RuneCountInString(para)

		// Structural boundary first (docs/my_concern.md §3.2 rule 1): a
		// BAB/Pasal heading closes the open chunk so a chunk never spans
		// two pasal — and never carries a cross-pasal overlap seed.
		if isHeading && currentLen > 0 {
			flush()
		}

		// Oversized paragraph: flush, then hard-split into sentence-aligned
		// windows — each window carries the location of the split and the
		// overlap rides in EmbedPrefix only.
		if n > ChunkMaxChars {
			flush()
			for _, piece := range splitLongParagraph(para, ChunkMaxChars, ChunkOverlapChars) {
				if piece.content = strings.TrimSpace(piece.content); piece.content != "" {
					chunks = append(chunks, ChunkMeta{
						Content:     piece.content,
						PageNumber:  state.PageNumber,
						Bab:         state.Bab,
						Pasal:       state.Pasal,
						EmbedPrefix: piece.seed,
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
				// Embedding continuity (rule 5): the previous chunk's tail
				// rides along in the EMBED text only — the stored Content
				// of this chunk opens at a paragraph start, never on the
				// previous chunk's fragment.
				seed = tailWords(chunks[len(chunks)-1].Content, ChunkOverlapChars)
			}
			sep = 0
			if currentLen > 0 {
				sep = 2
			}
		}
		open()
		covered.update(para)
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

// paragraphPiece is one window of an oversized paragraph: Content opens at
// the previous window's CUT (a sentence/word boundary), so the stored chunk
// — and every snippet quoting it — never starts mid-sentence
// (docs/my_concern.md §3.2 rule 5); Seed carries the overlap runes that
// ride along in the EMBED text only, keeping the vector search's continuity.
type paragraphPiece struct {
	content string
	seed    string
}

// splitLongParagraph slices an oversized paragraph into windows of at most
// max runes. The cut backs off to a sentence boundary (period/semicolon/
// colon, skipping single-letter item markers like "a.") and then to a word
// boundary so a window never ends mid-word — LLM-1 quotes the chunk
// verbatim, so a chunk cut mid-word ("...suami/istri yang men") becomes an
// answer that stops mid-word right before its [1] marker. The NEXT window's
// content starts exactly at the cut (no overlap duplication in stored
// content); its Seed holds the last `overlap` runes before the cut (word
// start aligned). A window with no boundary within reach (one huge word)
// still hard-cuts at max so the split always progresses.
func splitLongParagraph(p string, max, overlap int) []paragraphPiece {
	if overlap >= max { // safety: never step backwards
		overlap = 0
	}
	runes := []rune(p)
	var pieces []paragraphPiece
	start := 0
	seed := ""
	for start < len(runes) {
		end := start + max
		if end >= len(runes) {
			pieces = append(pieces, paragraphPiece{content: string(runes[start:]), seed: seed})
			break
		}
		cut := cutBoundary(runes, start, end)
		pieces = append(pieces, paragraphPiece{content: string(runes[start:cut]), seed: seed})
		seedStart := cut - overlap
		if seedStart < start {
			seedStart = start
		}
		seed = tailWords(string(runes[seedStart:cut]), overlap)
		start = cut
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
// so the EmbedPrefix seed opens at a word start (readable embedding text).
func tailWords(s string, n int) string {
	seed := tailRunes(s, n)
	if idx := strings.IndexFunc(seed, isSpaceRune); idx >= 0 {
		seed = seed[idx+1:]
	}
	return seed
}
