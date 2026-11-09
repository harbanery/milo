package helper

import (
	"bytes"
	"fmt"
	"strings"

	pdf "github.com/ledongthuc/pdf"
)

// ParsePDF extracts text from a PDF buffer page by page using
// github.com/ledongthuc/pdf. Each page is prefixed with a "[page N]" marker
// (SPEC section 5: record page numbers) so downstream chunking keeps the page
// reference with the text. Unreadable/empty pages are skipped; if nothing can
// be extracted the document is treated as failed (e.g. scanned PDFs).
func ParsePDF(data []byte) (string, error) {
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("open pdf: %w", err)
	}

	var sb strings.Builder
	for i := 1; i <= reader.NumPage(); i++ {
		page := reader.Page(i)
		if page.V.IsNull() {
			continue // invalid/unavailable page object
		}
		text, err := page.GetPlainText(nil) // nil fonts cache: parse per page
		if err != nil {
			continue // skip unreadable pages instead of failing the document
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		fmt.Fprintf(&sb, "\n\n[page %d]\n%s", i, text)
	}

	result := strings.TrimSpace(sb.String())
	if result == "" {
		return "", fmt.Errorf("pdf: no extractable text found (scanned/image-only pdfs are not supported)")
	}
	return result, nil
}
