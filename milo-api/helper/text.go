package helper

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"
)

// CitationSnippetMaxRunes is the ONE budget shared by every snippet the
// API ships — the chat citation snippet, the merged document chip, the
// FAQ snippet, and the retrieval-preview snippet (docs/my_concern.md §3.7
// P5: "batas snippet tidak konsisten: 300 rune vs 200 byte"). Every cut
// goes through TruncateWords, which is rune-safe (a multi-byte glyph is
// never sliced in half) and backs off to a word boundary with an
// ellipsis.
const CitationSnippetMaxRunes = 300

// EscapeLike escapes LIKE/ILIKE wildcard characters in user input.
func EscapeLike(input string) string {
	input = strings.ReplaceAll(input, `\`, `\\`)
	input = strings.ReplaceAll(input, `%`, `\%`)
	input = strings.ReplaceAll(input, `_`, `\_`)
	return input
}

// Truncate cuts a string to at most max runes.
func Truncate(input string, max int) string {
	runes := []rune(input)
	if len(runes) <= max {
		return input
	}
	return string(runes[:max])
}

// TruncateWords cuts a string to at most max runes WITHOUT chopping a word
// mid-way (DROID.md fix-list: "snippet ... juga tolong diperbaiki"): the cut
// backs off to the last whitespace, and a cut string is marked with an
// ellipsis so the reader knows it continues. Strings that already fit come
// back untouched (no ellipsis).
func TruncateWords(input string, max int) string {
	runes := []rune(input)
	if len(runes) <= max {
		return input
	}
	cut := runes[:max]
	for i := len(cut) - 1; i > max/2; i-- {
		if isSpaceRune(cut[i]) {
			cut = cut[:i]
			break
		}
	}
	trimmed := strings.TrimRightFunc(string(cut), isSpaceRune)
	if trimmed == "" { // one huge word: fall back to a hard cut
		trimmed = strings.TrimRight(string(cut), " \t\r\n")
	}
	return trimmed + "…"
}

func isSpaceRune(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r' || r == '\n'
}

// JoinChunkContents concatenates the raw contents of chunks that belong to
// ONE quoted paragraph, dropping the duplicated tail/head overlap of
// LEGACY chunks (documents ingested before docs/my_concern.md §3.2 stored
// the 150-rune overlap inside the content; chunks ingested since carry no
// overlap in Content, so this dedup is a no-op for them and the join is a
// clean concatenation).
func JoinChunkContents(contents []string, overlap int) string {
	joined := ""
	for _, raw := range contents {
		text := strings.TrimSpace(raw)
		if text == "" {
			continue
		}
		if joined == "" {
			joined = text
			continue
		}
		joined = strings.TrimSpace(joined + dropOverlap(joined, text, overlap))
	}
	return joined
}

// dropOverlap returns next prefixed by a single space with the longest
// suffix(prev)/prefix(next) duplication of at most `overlap` runes removed;
// next verbatim (space-prefixed) when there is no such duplication.
func dropOverlap(prev string, next string, overlap int) string {
	prevRunes := []rune(prev)
	nextRunes := []rune(next)
	limit := overlap
	if limit > len(prevRunes) {
		limit = len(prevRunes)
	}
	if limit > len(nextRunes) {
		limit = len(nextRunes)
	}
	for k := limit; k > 0; k-- {
		if string(prevRunes[len(prevRunes)-k:]) == string(nextRunes[:k]) {
			// The remainder often opens with the separator space the chunker
			// inserted — re-add exactly one space, never two.
			return " " + strings.TrimLeft(string(nextRunes[k:]), " \t\r\n")
		}
	}
	return " " + next
}

// Sha256Hex returns the lowercase hex SHA-256 digest of a string.
func Sha256Hex(input string) string {
	digest := sha256.Sum256([]byte(input))
	return hex.EncodeToString(digest[:])
}

// FirstName returns the title-cased first word of a full name, so the
// welcome greeting can address the user naturally (DROID.md):
// "ARIF RACHMAN" -> "Arif", "budi santoso" -> "Budi".
func FirstName(fullname string) string {
	fields := strings.Fields(strings.TrimSpace(fullname))
	if len(fields) == 0 {
		return ""
	}
	first := []rune(fields[0])
	if len(first) == 0 {
		return ""
	}
	first[0] = []rune(strings.ToUpper(string(first[0])))[0]
	for i := 1; i < len(first); i++ {
		first[i] = []rune(strings.ToLower(string(first[i])))[0]
	}
	return string(first)
}

// --- Repeated-narrative demotion (DROID.md: "tolong sesuaikan milo-api
// --- ... dengan yang terbaru" — ported from c-office-chatbot pkg/utils) ---

// narrativePrefixRegex matches the citation lead the chat prompt asks for
// ("Menurut <dokumen>, ...") with an optional list/bullet/quote prefix.
var narrativePrefixRegex = regexp.MustCompile(`(?i)^(\s*(?:[-*+]|\d+[.)]|>)\s+)?Menurut\s+`)

// narrativeLocationLeadRegex matches the citation location clauses that can
// follow the document title instead of a comma: "Hal. 5", "halaman 5",
// "Bab II", "Pasal 7", "ayat (1)", "Lampiran".
var narrativeLocationLeadRegex = regexp.MustCompile(`(?i)\s+(?:hal\.?\s+\d+|halaman\s+\d+|bab\s+(?:[ivxlcdm]+|\d+)|pasal\s+(?:[ivxlcdm]+|\d+)|ayat\s*\(?\d+|lampiran\b)`)

// NarrativeFileExtRegex matches file-typed document mentions; it is used by
// narrativeTitleKey so "SOP Cuti.pdf" and "SOP Cuti" normalize to the same
// repetition key.
var NarrativeFileExtRegex = regexp.MustCompile(`(?i)(^|[\s(\[])([^\s/"']+)\.(pptx|xlsx|docx|pdf|txt|xls|doc)\b`)

// narrativeAbbrevEndings lists common Indonesian abbreviations that end in a
// period, so the title delimiter search does not cut "PT. Maju Jaya" or
// "No. 3" in half.
var narrativeAbbrevEndings = []string{"hal", "no", "th", "tgl", "dkk", "dr", "ir", "jl", "telp", "a.n", "s.d"}

// narrativeTitleKey normalizes a document title into the repetition key:
// lowercased, markdown emphasis and file extensions stripped, whitespace
// collapsed.
func narrativeTitleKey(title string) string {
	title = strings.ToLower(strings.TrimSpace(title))
	title = strings.Trim(title, "*_`\"' ")
	title = NarrativeFileExtRegex.ReplaceAllString(title, "$1$2")
	title = strings.TrimSuffix(title, ".")
	return strings.Join(strings.Fields(title), " ")
}

// findNarrativePeriodDelimiter finds the first '.' in s that ends a title
// (followed by a space/tab/emphasis char, not preceded by a digit) while
// skipping Indonesian abbreviation endings like "hal." / "a.n.".
func findNarrativePeriodDelimiter(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] != '.' {
			continue
		}
		if i+1 >= len(s) || (s[i+1] != ' ' && s[i+1] != '\t' && s[i+1] != '*' && s[i+1] != '_') {
			continue
		}
		if i > 0 && unicode.IsDigit(rune(s[i-1])) {
			continue
		}
		prefix := strings.ToLower(strings.TrimRight(s[:i], "*_"))
		isAbbrev := false
		for _, abbr := range narrativeAbbrevEndings {
			if strings.HasSuffix(prefix, abbr) {
				start := len(prefix) - len(abbr)
				if start == 0 || !unicode.IsLetter(rune(prefix[start-1])) {
					isAbbrev = true
					break
				}
			}
		}
		if !isAbbrev {
			return i
		}
	}
	return -1
}

// parseNarrativeLead splits one citation lead "Menurut <title>, <rest>" (or
// the "Menurut <title> Hal. 5 <rest>" location variant) into its bullet
// prefix, the raw title, and the statement. ok is false when the line does
// not open with a citation lead at all.
func parseNarrativeLead(trimmed string) (prefix, title, rest string, ok bool) {
	match := narrativePrefixRegex.FindStringSubmatchIndex(trimmed)
	if match == nil {
		return "", "", "", false
	}
	if match[2] >= 0 && match[3] >= 0 {
		prefix = strings.TrimSpace(trimmed[match[2]:match[3]])
	}
	afterMenurut := strings.TrimSpace(trimmed[match[1]:])
	if afterMenurut == "" {
		return "", "", "", false
	}

	commaIdx := strings.IndexByte(afterMenurut, ',')
	locIdx := -1
	if locMatch := narrativeLocationLeadRegex.FindStringIndex(afterMenurut); locMatch != nil {
		locIdx = locMatch[0]
	}
	periodIdx := findNarrativePeriodDelimiter(afterMenurut)

	switch {
	case locIdx >= 0 && (commaIdx < 0 || locIdx < commaIdx) && (periodIdx < 0 || locIdx < periodIdx):
		title = strings.TrimSpace(afterMenurut[:locIdx])
		rest = strings.TrimSpace(afterMenurut[locIdx:])
	case commaIdx >= 0 && (periodIdx < 0 || commaIdx < periodIdx):
		title = strings.TrimSpace(afterMenurut[:commaIdx])
		rest = strings.TrimSpace(afterMenurut[commaIdx+1:])
	default:
		return "", "", "", false
	}

	if strings.Count(title, "**")%2 == 1 {
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "**"))
	} else if strings.Count(title, "*")%2 == 1 {
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "*"))
	}
	rest = strings.TrimLeft(rest, " ,.\t")
	return prefix, title, rest, true
}

// capitalizeLeadingSentence upper-cases the first letter of the statement
// left behind after a citation lead is stripped (markdown emphasis, quotes
// and spaces are skipped, not clobbered).
func capitalizeLeadingSentence(text string) string {
	runes := []rune(text)
	for i, r := range runes {
		if unicode.IsSpace(r) || r == '*' || r == '_' || r == '"' || r == '\'' || r == '`' {
			continue
		}
		if unicode.IsLetter(r) && unicode.IsLower(r) {
			runes[i] = unicode.ToUpper(r)
			return string(runes)
		}
		break
	}
	return text
}

// DemoteRepeatedNarrative reduces citation-lead repetition in answers: the
// chat prompt makes every fact open with "Menurut <dokumen>, ...", so a
// multi-fact answer repeats the same document title line after line. The
// FIRST mention keeps its full citation; later lines with the same title key
// are demoted to the bare statement (capitalized, keeping any bullet prefix
// and indentation), and a demoted line whose statement is empty is dropped
// entirely. Text without any "menurut" lead is returned untouched.
func DemoteRepeatedNarrative(text string) string {
	if text == "" || !strings.Contains(strings.ToLower(text), "menurut") {
		return text
	}
	lines := strings.Split(text, "\n")
	seen := map[string]struct{}{}
	dropped := make([]bool, len(lines))
	changed := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		prefix, rawTitle, rest, ok := parseNarrativeLead(trimmed)
		if !ok {
			continue
		}
		key := narrativeTitleKey(rawTitle)
		if key == "" {
			continue
		}
		if _, seenTitle := seen[key]; !seenTitle {
			seen[key] = struct{}{}
			continue
		}
		rest = capitalizeLeadingSentence(rest)
		if rest == "" {
			dropped[i] = true
			lines[i] = ""
		} else if prefix != "" {
			indentLen := len(line) - len(strings.TrimLeft(line, " \t"))
			lines[i] = line[:indentLen] + prefix + " " + rest
		} else {
			lines[i] = rest
		}
		changed = true
	}
	if !changed {
		return text
	}
	out := make([]string, 0, len(lines))
	for i, line := range lines {
		if dropped[i] {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}
