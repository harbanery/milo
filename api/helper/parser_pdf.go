package helper

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	pdf "github.com/ledongthuc/pdf"
)

// PDFParseResult is the local PDF extraction outcome. EmptyPages lists the
// page numbers that produced NO text at all (DROID.md fix-list "contentnya
// bukan hanya teks tapi juga image yang berisikan teks") — those pages are
// usually scanned images and are re-read by the Gemini vision fallback,
// while the text pages keep their local extraction.
type PDFParseResult struct {
	Text       string
	TotalPages int
	EmptyPages []int
}

// Sentinel errors for the PDF envelope checks and the recovery path
// (DROID.md: "tolong sesuaikan api ... dengan yang terbaru" — ported
// from c-office-chatbot pkg/utils). ParsePDF wraps them with %w so callers
// branch with errors.Is: ErrPDFNotFile means the bytes are not a PDF at all
// (junk upload — no point retrying), while ErrPDFMalformed means the
// envelope/structure is damaged and ParsePDFWithRecovery may still repair
// the file byte-level.
var (
	ErrPDFNotFile   = errors.New("pdf: invalid file")
	ErrPDFMalformed = errors.New("pdf: malformed structure")
)

// MaxPDFInlineBytes caps the byte budget of the PDF recovery and vision
// fallback path: files larger than 45 MB are rejected instead of retried
// (the byte-level surgery below is cheap, but re-parsing oversized files
// and sending them to the vision fallback would not be) — sync dari
// c-office-chatbot (15 MB → 45 MB).
const MaxPDFInlineBytes int64 = 45 << 20

// ParsePDF extracts text from a PDF buffer page by page using
// github.com/ledongthuc/pdf. Each page is prefixed with a "[page N]" marker
// (SPEC section 5: record page numbers) so downstream chunking keeps the page
// reference with the text. Unreadable/empty pages are skipped and reported
// in EmptyPages; a page there is the signal for the ingest vision fallback.
//
// The buffer is validated by validatePDFEnvelope BEFORE the (relatively
// expensive) ledongthuc parse: non-PDF bytes fail with ErrPDFNotFile, a
// missing %%EOF marker with ErrPDFMalformed, and reader/zero-page failures
// also wrap ErrPDFMalformed — that is the signal for the caller to retry
// with ParsePDFWithRecovery.
func ParsePDF(data []byte) (PDFParseResult, error) {
	if err := validatePDFEnvelope(data); err != nil {
		return PDFParseResult{}, err
	}
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return PDFParseResult{}, fmt.Errorf("open pdf: %w: %v", ErrPDFMalformed, err)
	}

	total := reader.NumPage()
	if total <= 0 {
		return PDFParseResult{}, fmt.Errorf("%w: pdf has no pages", ErrPDFMalformed)
	}
	var sb strings.Builder
	emptyPages := make([]int, 0)
	for i := 1; i <= total; i++ {
		page := reader.Page(i)
		if page.V.IsNull() {
			emptyPages = append(emptyPages, i)
			continue // invalid/unavailable page object
		}
		text, err := page.GetPlainText(nil) // nil fonts cache: parse per page
		if err != nil {
			emptyPages = append(emptyPages, i)
			continue // unreadable page: let the vision fallback try it
		}
		text = strings.TrimSpace(text)
		if text == "" {
			emptyPages = append(emptyPages, i)
			continue
		}
		fmt.Fprintf(&sb, "\n\n[page %d]\n%s", i, text)
	}

	return PDFParseResult{
		Text:       strings.TrimSpace(sb.String()),
		TotalPages: total,
		EmptyPages: emptyPages,
	}, nil
}

const (
	// pdfHeaderProbeLen bounds the region scanned for the "%PDF-" header:
	// damaged files can carry leading junk, but never more than a few
	// hundred bytes of it.
	pdfHeaderProbeLen = 1024
	// pdfStartxrefMaxTry caps how many repointed startxref candidates are
	// attempted: each candidate re-parses the whole buffer.
	pdfStartxrefMaxTry = 8
)

// validatePDFEnvelope performs the cheap structural checks before the
// ledongthuc parse: a real PDF carries the "%PDF-" header near the start and
// a "%%EOF" marker somewhere at the end.
func validatePDFEnvelope(data []byte) error {
	if len(data) < 32 {
		return fmt.Errorf("%w: file too small (%d bytes)", ErrPDFNotFile, len(data))
	}
	head := data[:min(len(data), pdfHeaderProbeLen)]
	if !bytes.Contains(head, []byte("%PDF-")) {
		return fmt.Errorf("%w: pdf header not found", ErrPDFNotFile)
	}
	if bytes.LastIndex(data, []byte("%%EOF")) < 0 {
		return fmt.Errorf("%w: pdf EOF marker not found", ErrPDFMalformed)
	}
	return nil
}

// ParsePDFWithRecovery first tries ParsePDF as-is; when the file is merely
// DAMAGED (errors wrapping ErrPDFMalformed — not plain non-PDF junk, which
// recovery cannot help), the byte-level repair candidates from
// repairPDFCandidates are re-parsed one by one. The bool reports whether a
// repaired candidate parsed, so the caller can log that the stored file
// itself is broken even though the text was salvaged.
func ParsePDFWithRecovery(data []byte) (PDFParseResult, bool, error) {
	res, err := ParsePDF(data)
	if err == nil {
		return res, false, nil
	}
	if !errors.Is(err, ErrPDFMalformed) {
		return PDFParseResult{}, false, err
	}
	for _, candidate := range repairPDFCandidates(data) {
		if repaired, rerr := ParsePDF(candidate); rerr == nil {
			return repaired, true, nil
		}
	}
	return PDFParseResult{}, false, err
}

// repairPDFCandidates builds the byte-level repair attempts, cheapest and
// most likely first: (1) trailing garbage after the final %%EOF is trimmed —
// ledongthuc requires the file to END with %%EOF, so appended bytes (a proxy
// footer, spliced junk) break the parse even though the PDF itself is
// intact; (2) the startxref offset is repointed to every other xref table
// position — truncated or re-assembled files often leave startxref pointing
// at a stale offset.
func repairPDFCandidates(data []byte) [][]byte {
	var out [][]byte
	eof := []byte("%%EOF")
	lastEOF := bytes.LastIndex(data, eof)
	if lastEOF >= 0 && lastEOF+len(eof) < len(data) {
		suffix := data[lastEOF+len(eof):]
		if len(bytes.TrimSpace(suffix)) > 0 {
			trimmed := make([]byte, lastEOF+len(eof))
			copy(trimmed, data[:lastEOF+len(eof)])
			out = append(out, trimmed)
		}
	}
	return append(out, repointStartXRefCandidates(data)...)
}

// repointStartXRefCandidates rewrites the integer after the last "startxref"
// to every other xref-table offset found in the file, nearest to the current
// (broken) value first, at most pdfStartxrefMaxTry candidates.
func repointStartXRefCandidates(data []byte) [][]byte {
	marker := []byte("startxref")
	idx := bytes.LastIndex(data, marker)
	if idx < 0 {
		return nil
	}
	i := idx + len(marker)
	for i < len(data) && isPDFSpace(data[i]) {
		i++
	}
	start := i
	for i < len(data) && data[i] >= '0' && data[i] <= '9' {
		i++
	}
	if i == start {
		return nil
	}
	current, err := strconv.Atoi(string(data[start:i]))
	if err != nil {
		return nil
	}
	candidates := findXrefCandidates(data)
	sort.SliceStable(candidates, func(a, b int) bool {
		return pdfAbsInt(candidates[a]-current) < pdfAbsInt(candidates[b]-current)
	})
	var out [][]byte
	for _, candidate := range candidates {
		if candidate == current {
			continue
		}
		patched := make([]byte, 0, len(data)+8)
		patched = append(patched, data[:start]...)
		patched = append(patched, []byte(strconv.Itoa(candidate))...)
		patched = append(patched, data[i:]...)
		out = append(out, patched)
		if len(out) >= pdfStartxrefMaxTry {
			break
		}
	}
	return out
}

// findXrefCandidates locates standalone "xref" keywords (delimited by PDF
// whitespace on both sides) — the actual cross-reference table positions —
// without matching the "startxref" keyword itself.
func findXrefCandidates(data []byte) []int {
	var out []int
	for i := 0; i+4 <= len(data); i++ {
		if data[i] != 'x' || data[i+1] != 'r' || data[i+2] != 'e' || data[i+3] != 'f' {
			continue
		}
		if i > 0 && !isPDFSpace(data[i-1]) {
			continue
		}
		if i+4 < len(data) && !isPDFSpace(data[i+4]) {
			continue
		}
		out = append(out, i)
	}
	return out
}

// isPDFSpace reports whether b is PDF whitespace.
func isPDFSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

// pdfAbsInt is a dependency-free absolute value for the candidate sort.
func pdfAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// pdfPageMarker matches the "[page N]" line convention emitted by both the
// local parser and the vision extraction prompt.
var pdfPageMarker = regexp.MustCompile(`(?m)^\[page (\d+)\]$`)

// SplitPDFPages splits "[page N]"-marked text into a page-number → body map.
// Text without any marker returns an empty map (the caller decides how to
// treat it — the chunker accepts marker-less text with unknown page).
func SplitPDFPages(text string) map[int]string {
	pages := map[int]string{}
	if strings.TrimSpace(text) == "" {
		return pages
	}

	markers := pdfPageMarker.FindAllStringSubmatchIndex(text, -1)
	if markers == nil {
		return pages
	}
	for index, marker := range markers {
		number, err := strconv.Atoi(text[marker[2]:marker[3]])
		if err != nil {
			continue
		}
		start := marker[1]
		end := len(text)
		if index+1 < len(markers) {
			end = markers[index+1][0]
		}
		pages[number] = strings.TrimSpace(text[start:end])
	}
	return pages
}

// MergePDFPageTexts combines the local extraction with the vision extraction
// of the scanned pages (visionPages): local text wins everywhere else, and
// the merged output keeps the "[page N]" ordering the chunker expects. When
// the vision reply carries no markers and exactly one page was requested,
// the whole reply is assigned to that page (models sometimes drop the marker
// for single-page extractions).
func MergePDFPageTexts(local string, vision string, visionPages []int) string {
	localPages := SplitPDFPages(local)
	visionText := strings.TrimSpace(vision)
	visionPagesMap := SplitPDFPages(visionText)
	if len(visionPagesMap) == 0 && len(visionPages) == 1 && visionText != "" {
		visionPagesMap[visionPages[0]] = visionText
	}

	replace := make(map[int]bool, len(visionPages))
	for _, number := range visionPages {
		replace[number] = true
	}

	numbers := make(map[int]bool, len(localPages)+len(visionPagesMap))
	for number := range localPages {
		numbers[number] = true
	}
	for number := range visionPagesMap {
		numbers[number] = true
	}
	ordered := make([]int, 0, len(numbers))
	for number := range numbers {
		ordered = append(ordered, number)
	}
	for i := 1; i < len(ordered); i++ { // small n: insertion sort keeps it dependency-free
		for j := i; j > 0 && ordered[j] < ordered[j-1]; j-- {
			ordered[j], ordered[j-1] = ordered[j-1], ordered[j]
		}
	}

	var sb strings.Builder
	for _, number := range ordered {
		body := localPages[number]
		if replace[number] || body == "" {
			if candidate := visionPagesMap[number]; candidate != "" {
				body = candidate
			}
		}
		if body == "" {
			continue
		}
		fmt.Fprintf(&sb, "\n\n[page %d]\n%s", number, body)
	}
	return strings.TrimSpace(sb.String())
}
