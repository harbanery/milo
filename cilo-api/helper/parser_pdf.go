package helper

import (
	"bytes"
	"fmt"
	"regexp"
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

// ParsePDF extracts text from a PDF buffer page by page using
// github.com/ledongthuc/pdf. Each page is prefixed with a "[page N]" marker
// (SPEC section 5: record page numbers) so downstream chunking keeps the page
// reference with the text. Unreadable/empty pages are skipped and reported
// in EmptyPages; a page there is the signal for the ingest vision fallback.
func ParsePDF(data []byte) (PDFParseResult, error) {
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return PDFParseResult{}, fmt.Errorf("open pdf: %w", err)
	}

	total := reader.NumPage()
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
