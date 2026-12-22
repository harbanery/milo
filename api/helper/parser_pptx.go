package helper

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// pptxTokenRe matches, inside ppt/slides/slideN.xml: <a:t ...>…</a:t> text
// runs, </a:p> paragraph ends and <a:br/> line breaks — the same minimal
// tokenizer approach as ParseDOCX (no heavy XML dependencies, SPEC section
// 5). Shape geometry (<a:prstGeom>) and other drawing nodes are ignored;
// only literal text runs are extracted.
var pptxTokenRe = regexp.MustCompile(`(?s)<a:t\b[^>]*>.*?</a:t>|</a:p>|<a:br\b[^>]*/>`)

// pptxTagRe strips any stray nested tags inside a text run (defensive).
var pptxTagRe = regexp.MustCompile(`(?s)<[^>]*>`)

// pptxSlideName matches the slide part name "ppt/slides/slide12.xml".
var pptxSlideName = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)

// ParsePPTX extracts plain text from a PPTX buffer (DROID.md fix-list
// terbaru: "tolong ada upload dokumen melalui pptx untuk knowledge base").
// A PPTX is a zip of XML parts; the slide bodies live under
// ppt/slides/slideN.xml with text inside <a:t> nodes. Every slide is
// prefixed with the same "[page N]" marker convention as ParsePDF so the
// meta-aware chunker records the SLIDE number as page_number of its chunks.
// Slides are processed in numeric order (slide2 before slide10).
func ParsePPTX(data []byte) (string, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("open pptx: %w", err)
	}

	type slidePart struct {
		number int
		name   string
	}
	slides := []slidePart{}
	for _, file := range archive.File {
		// Clean guards against "./ppt/slides/..." style names; a leading
		// slash must NOT survive or the slide-name regex misses the part.
		name := strings.TrimPrefix(path.Clean(strings.TrimSpace(file.Name)), "/")
		match := pptxSlideName.FindStringSubmatch(name)
		if match == nil {
			continue
		}
		number, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		slides = append(slides, slidePart{number: number, name: file.Name})
	}
	if len(slides) == 0 {
		return "", fmt.Errorf("pptx: no slides found (ppt/slides/slideN.xml missing)")
	}
	sort.Slice(slides, func(i, j int) bool { return slides[i].number < slides[j].number })

	var sb strings.Builder
	for _, slide := range slides {
		entry, err := archive.Open(slide.name)
		if err != nil {
			return "", fmt.Errorf("pptx: open %s: %w", slide.name, err)
		}
		raw, err := io.ReadAll(io.LimitReader(entry, 64<<20))
		entry.Close()
		if err != nil {
			return "", fmt.Errorf("pptx: read %s: %w", slide.name, err)
		}

		var body strings.Builder
		for _, token := range pptxTokenRe.FindAllString(string(raw), -1) {
			switch {
			case token == "</a:p>":
				body.WriteByte('\n')
			case strings.HasPrefix(token, "<a:br"):
				body.WriteByte('\n')
			default:
				open := strings.Index(token, ">")
				closeIdx := strings.LastIndex(token, "</a:t>")
				if open < 0 || closeIdx <= open {
					continue
				}
				inner := token[open+1 : closeIdx]
				body.WriteString(html.UnescapeString(pptxTagRe.ReplaceAllString(inner, "")))
			}
		}
		slideText := strings.TrimSpace(body.String())
		if slideText == "" {
			continue // an empty slide still advances the slide numbering
		}
		fmt.Fprintf(&sb, "\n\n[page %d]\n%s", slide.number, slideText)
	}

	result := strings.TrimSpace(sb.String())
	if result == "" {
		return "", fmt.Errorf("pptx: no extractable text found")
	}
	return result, nil
}
