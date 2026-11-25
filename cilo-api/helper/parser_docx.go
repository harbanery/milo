package helper

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
)

// docxTokenRe matches, inside word/document.xml: <w:t ...>…</w:t> text runs,
// </w:p> paragraph ends, <w:tab/> tabs and <w:br/> line breaks. A minimal
// regex tokenizer is enough here — no heavy XML dependencies (SPEC section 5).
var docxTokenRe = regexp.MustCompile(`(?s)<w:t\b[^>]*>.*?</w:t>|</w:p>|<w:tab\b[^>]*/>|<w:br\b[^>]*/>`)

// docxTagRe strips any stray nested tags inside a text run (defensive).
var docxTagRe = regexp.MustCompile(`(?s)<[^>]*>`)

// ParseDOCX extracts plain text from a DOCX buffer: it reads
// word/document.xml from the zip archive, concatenates the contents of <w:t>
// nodes and emits a newline for every </w:p> paragraph boundary.
func ParseDOCX(data []byte) (string, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("open docx: %w", err)
	}
	entry, err := archive.Open("word/document.xml")
	if err != nil {
		return "", fmt.Errorf("docx: missing word/document.xml: %w", err)
	}
	defer entry.Close()

	raw, err := io.ReadAll(io.LimitReader(entry, 64<<20))
	if err != nil {
		return "", fmt.Errorf("docx: read word/document.xml: %w", err)
	}

	var sb strings.Builder
	for _, token := range docxTokenRe.FindAllString(string(raw), -1) {
		switch {
		case token == "</w:p>":
			sb.WriteByte('\n')
		case strings.HasPrefix(token, "<w:tab"):
			sb.WriteByte('\t')
		case strings.HasPrefix(token, "<w:br"):
			sb.WriteByte('\n')
		default:
			open := strings.Index(token, ">")
			closeIdx := strings.LastIndex(token, "</w:t>")
			if open < 0 || closeIdx <= open {
				continue
			}
			inner := token[open+1 : closeIdx]
			sb.WriteString(html.UnescapeString(docxTagRe.ReplaceAllString(inner, "")))
		}
	}

	result := strings.TrimSpace(sb.String())
	if result == "" {
		return "", fmt.Errorf("docx: no extractable text found")
	}
	return result, nil
}
